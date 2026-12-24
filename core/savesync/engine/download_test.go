package engine

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type downloadEnv struct {
	e     *Engine
	srv   *fakeServer
	units *fakeUnits
	root  string
	temp  string
}

func newDownloadEnv(t *testing.T) *downloadEnv {
	t.Helper()
	e, srv := newPushEngine(t)
	w, root := newNativeHost(t)
	units := newFakeUnits()
	e.Host = w
	e.Units = units
	e.BackupDir = t.TempDir()
	e.BackupLimit = 5
	return &downloadEnv{e: e, srv: srv, units: units, root: root, temp: e.TempDir}
}

func (d *downloadEnv) real(p string) string {
	return filepath.Join(d.root, filepath.FromSlash(p))
}

func hashOf(t *testing.T, b []byte) savesync.Hashes {
	t.Helper()
	h, err := savesync.HashBlob(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func (d *downloadEnv) snapshot(t *testing.T, id int, body []byte, shape romm.SaveShape, format romm.SaveFormat) romm.Snapshot {
	t.Helper()
	h := hashOf(t, body)
	d.srv.Bodies[id] = body
	snap := romm.Snapshot{ID: id, Save: &romm.SnapshotSave{
		ID:           id,
		ContentHash:  h.Content,
		IdentityHash: h.Identity,
		Shape:        shape,
		Format:       format,
		DownloadPath: "/dl",
		FileName:     "Game [2026-12-23_12-00-00-000].srm",
	}}
	d.srv.Snapshots[id] = snap
	return snap
}

func channelTarget() target {
	return target{Channel: &romm.Channel{ID: "ch-1", Label: "Main"}}
}

func nativeLocal(dir, name string) local {
	return local{Loc: firmware.SaveLocation{Dir: dir}, Name: name, Format: romm.FormatNative}
}

func restoreLocal() local {
	l := neutralLocal()
	l.Loc = firmware.SaveLocation{Dir: "/saves"}
	l.Req = UnitRequest{Root: "/r1"}
	return l
}

func (d *downloadEnv) tempEntries(t *testing.T) int {
	t.Helper()
	entries, err := os.ReadDir(d.temp)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return len(entries)
}

func TestPlacementTable(t *testing.T) {
	cases := []struct {
		format romm.SaveFormat
		shape  romm.SaveShape
		folder bool
		want   placementKind
	}{
		{romm.FormatNeutral, romm.ShapeSingle, true, placeRestore},
		{romm.FormatNeutral, romm.ShapeMulti, true, placeRestore},
		{romm.FormatNeutral, romm.ShapeSingle, false, placeNative},
		{romm.FormatNeutral, romm.ShapeMulti, false, placeNative},
		{romm.FormatNeutral, romm.ShapeFolder, false, placeUnsupported},
		{romm.FormatNative, romm.ShapeSingle, false, placeNative},
		{romm.FormatNative, romm.ShapeMulti, false, placeNative},
		{romm.FormatNative, romm.ShapeSingle, true, placePrimary},
		{romm.FormatNative, romm.ShapeMulti, true, placeUnsupported},
	}
	for _, c := range cases {
		if got := placementFor(c.format, c.shape, c.folder); got != c.want {
			t.Errorf("placementFor(%s, %s, %v) = %v, want %v", c.format, c.shape, c.folder, got, c.want)
		}
	}
}

func TestPlacementEmptyFormat(t *testing.T) {
	cases := []struct {
		name   string
		shape  romm.SaveShape
		folder bool
		want   placementKind
	}{
		{"empty shape native", "", false, placeNative},
		{"single native", romm.ShapeSingle, false, placeNative},
		{"empty shape primary", "", true, placePrimary},
		{"single primary", romm.ShapeSingle, true, placePrimary},
		{"folder unsupported", romm.ShapeFolder, false, placeUnsupported},
		{"multi unsupported", romm.ShapeMulti, false, placeUnsupported},
		{"multi primary unsupported", romm.ShapeMulti, true, placeUnsupported},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := placementFor("", c.shape, c.folder); got != c.want {
				t.Errorf("placementFor(\"\", %q, %v) = %v, want %v", c.shape, c.folder, got, c.want)
			}
		})
	}
}

