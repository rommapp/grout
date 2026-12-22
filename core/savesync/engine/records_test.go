package engine

import (
	"bytes"
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/store"
)

func testRecords(t *testing.T) Records {
	t.Helper()
	s, err := store.OpenDurable(filepath.Join(t.TempDir(), FileName), SchemaVersion, Tables())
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
