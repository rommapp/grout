package engine

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

const clockExt = ".rtc"

var maxEntryBytes int64 = 512 << 20

var ErrUnplaceable = errors.New("the save cannot be placed under this folder's names")

func NativeMembers(h host.Host, dir, name string) ([]savesync.Member, error) {
	full := path.Join(dir, name)
	info, err := h.Stat(full)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if info.IsDir() {
		return folderMembers(h, full, name)
	}
	members := []savesync.Member{hostMember(h, name, full)}
	stem := strings.TrimSuffix(name, path.Ext(name))
	clock := path.Join(dir, stem+clockExt)
	if clock != full {
		if ci, err := h.Stat(clock); err == nil && !ci.IsDir() {
			members = append(members, hostMember(h, stem+clockExt, clock))
		}
	}
	return members, nil
}

func hostMember(h host.Host, name, full string) savesync.Member {
	return savesync.Member{Name: name, Open: func() (io.ReadCloser, error) {
		if w, ok := h.(host.Writable); ok {
			real, err := w.Real(full)
			if err != nil {
				return nil, err
			}
			return os.Open(real)
		}
		b, err := h.ReadFile(full)
		if err != nil {
			return nil, err
		}
		return io.NopCloser(bytes.NewReader(b)), nil
	}}
}

func folderMembers(h host.Host, full, name string) ([]savesync.Member, error) {
	var members []savesync.Member
	var walk func(card, rel string) error
	walk = func(card, rel string) error {
		entries, err := h.ReadDir(card)
		if err != nil {
			return err
		}
		for _, e := range entries {
			childCard := path.Join(card, e.Name())
			childRel := path.Join(rel, e.Name())
			if e.IsDir() {
				if err := walk(childCard, childRel); err != nil {
					return err
				}
				continue
			}
			members = append(members, hostMember(h, childRel, childCard))
		}
		return nil
	}
	if err := walk(full, name); err != nil {
		return nil, err
	}
	sort.Slice(members, func(i, j int) bool { return members[i].Name < members[j].Name })
	return members, nil
}

func WriteZip(w io.Writer, members []savesync.Member) error {
	zw := zip.NewWriter(w)
	for _, m := range members {
		ew, err := zw.CreateHeader(&zip.FileHeader{Name: m.Name, Method: zip.Deflate})
		if err != nil {
			return err
		}
		rc, err := m.Open()
		if err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
		_, err = io.Copy(ew, rc)
		rc.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
	}
	return zw.Close()
}

type placement struct {
	dest string
	open func() (io.ReadCloser, error)
}

func PlaceNative(w host.Writable, dir, name, blob string, shape romm.SaveShape) ([]string, error) {
	switch shape {
	case romm.ShapeSingle:
		existed := primaryExists(w, path.Join(dir, name))
		placed, err := placeFiles(w, []placement{{dest: path.Join(dir, name), open: func() (io.ReadCloser, error) { return os.Open(blob) }}})
		if err != nil {
			return placed, err
		}
		if !existed {
			return placed, nil
		}
		return dropStaleClock(w, dir, name, placed)
	case romm.ShapeMulti:
		return placeMulti(w, dir, name, blob)
	case romm.ShapeFolder:
		return placeFolder(w, dir, name, blob)
	}
	return nil, ErrUnplaceable
}

func primaryExists(w host.Writable, full string) bool {
	_, err := w.Stat(full)
	return err == nil
}

func dropStaleClock(w host.Writable, dir, name string, placed []string) ([]string, error) {
	stem := strings.TrimSuffix(name, path.Ext(name))
	clock := path.Join(dir, stem+clockExt)
	if clock == path.Join(dir, name) {
		return placed, nil
	}
	real, err := w.Real(clock)
	if err != nil {
		return placed, err
	}
	if err := os.Remove(real); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return placed, nil
		}
		return placed, err
	}
	return append(placed, clock), nil
}

func zipFiles(zr *zip.ReadCloser) ([]*zip.File, error) {
	var files []*zip.File
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		if strings.HasPrefix(f.Name, "/") || strings.Contains(f.Name, "\\") || f.UncompressedSize64 > uint64(maxEntryBytes) {
			return nil, ErrUnplaceable
		}
		for _, seg := range strings.Split(f.Name, "/") {
			if seg == "" || seg == "." || seg == ".." {
				return nil, ErrUnplaceable
			}
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, ErrUnplaceable
	}
	return files, nil
}