func TestDownloadEmptyFormatPlacesSingle(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 23, []byte("copied-save"), "", "")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), nativeLocal("/saves", "g.srm"), cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "copied-save" {
		t.Fatalf("card = %q", got)
	}
	if line.Outcome != OutcomeDone || line.Reason == savesync.ReasonUnsupported {
		t.Fatalf("line = %+v", line)
	}
}

func TestDownloadNeutralRestores(t *testing.T) {
	d := newDownloadEnv(t)
	unit := []byte("neutral-unit")
	cur := d.snapshot(t, 21, unit, romm.ShapeFolder, romm.FormatNeutral)
	h := hashOf(t, unit)
	d.units.scriptRestore("/r1", collectResult{C: Collected{Hashes: h, State: []byte{9}}})
	l := restoreLocal()
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, true, &line); err != nil {
		t.Fatal(err)
	}
	if len(d.units.Restored) != 1 || !bytes.Equal(d.units.Restored[0].Unit, unit) || !d.units.Restored[0].Request.OverwriteLocal {
		t.Fatalf("restore calls = %+v", d.units.Restored)
	}
	if got := d.units.Restored[0].Request.UnitName; got != cur.Save.FileName {
		t.Fatalf("unit name = %q", got)
	}
	if len(d.srv.HoldCalls) != 1 || d.srv.HoldCalls[0] != 21 {
		t.Fatalf("hold calls = %v", d.srv.HoldCalls)
	}
	rec, ok, err := d.e.Records.Record(context.Background(), "dev-a", 7)
	if err != nil || !ok {
		t.Fatalf("record: %v %v", ok, err)
	}
	if rec.ChannelID != "ch-1" || rec.Held != 21 || rec.Hashes != h || rec.Shape != romm.ShapeFolder || rec.Format != romm.FormatNeutral || !bytes.Equal(rec.State, []byte{9}) {
		t.Fatalf("record = %+v", rec)
	}
	if line.Outcome != OutcomeDone || line.Snapshot == nil || *line.Snapshot != 21 || line.Backup == "" {
		t.Fatalf("line = %+v", line)
	}
	if d.tempEntries(t) != 0 {
		t.Fatal("temp not empty")
	}
}

func TestDownloadNativeSingle(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "old")
	cur := d.snapshot(t, 22, []byte("new-save"), romm.ShapeSingle, romm.FormatNative)
	old := hashOf(t, []byte("old"))
	l := nativeLocal("/saves", "g.srm")
	l.Save = &old
	l.Shape = romm.ShapeSingle
	members, err := NativeMembers(d.e.Host, "/saves", "g.srm")
	if err != nil {
		t.Fatal(err)
	}
	l.Members = members
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "new-save" {
		t.Fatalf("card = %q", got)
	}
	if line.Backup == "" {
		t.Fatal("no backup path")
	}
	b, err := os.ReadFile(filepath.Join(line.Backup, "g.srm"))
	if err != nil || string(b) != "old" {
		t.Fatalf("backup = %q, %v", b, err)
	}
	rec, ok, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if !ok || rec.Hashes != hashOf(t, []byte("new-save")) || rec.Format != romm.FormatNative || rec.Shape != romm.ShapeSingle || rec.Held != 22 {
		t.Fatalf("record = %+v", rec)
	}
}

func TestDownloadNativeIntoNeutralFolderUsesPrimary(t *testing.T) {
	d := newDownloadEnv(t)
	body := []byte("native-bytes")
	cur := d.snapshot(t, 23, body, romm.ShapeSingle, romm.FormatNative)
	h := hashOf(t, body)
	root := d.real("/saves")
	d.units.Primaries[root] = primaryResult{Path: filepath.Join(root, "sub", "g.srm")}
	d.units.script(root, collectResult{C: Collected{Hashes: h, State: []byte{7}}})
	l := local{Loc: firmware.SaveLocation{Dir: "/saves"}, Neutral: true, Format: romm.FormatNeutral, Req: UnitRequest{Root: root}}
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/sub/g.srm"); got != "native-bytes" {
		t.Fatalf("card = %q", got)
	}
	if len(d.units.PrimaryReqs) != 1 || len(d.units.Collected) != 1 {
		t.Fatalf("primary %d collect %d", len(d.units.PrimaryReqs), len(d.units.Collected))
	}
	rec, _, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if !bytes.Equal(rec.State, []byte{7}) || rec.Held != 23 || rec.Format != romm.FormatNative {
		t.Fatalf("record = %+v", rec)
	}
	if line.Outcome != OutcomeDone {
		t.Fatalf("line = %+v", line)
	}
}

