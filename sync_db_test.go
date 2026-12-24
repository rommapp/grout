package grout

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/store"
)

func writeSyncDB(t *testing.T, dataDir string, version int) {
	t.Helper()
	s, err := store.OpenDurable(filepath.Join(dataDir, engine.FileName), version, []store.Table{
		{Name: "sync_records", DDL: []string{"CREATE TABLE sync_records (id INTEGER)"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec("INSERT INTO sync_records (id) VALUES (1)"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestOpenReplacesUnshippedSyncDB(t *testing.T) {
	dir := t.TempDir()
	writeSyncDB(t, dir, 1)
	g := open(t, testOptions(t, dir))
	var version, rows int
	if err := g.saves.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := g.saves.DB.QueryRow("SELECT COUNT(*) FROM sync_records WHERE device_id <> ''").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if version != engine.SchemaVersion || rows != 0 {
		t.Fatalf("version = %d, rows = %d, want %d and 0", version, rows, engine.SchemaVersion)
	}
}

func TestSchemaVersionIsThree(t *testing.T) {
	g := open(t, testOptions(t, t.TempDir()))
	var version int
	if err := g.saves.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 3 {
		t.Fatalf("version = %d, want 3", version)
	}
}

func TestOpenUpgradesSchema2SyncDB(t *testing.T) {
	dir := t.TempDir()
	writeSyncDB(t, dir, 2)
	g := open(t, testOptions(t, dir))
	var version, rows int
	if err := g.saves.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if err := g.saves.DB.QueryRow("SELECT COUNT(*) FROM sync_records").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if version != 3 || rows != 1 {
		t.Fatalf("version = %d, rows = %d, want 3 and 1", version, rows)
	}
}

func TestOpenRefusesUnknownSyncDB(t *testing.T) {
	dir := t.TempDir()
	writeSyncDB(t, dir, 99)
	g, err := Open(context.Background(), testOptions(t, dir))
	if err == nil {
		g.Close()
		t.Fatal("opened a sync.db with schema version 99")
	}
	wantCode(t, err, CodeStorage)
	s, err := store.OpenDurable(filepath.Join(dir, engine.FileName), 99, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var rows int
	if err := s.DB.QueryRow("SELECT COUNT(*) FROM sync_records").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows = %d, want 1", rows)
	}
}
