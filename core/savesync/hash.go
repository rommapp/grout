package savesync

import (
	"archive/zip"
	"bytes"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/rommapp/grout/core/romm"
)

const (
	maxEntries = 10000
	maxBytes   = 512 << 20
	clockExt   = ".rtc"
)

var ErrTooLarge = errors.New("save is too large to hash")

type Hashes struct {
	Content  string
	Identity string
}

func (h Hashes) Same(o Hashes) bool {
	if h.Identity != "" && h.Identity == o.Identity {
		return true
	}
	return h.Content != "" && h.Content == o.Content
}

type Member struct {
	Name string
	Open func() (io.ReadCloser, error)
}

type Unit struct {
	Shape  romm.SaveShape
	Hashes Hashes
}

type entry struct {
	name string
	sum  string
}

func ShapeOf(names []string) romm.SaveShape {
	for _, n := range names {
		if strings.Contains(n, "/") {
			return romm.ShapeFolder
		}
	}
	if len(names) == 1 {
		return romm.ShapeSingle
	}
	return romm.ShapeMulti
}

func HashMembers(members []Member) (Unit, error) {
	names := make([]string, len(members))
	for i, m := range members {
		names[i] = m.Name
	}
	shape := ShapeOf(names)
	if len(members) > maxEntries {
		return Unit{}, ErrTooLarge
	}
	budget := &budget{left: maxBytes}
	entries := make([]entry, 0, len(members))
	for _, m := range members {
		sum, err := sumMember(m, budget)
		if err != nil {
			return Unit{}, fmt.Errorf("%s: %w", m.Name, err)
		}
		entries = append(entries, entry{name: m.Name, sum: sum})
	}
	if shape == romm.ShapeSingle {
		return Unit{Shape: shape, Hashes: Hashes{Content: entries[0].sum, Identity: entries[0].sum}}, nil
	}
	return Unit{Shape: shape, Hashes: hashEntries(entries)}, nil
}

func HashBlob(r io.ReaderAt, size int64) (Hashes, error) {
	if zr, ok := openZip(r, size); ok {
		return hashZip(zr)
	}
	h := md5.New()
	if _, err := io.Copy(h, io.NewSectionReader(r, 0, size)); err != nil {
		return Hashes{}, err
	}
	sum := hex.EncodeToString(h.Sum(nil))
	return Hashes{Content: sum, Identity: sum}, nil
}

func openZip(r io.ReaderAt, size int64) (*zip.Reader, bool) {
	head := make([]byte, 4)
	if n, _ := r.ReadAt(head, 0); n < 4 {
		return nil, false
	}
	if !bytes.Equal(head, []byte("PK\x03\x04")) && !bytes.Equal(head, []byte("PK\x05\x06")) {
		return nil, false
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, false
	}
	return zr, true
}

func hashZip(zr *zip.Reader) (Hashes, error) {
	if len(zr.File) > maxEntries {
		return Hashes{}, ErrTooLarge
	}
	budget := &budget{left: maxBytes}
	entries := make([]entry, 0, len(zr.File))
	for _, f := range zr.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		sum, err := sumMember(Member{Name: f.Name, Open: func() (io.ReadCloser, error) { return f.Open() }}, budget)
		if err != nil {
			return Hashes{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		entries = append(entries, entry{name: f.Name, sum: sum})
	}
	return hashEntries(entries), nil
}

type budget struct {
	left int64
}

func sumMember(m Member, b *budget) (string, error) {
	rc, err := m.Open()
	if err != nil {
		return "", err
	}
	defer rc.Close()
	h := md5.New()
	n, err := io.Copy(h, io.LimitReader(rc, b.left+1))
	if err != nil {
		return "", err
	}
	if n > b.left {
		return "", ErrTooLarge
	}
	b.left -= n
	return hex.EncodeToString(h.Sum(nil)), nil
}

func hashEntries(entries []entry) Hashes {
	files := slices.DeleteFunc(slices.Clone(entries), func(e entry) bool { return strings.HasSuffix(e.name, "/") })
	content := composite(files)
	kept := slices.DeleteFunc(slices.Clone(files), func(e entry) bool { return strings.HasSuffix(e.name, clockExt) })
	if len(kept) == 1 {
		return Hashes{Content: content, Identity: kept[0].sum}
	}
	return Hashes{Content: content, Identity: composite(kept)}
}

func composite(entries []entry) string {
	sorted := slices.SortedFunc(slices.Values(entries), func(a, b entry) int { return strings.Compare(a.name, b.name) })
	lines := make([]string, len(sorted))
	for i, e := range sorted {
		lines[i] = e.name + ":" + e.sum
	}
	sum := md5.Sum([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}