func TestDownloadNeutralSingleIntoNativeFolder(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 24, []byte("single-unit"), romm.ShapeSingle, romm.FormatNeutral)
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "single-unit" {
		t.Fatalf("card = %q", got)
	}
	rec, _, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if rec.Format != romm.FormatNeutral || rec.Held != 24 {
		t.Fatalf("record = %+v", rec)
	}
}

func TestDownloadNeutralOneFileZipIntoNativeFolder(t *testing.T) {
	d := newDownloadEnv(t)
	blob, err := os.ReadFile(makeZip(t, t.TempDir(), map[string]string{"save.sram": "gba-save"}, []string{"save.sram"}))
	if err != nil {
		t.Fatal(err)
	}
	cur := d.snapshot(t, 26, blob, romm.ShapeMulti, romm.FormatNeutral)
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "gba-save" {
		t.Fatalf("card = %q", got)
	}
	if line.Outcome != OutcomeDone {
		t.Fatalf("line = %+v", line)
	}
	rec, _, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if rec.Format != romm.FormatNeutral || rec.Held != 26 {
		t.Fatalf("record = %+v", rec)
	}
}

func TestDownloadNeutralSaveWithClockIntoNativeFolder(t *testing.T) {
	d := newDownloadEnv(t)
	blob, err := os.ReadFile(makeZip(t, t.TempDir(), map[string]string{"save.sram": "gbc-save", "save.rtc": "clock"}, []string{"save.sram", "save.rtc"}))
	if err != nil {
		t.Fatal(err)
	}
	cur := d.snapshot(t, 27, blob, romm.ShapeMulti, romm.FormatNeutral)
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if get(t, d.root, "/saves/g.srm") != "gbc-save" || get(t, d.root, "/saves/g.rtc") != "clock" {
		t.Fatal("save and clock not placed under the game's names")
	}
	if line.Outcome != OutcomeDone {
		t.Fatalf("line = %+v", line)
	}
}

func TestReasonUnsupported(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 25, []byte("x"), romm.ShapeFolder, romm.FormatNeutral)
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if len(d.srv.DownloadCalls) != 0 || len(d.srv.HoldCalls) != 0 {
		t.Fatalf("downloads %d holds %d", len(d.srv.DownloadCalls), len(d.srv.HoldCalls))
	}
	if line.Reason != savesync.ReasonUnsupported || line.Outcome != OutcomeSkipped {
		t.Fatalf("line = %+v", line)
	}
}

func TestDownloadHashMismatchWritesNothing(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "old")
	cur := d.snapshot(t, 26, []byte("expected"), romm.ShapeSingle, romm.FormatNative)
	d.srv.Bodies[26] = []byte("tampered")
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err == nil {
		t.Fatal("expected error")
	}
	if len(d.srv.HoldCalls) != 0 {
		t.Fatal("held after mismatch")
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "old" {
		t.Fatalf("card = %q", got)
	}
	if d.tempEntries(t) != 0 {
		t.Fatal("temp not empty")
	}
}

func TestDownloadCancelledLeavesCardUntouched(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "old")
	cur := d.snapshot(t, 27, []byte("new"), romm.ShapeSingle, romm.FormatNative)
	d.srv.Block = true
	l := nativeLocal("/saves", "g.srm")
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(30*time.Millisecond, cancel)
	var line Line
	err := d.e.download(ctx, pushGame(), channelTarget(), l, cur, false, &line)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "old" {
		t.Fatalf("card = %q", got)
	}
	if len(d.srv.HoldCalls) != 0 || d.tempEntries(t) != 0 {
		t.Fatal("hold or temp leftovers")
	}
}

