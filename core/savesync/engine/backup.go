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
)

const (
	backupStamp        = "20060102T150405Z"
	defaultBackupLimit = 5
)

func (e *Engine) backup(g Game, l local) (string, error) {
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
	if err := writeBackup(dir, l); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	pruneBackups(base, e.BackupLimit)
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

func backupOrder(name string) (string, int) {
	stamp, suffix, ok := strings.Cut(name, "-")
	if !ok {
		return stamp, 1
	}
	n, err := strconv.Atoi(suffix)
	if err != nil {
		return stamp, 1
	}
	return stamp, n
}

func pruneBackups(base string, limit int) {
	if limit <= 0 {
		limit = defaultBackupLimit
	}
	entries, err := os.ReadDir(base)
	if err != nil {
		return
	}
	var names []string
	for _, en := range entries {
		if en.IsDir() {
			names = append(names, en.Name())
		}
	}
	sort.Slice(names, func(i, j int) bool {
		si, ni := backupOrder(names[i])
		sj, nj := backupOrder(names[j])
		if si != sj {
			return si > sj
		}
		return ni > nj
	})
	for _, n := range names[min(limit, len(names)):] {
		os.RemoveAll(filepath.Join(base, n))
	}
}
