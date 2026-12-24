package engine

import (
	"bytes"
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/store"
)

func testRecords(t *testing.T) Records {
	t.Helper()
	s, err := store.OpenDurable(filepath.Join(t.TempDir(), FileName), SchemaVersion, Tables(), Upgrades()...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return Records{DB: s.DB}
}

func sampleRecord() Record {
	return Record{
		DeviceID:  "dev-a",
		RomFileID: 7,
		ChannelID: "ch-1",
		Held:      42,
		Hashes:    savesync.Hashes{Content: "c1", Identity: "i1"},
		Shape:     romm.ShapeFolder,
		Format:    romm.FormatNeutral,
		State:     []byte{1, 2, 3},
		PreState:  []byte{9},
		SyncedAt:  time.Date(2026, 12, 1, 10, 30, 0, 123, time.UTC),
	}
}

func TestRecordRoundTrip(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	want := sampleRecord()
	if err := r.PutRecord(ctx, want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Record(ctx, "dev-a", 7)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !got.SyncedAt.Equal(want.SyncedAt) {
		t.Fatalf("synced %v", got.SyncedAt)
	}
	if !bytes.Equal(got.State, want.State) || !bytes.Equal(got.PreState, want.PreState) {
		t.Fatalf("state %v pre %v", got.State, got.PreState)
	}
	got.SyncedAt, want.SyncedAt = time.Time{}, time.Time{}
	got.State, want.State = nil, nil
	got.PreState, want.PreState = nil, nil
	if got.DeviceID != want.DeviceID || got.RomFileID != want.RomFileID || got.ChannelID != want.ChannelID ||
		got.Held != want.Held || got.Hashes != want.Hashes || got.Shape != want.Shape || got.Format != want.Format {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

func TestRecordMissing(t *testing.T) {
	r := testRecords(t)
	_, ok, err := r.Record(context.Background(), "dev-a", 1)
	if err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestPutRecordKeepsPreState(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	rec := sampleRecord()
	if err := r.PutRecord(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if err := r.SetPreState(ctx, "dev-a", 7, []byte{5, 6}); err != nil {
		t.Fatal(err)
	}
	rec.Held = 43
	if err := r.PutRecord(ctx, rec); err != nil {
		t.Fatal(err)
	}
	got, _, _ := r.Record(ctx, "dev-a", 7)
	if got.Held != 43 || string(got.PreState) != "\x05\x06" {
		t.Fatalf("held %d pre %v", got.Held, got.PreState)
	}
	if err := r.SetPreState(ctx, "dev-a", 7, nil); err != nil {
		t.Fatal(err)
	}
	got, _, _ = r.Record(ctx, "dev-a", 7)
	if len(got.PreState) != 0 {
		t.Fatalf("pre %v", got.PreState)
	}
}

func TestChoiceOverwrite(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if _, ok, err := r.Choice(ctx, "dev-a", 3); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if err := r.SetChoice(ctx, "dev-a", 3, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.SetChoice(ctx, "dev-a", 3, "b"); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Choice(ctx, "dev-a", 3)
	if err != nil || !ok || got != "b" {
		t.Fatalf("got %q ok=%v err=%v", got, ok, err)
	}
}

func TestConflictPutAndClear(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	want := Conflict{
		RomFileID:   5,
		GameID:      9,
		ChannelID:   "ch",
		Reason:      savesync.Reasons()[0],
		Local:       savesync.Hashes{Content: "c", Identity: "i"},
		LocalShape:  romm.ShapeSingle,
		LocalFormat: romm.FormatNative,
		HeldID:      1,
		CurrentID:   2,
		Current:     savesync.Hashes{Content: "c2", Identity: "i2"},
		BranchID:    3,
		RecordedAt:  time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
	if err := r.PutConflict(ctx, "dev-a", want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Conflict(ctx, "dev-a", 5)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if !got.RecordedAt.Equal(want.RecordedAt) {
		t.Fatalf("recorded %v", got.RecordedAt)
	}
	got.RecordedAt = want.RecordedAt
	if got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
	if err := r.ClearConflict(ctx, "dev-a", 5); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Conflict(ctx, "dev-a", 5); ok {
		t.Fatal("still present")
	}
}

func TestConflictWithoutLocalSave(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	want := Conflict{
		RomFileID:   5,
		GameID:      9,
		ChannelID:   "ch",
		Reason:      savesync.ReasonConflictStatesFirstSync,
		LocalFormat: romm.FormatNative,
		CurrentID:   2,
		RecordedAt:  time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
	if err := r.PutConflict(ctx, "dev-a", want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Conflict(ctx, "dev-a", 5)
	if err != nil || !ok || got.LocalShape != "" || got.Reason != want.Reason {
		t.Fatalf("got %+v ok=%v err=%v", got, ok, err)
	}
}

func TestRecordsKeyedByDevice(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if err := r.PutRecord(ctx, sampleRecord()); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Record(ctx, "dev-b", 7); ok {
		t.Fatal("found for other device")
	}
}

func TestSetPreStateWithoutRecord(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if err := r.SetPreState(ctx, "dev-a", 7, []byte{4, 5}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := r.Record(ctx, "dev-a", 7)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if got.ChannelID != "" || !bytes.Equal(got.PreState, []byte{4, 5}) {
		t.Fatalf("got %+v", got)
	}
	if err := r.PutRecord(ctx, sampleRecord()); err != nil {
		t.Fatal(err)
	}
	got, _, _ = r.Record(ctx, "dev-a", 7)
	if got.ChannelID != "ch-1" || !bytes.Equal(got.PreState, []byte{4, 5}) {
		t.Fatalf("got %+v", got)
	}
}

func TestRecordsConflictsListsAll(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	got, err := r.Conflicts(ctx, "dev-a")
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v err %v", got, err)
	}
	base := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	for id, offset := range map[int]time.Duration{1: time.Hour, 2: 3 * time.Hour, 3: 2 * time.Hour} {
		c := Conflict{
			RomFileID:   id,
			ChannelID:   "ch",
			Reason:      savesync.Reasons()[0],
			LocalShape:  romm.ShapeSingle,
			LocalFormat: romm.FormatNative,
			RecordedAt:  base.Add(offset),
		}
		if err := r.PutConflict(ctx, "dev-a", c); err != nil {
			t.Fatal(err)
		}
	}
	got, err = r.Conflicts(ctx, "dev-a")
	if err != nil || len(got) != 3 {
		t.Fatalf("got %v err %v", got, err)
	}
	if got[0].RomFileID != 2 || got[1].RomFileID != 3 || got[2].RomFileID != 1 {
		t.Fatalf("order %d %d %d", got[0].RomFileID, got[1].RomFileID, got[2].RomFileID)
	}
}

func TestClearChoice(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if err := r.SetChoice(ctx, "dev-a", 4, "a"); err != nil {
		t.Fatal(err)
	}
	if err := r.ClearChoice(ctx, "dev-a", 4); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.Choice(ctx, "dev-a", 4); ok {
		t.Fatal("choice remains")
	}
	if err := r.ClearChoice(ctx, "dev-a", 4); err != nil {
		t.Fatal(err)
	}
}

func TestChoicesArePerDevice(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if err := r.SetChoice(ctx, "dev-a", 7, "ch-a"); err != nil {
		t.Fatal(err)
	}
	if got, ok, err := r.Choice(ctx, "dev-b", 7); err != nil || ok {
		t.Fatalf("got %q ok=%v err=%v", got, ok, err)
	}
	if got, ok, err := r.Choice(ctx, "dev-a", 7); err != nil || !ok || got != "ch-a" {
		t.Fatalf("got %q ok=%v err=%v", got, ok, err)
	}
}

func TestConflictsArePerDevice(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	c := Conflict{RomFileID: 7, ChannelID: "ch", Reason: savesync.Reasons()[0], LocalShape: romm.ShapeSingle, LocalFormat: romm.FormatNative}
	if err := r.PutConflict(ctx, "dev-a", c); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Conflicts(ctx, "dev-b"); err != nil || len(got) != 0 {
		t.Fatalf("got %v err %v", got, err)
	}
	if got, err := r.Conflicts(ctx, "dev-a"); err != nil || len(got) != 1 || got[0].RomFileID != 7 {
		t.Fatalf("got %v err %v", got, err)
	}
	if err := r.ClearConflict(ctx, "dev-b", 7); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := r.Conflict(ctx, "dev-a", 7); err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
}

func TestGameCoreRoundTrip(t *testing.T) {
	r := testRecords(t)
	ctx := context.Background()
	if _, _, ok, err := r.GameCore(ctx, "dev-a", 7); err != nil || ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if err := r.PutGameCore(ctx, "dev-a", 7, "mgba", ""); err != nil {
		t.Fatal(err)
	}
	core, emulator, ok, err := r.GameCore(ctx, "dev-a", 7)
	if err != nil || !ok || core != "mgba" || emulator != "" {
		t.Fatalf("core=%q emulator=%q ok=%v err=%v", core, emulator, ok, err)
	}
	if err := r.PutGameCore(ctx, "dev-a", 7, "gpsp", "retroarch"); err != nil {
		t.Fatal(err)
	}
	core, emulator, ok, err = r.GameCore(ctx, "dev-a", 7)
	if err != nil || !ok || core != "gpsp" || emulator != "retroarch" {
		t.Fatalf("core=%q emulator=%q ok=%v err=%v", core, emulator, ok, err)
	}
	if _, _, ok, err := r.GameCore(ctx, "dev-b", 7); err != nil || ok {
		t.Fatalf("other device ok=%v err=%v", ok, err)
	}
	if err := r.PutGameCore(ctx, "dev-a", 7, "", "retroarch"); err == nil {
		t.Fatal("accepted an empty core")
	}
	if core, _, _, _ := r.GameCore(ctx, "dev-a", 7); core != "gpsp" {
		t.Fatalf("core %q", core)
	}
}

var schema2 = []string{
	`CREATE TABLE sync_records (
		device_id TEXT NOT NULL,
		rom_file_id INTEGER NOT NULL,
		channel_id TEXT NOT NULL,
		held INTEGER NOT NULL,
		content_hash TEXT NOT NULL,
		identity_hash TEXT NOT NULL,
		shape TEXT NOT NULL CHECK (shape IN ('', 'SINGLE', 'MULTI', 'FOLDER')),
		format TEXT NOT NULL CHECK (format IN ('', 'native', 'neutral')),
		state BLOB,
		pre_state BLOB,
		synced_at TEXT NOT NULL,
		PRIMARY KEY (device_id, rom_file_id)
	)`,
	`CREATE TABLE sync_choices (
		device_id TEXT NOT NULL,
		rom_file_id INTEGER NOT NULL,
		channel_id TEXT NOT NULL,
		PRIMARY KEY (device_id, rom_file_id)
	)`,
	`CREATE TABLE sync_conflicts (
		device_id TEXT NOT NULL,
		rom_file_id INTEGER NOT NULL,
		game_id INTEGER NOT NULL,
		channel_id TEXT NOT NULL,
		reason TEXT NOT NULL CHECK (reason IN ('nothing-no-save', 'nothing-up-to-date', 'push-empty-channel', 'push-local-changed', 'adopt-matches-current', 'adopt-changed-to-current', 'download-first-sync', 'download-local-missing', 'download-server-ahead', 'conflict-first-sync', 'conflict-both-changed', 'conflict-moved', 'conflict-moved-from-older', 'conflict-hardcore-downgrade', 'needs-channel-choice', 'needs-sigil-choice', 'untracked', 'unsupported', 'skip-legacy-saves', 'failed')),
		local_content TEXT NOT NULL,
		local_identity TEXT NOT NULL,
		local_shape TEXT NOT NULL CHECK (local_shape IN ('SINGLE', 'MULTI', 'FOLDER')),
		local_format TEXT NOT NULL CHECK (local_format IN ('native', 'neutral')),
		held_id INTEGER NOT NULL,
		current_id INTEGER NOT NULL,
		current_content TEXT NOT NULL,
		current_identity TEXT NOT NULL,
		branch_id INTEGER NOT NULL,
		recorded_at TEXT NOT NULL,
		PRIMARY KEY (device_id, rom_file_id)
	)`,
	`INSERT INTO sync_records VALUES ('dev-a', 7, 'ch-1', 42, 'c1', 'i1', 'FOLDER', 'neutral', x'010203', x'09', '2026-12-01T10:30:00.000000123Z')`,
	`INSERT INTO sync_choices VALUES ('dev-a', 7, 'ch-1')`,
	`INSERT INTO sync_conflicts VALUES ('dev-a', 5, 9, 'ch', 'conflict-both-changed', 'c', 'i', 'SINGLE', 'native', 1, 2, 'c2', 'i2', 3, '2026-12-01T08:00:00Z')`,
	`PRAGMA user_version = 2`,
}

func writeSchema2(t *testing.T, extra ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), FileName)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, stmt := range append(append([]string{}, schema2...), extra...) {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func schemaOf(t *testing.T, path string) (int, []string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query("SELECT name || ': ' || COALESCE(sql, '') FROM sqlite_master ORDER BY name")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var schema []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		schema = append(schema, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return version, schema
}

func TestUpgradeFromSchema2KeepsRecordsAndConflicts(t *testing.T) {
	path := writeSchema2(t)
	ctx := context.Background()
	s, err := store.OpenDurable(path, SchemaVersion, Tables(), Upgrades()...)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	r := Records{DB: s.DB}

	rec, ok, err := r.Record(ctx, "dev-a", 7)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	want := sampleRecord()
	if rec.ChannelID != want.ChannelID || rec.Held != want.Held || rec.Hashes != want.Hashes || rec.Shape != want.Shape ||
		rec.Format != want.Format || !bytes.Equal(rec.State, want.State) || !bytes.Equal(rec.PreState, want.PreState) ||
		!rec.SyncedAt.Equal(want.SyncedAt) {
		t.Fatalf("got %+v want %+v", rec, want)
	}
	if ch, ok, err := r.Choice(ctx, "dev-a", 7); err != nil || !ok || ch != "ch-1" {
		t.Fatalf("choice %q ok=%v err=%v", ch, ok, err)
	}
	conflict, ok, err := r.Conflict(ctx, "dev-a", 5)
	if err != nil || !ok {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	wantConflict := Conflict{
		RomFileID:   5,
		GameID:      9,
		ChannelID:   "ch",
		Reason:      savesync.ReasonConflictBothChanged,
		Local:       savesync.Hashes{Content: "c", Identity: "i"},
		LocalShape:  romm.ShapeSingle,
		LocalFormat: romm.FormatNative,
		HeldID:      1,
		CurrentID:   2,
		Current:     savesync.Hashes{Content: "c2", Identity: "i2"},
		BranchID:    3,
		RecordedAt:  time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC),
	}
	if conflict != wantConflict {
		t.Fatalf("got %+v want %+v", conflict, wantConflict)
	}

	for i, reason := range savesync.Reasons() {
		c := wantConflict
		c.RomFileID = 100 + i
		c.Reason = reason
		if err := r.PutConflict(ctx, "dev-a", c); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.PutGameCore(ctx, "dev-a", 7, "mgba", ""); err != nil {
		t.Fatal(err)
	}
	var version int
	if err := s.DB.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != 3 {
		t.Fatalf("version %d", version)
	}
}

func TestFailedUpgradeLeavesSchema2(t *testing.T) {
	path := writeSchema2(t,
		"PRAGMA ignore_check_constraints = 1",
		"INSERT INTO sync_conflicts VALUES ('dev-a', 6, 9, 'ch', 'bogus', 'c', 'i', 'SINGLE', 'native', 1, 2, 'c2', 'i2', 3, '')")
	_, before := schemaOf(t, path)
	s, err := store.OpenDurable(path, SchemaVersion, Tables(), Upgrades()...)
	if err == nil {
		s.Close()
		t.Fatal("expected an error")
	}
	version, after := schemaOf(t, path)
	if version != 2 || !slices.Equal(before, after) {
		t.Fatalf("version %d schema %v", version, after)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var conflicts int
	if err := db.QueryRow("SELECT COUNT(*) FROM sync_conflicts").Scan(&conflicts); err != nil {
		t.Fatal(err)
	}
	if conflicts != 2 {
		t.Fatalf("conflicts %d", conflicts)
	}
}