func TestDownloadCurrentWithoutSaveClaimsOnly(t *testing.T) {
	d := newDownloadEnv(t)
	cur := romm.Snapshot{ID: 28}
	d.srv.Snapshots[28] = cur
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if len(d.srv.DownloadCalls) != 0 || len(d.srv.HoldCalls) != 1 || d.srv.HoldCalls[0] != 28 {
		t.Fatalf("downloads %v holds %v", d.srv.DownloadCalls, d.srv.HoldCalls)
	}
	rec, ok, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if !ok || rec.Held != 28 || rec.Hashes != (savesync.Hashes{}) || rec.ChannelID != "ch-1" {
		t.Fatalf("record = %+v", rec)
	}
	if line.Outcome != OutcomeDone || line.Snapshot == nil || *line.Snapshot != 28 {
		t.Fatalf("line = %+v", line)
	}
	if _, err := os.Stat(d.real("/saves/g.srm")); !os.IsNotExist(err) {
		t.Fatal("card written")
	}
}

func TestDownloadClaimsAfterVerify(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "old")
	cur := d.snapshot(t, 29, []byte("fresh"), romm.ShapeSingle, romm.FormatNative)
	var seen string
	d.srv.OnHold = func() { seen = get(t, d.root, "/saves/g.srm") }
	l := nativeLocal("/saves", "g.srm")
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if seen != "fresh" {
		t.Fatalf("card at hold = %q", seen)
	}
}

func TestDownloadLocalChangedRecordsConflict(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 30, []byte("unit"), romm.ShapeFolder, romm.FormatNeutral)
	d.units.scriptRestore("/r1", collectResult{Err: ErrLocalChanged})
	l := restoreLocal()
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if len(d.srv.HoldCalls) != 0 {
		t.Fatal("held on conflict")
	}
	c, ok, err := d.e.Records.Conflict(context.Background(), "dev-a", 7)
	if err != nil || !ok {
		t.Fatalf("conflict: %v %v", ok, err)
	}
	if c.Reason != savesync.ReasonConflictBothChanged || c.ChannelID != "ch-1" || c.CurrentID != 30 || c.Local != *l.Save {
		t.Fatalf("conflict = %+v", c)
	}
	if line.Outcome != OutcomeRecorded || line.Reason != savesync.ReasonConflictBothChanged {
		t.Fatalf("line = %+v", line)
	}
}

func TestDownloadNeedsChoiceSkips(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 31, []byte("unit"), romm.ShapeFolder, romm.FormatNeutral)
	d.units.scriptRestore("/r1", collectResult{Err: ErrNeedsChoice})
	l := restoreLocal()
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if line.Reason != savesync.ReasonNeedsSigilChoice || line.Outcome != OutcomeSkipped || len(d.srv.HoldCalls) != 0 {
		t.Fatalf("line = %+v holds %v", line, d.srv.HoldCalls)
	}
}

func TestDownloadRereadMismatchKeepsBackup(t *testing.T) {
	d := newDownloadEnv(t)
	cur := d.snapshot(t, 32, []byte("unit"), romm.ShapeFolder, romm.FormatNeutral)
	d.units.scriptRestore("/r1", collectResult{C: Collected{Hashes: savesync.Hashes{Content: "other", Identity: "other"}}})
	l := restoreLocal()
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err == nil {
		t.Fatal("expected error")
	}
	if len(d.srv.HoldCalls) != 0 {
		t.Fatal("held after mismatch")
	}
	if line.Backup == "" {
		t.Fatal("backup not reported")
	}
	if _, err := os.Stat(line.Backup); err != nil {
		t.Fatal(err)
	}
}

func TestAdoptClaimsWithoutWriting(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "same")
	h := hashOf(t, []byte("same"))
	l := nativeLocal("/saves", "g.srm")
	l.Save = &h
	l.Shape = romm.ShapeSingle
	cur := romm.Snapshot{ID: 33, Save: &romm.SnapshotSave{ContentHash: h.Content, IdentityHash: h.Identity}}
	d.srv.Snapshots[33] = cur
	var line Line
	if err := d.e.adopt(context.Background(), pushGame(), channelTarget(), l, cur, &line); err != nil {
		t.Fatal(err)
	}
	if len(d.srv.DownloadCalls) != 0 || len(d.srv.HoldCalls) != 1 || d.srv.HoldCalls[0] != 33 {
		t.Fatalf("downloads %v holds %v", d.srv.DownloadCalls, d.srv.HoldCalls)
	}
	rec, ok, _ := d.e.Records.Record(context.Background(), "dev-a", 7)
	if !ok || rec.Held != 33 || rec.Hashes != h || rec.Shape != romm.ShapeSingle || rec.Format != romm.FormatNative {
		t.Fatalf("record = %+v", rec)
	}
	if entries, _ := os.ReadDir(d.e.BackupDir); len(entries) != 0 {
		t.Fatal("backup written")
	}
	if line.Outcome != OutcomeDone || line.Snapshot == nil || *line.Snapshot != 33 || line.Backup != "" {
		t.Fatalf("line = %+v", line)
	}
}

