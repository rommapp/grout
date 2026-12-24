package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"slices"

	_ "modernc.org/sqlite"
)

const (
	FileName      = "library.db"
	SchemaVersion = 2
)

type Table struct {
	Name string
	DDL  []string
}

type Upgrade struct {
	From int
	Run  func(*sql.Tx) error
}

type Store struct {
	DB *sql.DB
}

func Open(path string, tables []Table) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		db.Close()
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	if version != 0 && version != SchemaVersion {
		db.Close()
		if err := remove(path); err != nil {
			return nil, err
		}
		if db, err = openDB(path); err != nil {
			return nil, err
		}
	}
	if err := prepare(db, tables, SchemaVersion, nil); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparing %s: %w", path, err)
	}
	return &Store{DB: db}, nil
}

func OpenDurable(path string, version int, tables []Table, upgrades ...Upgrade) (*Store, error) {
	db, err := openDB(path)
	if err != nil {
		return nil, err
	}
	var current int
	if err := db.QueryRow("PRAGMA user_version").Scan(&current); err != nil {
		db.Close()
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	var steps []Upgrade
	if current != 0 && current != version {
		var ok bool
		if steps, ok = upgradePath(current, version, upgrades); !ok {
			db.Close()
			return nil, fmt.Errorf("%s has schema version %d, expected %d", path, current, version)
		}
	}
	if err := prepare(db, tables, version, steps); err != nil {
		db.Close()
		return nil, fmt.Errorf("preparing %s: %w", path, err)
	}
	return &Store{DB: db}, nil
}

func upgradePath(from, to int, upgrades []Upgrade) ([]Upgrade, bool) {
	var steps []Upgrade
	for v := from; v < to; v++ {
		i := slices.IndexFunc(upgrades, func(u Upgrade) bool { return u.From == v })
		if i < 0 {
			return nil, false
		}
		steps = append(steps, upgrades[i])
	}
	return steps, len(steps) > 0
}

func Discard(path string, version int) error {
	db, err := openDB(path)
	if err != nil {
		return err
	}
	var current int
	err = db.QueryRow("PRAGMA user_version").Scan(&current)
	db.Close()
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if current != version {
		return nil
	}
	return remove(path)
}

func remove(path string) error {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("removing %s: %w", path+suffix, err)
		}
	}
	return nil
}

func openDB(path string) (*sql.DB, error) {
	dsn := "file:" + (&url.URL{Path: path}).EscapedPath() + "?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func (s *Store) Close() error {
	return s.DB.Close()
}

func prepare(db *sql.DB, tables []Table, version int, upgrades []Upgrade) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tables {
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?", t.Name).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		for _, stmt := range t.DDL {
			if _, err := tx.Exec(stmt); err != nil {
				return fmt.Errorf("creating %s: %w", t.Name, err)
			}
		}
	}
	for _, u := range upgrades {
		if err := u.Run(tx); err != nil {
			return fmt.Errorf("upgrading from schema version %d: %w", u.From, err)
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", version)); err != nil {
		return err
	}
	return tx.Commit()
}