func entryOpener(f *zip.File) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) { return f.Open() }
}

func placeMulti(w host.Writable, dir, name, blob string) ([]string, error) {
	zr, err := zip.OpenReader(blob)
	if err != nil {
		return nil, ErrUnplaceable
	}
	defer zr.Close()
	files, err := zipFiles(zr)
	if err != nil {
		return nil, err
	}
	var primary, clock *zip.File
	for _, f := range files {
		if strings.Contains(f.Name, "/") {
			return nil, ErrUnplaceable
		}
		if strings.HasSuffix(f.Name, clockExt) {
			if clock != nil {
				return nil, ErrUnplaceable
			}
			clock = f
			continue
		}
		if primary != nil {
			return nil, ErrUnplaceable
		}
		primary = f
	}
	if primary == nil {
		return nil, ErrUnplaceable
	}
	places := []placement{{dest: path.Join(dir, name), open: entryOpener(primary)}}
	if clock != nil {
		stem := strings.TrimSuffix(name, path.Ext(name))
		places = append(places, placement{dest: path.Join(dir, stem+clockExt), open: entryOpener(clock)})
	}
	existed := primaryExists(w, path.Join(dir, name))
	placed, err := placeFiles(w, places)
	if err != nil || clock != nil || !existed {
		return placed, err
	}
	return dropStaleClock(w, dir, name, placed)
}

func placeFiles(w host.Writable, places []placement) ([]string, error) {
	staged := make([]string, 0, len(places))
	discard := func() {
		for _, s := range staged {
			fetch.Discard(w, s)
		}
	}
	for _, p := range places {
		src, err := p.open()
		if err != nil {
			discard()
			return nil, err
		}
		f, s, err := fetch.StageFile(w, p.dest)
		if err != nil {
			src.Close()
			discard()
			return nil, err
		}
		staged = append(staged, s)
		err = copyCapped(f, src)
		src.Close()
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			discard()
			return nil, err
		}
	}
	placed := make([]string, 0, len(places))
	for i, p := range places {
		if err := fetch.Commit(w, staged[i], p.dest); err != nil {
			for _, s := range staged[i:] {
				fetch.Discard(w, s)
			}
			return placed, err
		}
		placed = append(placed, p.dest)
	}
	return placed, nil
}

func placeFolder(w host.Writable, dir, name, blob string) ([]string, error) {
	zr, err := zip.OpenReader(blob)
	if err != nil {
		return nil, ErrUnplaceable
	}
	defer zr.Close()
	files, err := zipFiles(zr)
	if err != nil {
		return nil, err
	}
	top := strings.SplitN(files[0].Name, "/", 2)[0]
	rels := make([]string, len(files))
	for i, f := range files {
		parts := strings.SplitN(f.Name, "/", 2)
		if len(parts) != 2 || parts[0] != top {
			return nil, ErrUnplaceable
		}
		rels[i] = parts[1]
	}
	stage, err := fetch.StageDir(w, dir)
	if err != nil {
		return nil, err
	}
	realStage, err := w.Real(stage)
	if err != nil {
		fetch.Discard(w, stage)
		return nil, err
	}
	for i, f := range files {
		if err := extract(f, filepath.Join(realStage, filepath.FromSlash(rels[i]))); err != nil {
			fetch.Discard(w, stage)
			return nil, err
		}
	}
	dest := path.Join(dir, name)
	backup := stage + "-old"
	hadOld := true
	if err := fetch.Commit(w, dest, backup); err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			fetch.Discard(w, stage)
			return nil, err
		}
		hadOld = false
	}
	if err := fetch.Commit(w, stage, dest); err != nil {
		if hadOld {
			err = errors.Join(err, fetch.Commit(w, backup, dest))
		}
		fetch.Discard(w, stage)
		return nil, err
	}
	if hadOld {
		fetch.Discard(w, backup)
	}
	placed := make([]string, len(rels))
	for i, r := range rels {
		placed[i] = path.Join(dest, r)
	}
	sort.Strings(placed)
	return placed, nil
}

func copyCapped(dst io.Writer, src io.Reader) error {
	n, err := io.Copy(dst, io.LimitReader(src, maxEntryBytes+1))
	if err != nil {
		return err
	}
	if n > maxEntryBytes {
		return ErrUnplaceable
	}
	return nil
}

func extract(f *zip.File, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	src, err := f.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	err = copyCapped(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}