func seedBackups(t *testing.T, d *downloadEnv, names ...string) {
	t.Helper()
	for _, n := range names {
		if err := os.MkdirAll(filepath.Join(d.e.BackupDir, "3", n), 0755); err != nil {
			t.Fatal(err)
		}
	}
}

func backupNames(t *testing.T, d *downloadEnv) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(d.e.BackupDir, "3"))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, en := range entries {
		out = append(out, en.Name())
	}
	return out
}

func TestDownloadSkipKeepsOlderBackups(t *testing.T) {
	for name, failure := range map[string]error{"needs choice": ErrNeedsChoice, "local changed": ErrLocalChanged} {
		t.Run(name, func(t *testing.T) {
			d := newDownloadEnv(t)
			d.e.BackupLimit = 2
			seedBackups(t, d, "20261201T000001Z", "20261201T000002Z")
			cur := d.snapshot(t, 40, []byte("unit"), romm.ShapeFolder, romm.FormatNeutral)
			d.units.scriptRestore("/r1", collectResult{Err: failure})
			var line Line
			if err := d.e.download(context.Background(), pushGame(), channelTarget(), restoreLocal(), cur, false, &line); err != nil {
				t.Fatal(err)
			}
			if got := backupNames(t, d); len(got) != 2 || got[0] != "20261201T000001Z" || got[1] != "20261201T000002Z" {
				t.Fatalf("backups = %v", got)
			}
			if line.Backup != "" {
				t.Fatalf("line.Backup = %q", line.Backup)
			}
		})
	}
}

func TestDownloadUnplaceableSkipKeepsOlderBackups(t *testing.T) {
	d := newDownloadEnv(t)
	d.e.BackupLimit = 2
	seedBackups(t, d, "20261201T000001Z", "20261201T000002Z")
	put(t, d.root, "/saves/g.srm", "old")
	cur := d.snapshot(t, 41, []byte("not a zip"), romm.ShapeMulti, romm.FormatNative)
	old := hashOf(t, []byte("old"))
	l := nativeLocal("/saves", "g.srm")
	l.Save = &old
	members, err := NativeMembers(d.e.Host, "/saves", "g.srm")
	if err != nil {
		t.Fatal(err)
	}
	l.Members = members
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if line.Outcome != OutcomeSkipped || line.Backup != "" {
		t.Fatalf("line = %+v", line)
	}
	if got := backupNames(t, d); len(got) != 2 {
		t.Fatalf("backups = %v", got)
	}
}

func TestDownloadNativeSingleReplacesStaleClock(t *testing.T) {
	d := newDownloadEnv(t)
	put(t, d.root, "/saves/g.srm", "old")
	put(t, d.root, "/saves/g.rtc", "clock")
	cur := d.snapshot(t, 42, []byte("new-save"), romm.ShapeSingle, romm.FormatNative)
	old, err := NativeMembers(d.e.Host, "/saves", "g.srm")
	if err != nil {
		t.Fatal(err)
	}
	unit, err := savesync.HashMembers(old)
	if err != nil {
		t.Fatal(err)
	}
	l := nativeLocal("/saves", "g.srm")
	l.Save = &unit.Hashes
	l.Members = old
	var line Line
	if err := d.e.download(context.Background(), pushGame(), channelTarget(), l, cur, false, &line); err != nil {
		t.Fatal(err)
	}
	if got := get(t, d.root, "/saves/g.srm"); got != "new-save" {
		t.Fatalf("card = %q", got)
	}
	if _, err := os.Stat(d.real("/saves/g.rtc")); !os.IsNotExist(err) {
		t.Fatal("stale clock kept")
	}
	if len(d.srv.HoldCalls) != 1 || line.Outcome != OutcomeDone {
		t.Fatalf("line = %+v holds %v", line, d.srv.HoldCalls)
	}
	if b, err := os.ReadFile(filepath.Join(line.Backup, "g.rtc")); err != nil || string(b) != "clock" {
		t.Fatalf("backup clock = %q, %v", b, err)
	}
}
