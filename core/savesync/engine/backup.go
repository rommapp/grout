package engine

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const backupStamp = "20060102T150405Z"

const DefaultBackupLimit = 5

func (e *Engine) backup(g Game, l local) (string, error) {
	return e.makeBackup(g, func(dir string) error { return writeBackup(dir, l) })
}

func (e *Engine) makeBackup(g Game, write func(dir string) error) (string, error) {
	base := filepath.Join(e.BackupDir, strconv.Itoa(g.ID))
	if err := os.MkdirAll(base, 0755); err != nil {
		return "", err
	}
	stamp := e.Clock().UTC().Format(backupStamp)
	dir := filepath.Join(base, stamp)
	for n := 2; ; n++ {
		err := os.Mkdir(dir, 0755)
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrExist) {
			return "", err
		}
		dir = filepath.Join(base, fmt.Sprintf("%s-%d", stamp, n))
	}
	if err := write(dir); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func writeBackup(dir string, l local) error {
	if l.Neutral {
		return os.WriteFile(filepath.Join(dir, l.Artifact), l.Data, 0644)
	}
	for _, m := range l.Members {
		dst := filepath.Join(dir, filepath.FromSlash(m.Name))
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		if err := copyMember(dst, m.Open); err != nil {
			return fmt.Errorf("%s: %w", m.Name, err)
		}
	}
	return nil
}

func copyMember(dst string, open func() (io.ReadCloser, error)) error {
	src, err := open()
	if err != nil {
		return err
	}
	defer src.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, src)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return err
}

func backupOrder(name string) (string, int, bool) {
	stamp, suffix, hasSuffix := strings.Cut(name, "-")
	if _, err := time.Parse(backupStamp, stamp); err != nil {
		return "", 0, false
	}
	if !hasSuffix {
		return stamp, 1, true
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 2 {
		return "", 0, false
	}
	return stamp, n, true
}

func (e *Engine) pruneBackups(g Game) {
	base := filepath.Join(e.BackupDir, strconv.Itoa(g.ID))
	limit := e.BackupLimit
	if limit == 0 {
		limit = DefaultBackupLimit
	}
	if limit < 0 {
		return
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	var names []string
	for _, en := range entries {
		if !en.IsDir() {
			continue
		}
		if _, _, ok := backupOrder(en.Name()); ok {
			names = append(names, en.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool {
		si, ni, _ := backupOrder(names[i])
		sj, nj, _ := backupOrder(names[j])
		if si != sj {
			return si > sj
		}
		return ni > nj
	})
	for _, n := range names[min(limit, len(names)):] {
		os.RemoveAll(filepath.Join(base, n))
	}
}
