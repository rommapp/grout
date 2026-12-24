package engine

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

var pushNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

func newPushEngine(t *testing.T) (*Engine, *fakeServer) {
	t.Helper()
	srv := newFakeServer()
	return &Engine{
		Server:   srv,
		Records:  testRecords(t),
		DeviceID: "dev-a",
		TempDir:  t.TempDir(),
		Clock:    func() time.Time { return pushNow },
	}, srv
}

func neutralLocal() local {
	return local{
		Neutral:  true,
		Save:     &savesync.Hashes{Content: "c1", Identity: "i1"},
		Shape:    romm.ShapeFolder,
		Format:   romm.FormatNeutral,
		Data:     []byte("unit-bytes"),
		Artifact: "game.sigil",
		State:    []byte{4, 5},
		PreState: []byte{6},
	}
}

func pushGame() Game {
	return Game{ID: 3, Name: "Game", RomFileID: 7}
}

func intp(i int) *int { return &i }

func written(id int) romm.PushResult {
	return romm.PushResult{Kind: romm.PushWritten, Snapshot: &romm.Snapshot{ID: id}}
}

func TestPushNewChannelManifest(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: written(11)}}
	var line Line
	err := e.push(context.Background(), pushGame(), target{Create: true}, neutralLocal(), false, &line)
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.PushCalls) != 1 {
		t.Fatalf("pushes = %d", len(srv.PushCalls))
	}
	call := srv.PushCalls[0]
	m := call.Manifest
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(m.ChannelID) {
		t.Fatalf("channel id %q", m.ChannelID)
	}
	if m.Label != "default" || m.ExpectedCurrentID != nil || m.RomFileID != 7 || call.FileName != "" {
		t.Fatalf("manifest %+v file %q", m, call.FileName)
	}
	if m.Save.Hash != "c1" || m.Save.Shape != romm.ShapeFolder || m.Save.Format != romm.FormatNeutral {
		t.Fatalf("save %+v", m.Save)
	}
	if call.DeviceID != "dev-a" {
		t.Fatalf("device %q", call.DeviceID)
	}
	rec, ok, _ := e.Records.Record(context.Background(), "dev-a", 7)
	if !ok || rec.Held != 11 || rec.ChannelID != m.ChannelID {
		t.Fatalf("record %+v", rec)
	}
	if line.Outcome != OutcomeDone || line.Snapshot == nil || *line.Snapshot != 11 || line.ChannelID != m.ChannelID || line.ChannelLabel != "default" {
		t.Fatalf("line %+v", line)
	}
}

func TestPushRelistFindsDefault(t *testing.T) {
	e, srv := newPushEngine(t)
	id := 7
	srv.Channel = []romm.Channel{{ID: "existing", Label: "default", IsOwn: true, RomFileID: &id}}
	err := e.push(context.Background(), pushGame(), target{Create: true}, neutralLocal(), false, &Line{})
	if !errors.Is(err, errChannelAppeared) {
		t.Fatalf("err = %v", err)
	}
	if len(srv.PushCalls) != 0 {
		t.Fatal("pushed")
	}
}

func TestPushExistingChannelExpectsCurrent(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: written(12)}}
	ch := &romm.Channel{ID: "ch-1", Label: "Main", CurrentSnapshotID: intp(9)}
	var line Line
	if err := e.push(context.Background(), pushGame(), target{Channel: ch, Label: "Main"}, neutralLocal(), false, &line); err != nil {
		t.Fatal(err)
	}
	m := srv.PushCalls[0].Manifest
	if m.ChannelID != "ch-1" || m.Label != "" || m.ExpectedCurrentID == nil || *m.ExpectedCurrentID != 9 {
		t.Fatalf("manifest %+v", m)
	}
	if len(srv.ChannelCalls) != 0 {
		t.Fatal("relisted")
	}
	if line.ChannelLabel != "Main" {
		t.Fatalf("line %+v", line)
	}
}

func TestPushResendsMissingPart(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(13)},
	}
	if err := e.push(context.Background(), pushGame(), target{Create: true}, neutralLocal(), false, &Line{}); err != nil {
		t.Fatal(err)
	}
	if len(srv.PushCalls) != 2 {
		t.Fatalf("pushes = %d", len(srv.PushCalls))
	}
	c := srv.PushCalls[1]
	if c.FileName != "game.sigil" || string(c.Body) != "unit-bytes" {
		t.Fatalf("part %q %q", c.FileName, c.Body)
	}
	if srv.PushCalls[0].Manifest.ChannelID != c.Manifest.ChannelID {
		t.Fatal("channel id changed between pushes")
	}
}

func TestPushSecondMissingFails(t *testing.T) {
	e, srv := newPushEngine(t)
	missing := romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}
	srv.Pushes = []pushResult{{R: missing}, {R: missing}}
	err := e.push(context.Background(), pushGame(), target{Create: true}, neutralLocal(), false, &Line{})
	if err == nil || !bytes.Contains([]byte(err.Error()), []byte("save")) {
		t.Fatalf("err = %v", err)
	}
	if _, ok, _ := e.Records.Record(context.Background(), "dev-a", 7); ok {
		t.Fatal("record written")
	}
}

func memberOf(name, body string) savesync.Member {
	return savesync.Member{Name: name, Open: func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader([]byte(body))), nil
	}}
}

func TestPushNativeSingleSendsFile(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(14)},
	}
	l := local{
		Name:    "Game",
		Save:    &savesync.Hashes{Content: "c", Identity: "c"},
		Shape:   romm.ShapeSingle,
		Format:  romm.FormatNative,
		Members: []savesync.Member{memberOf("Game.srm", "raw")},
	}
	if err := e.push(context.Background(), pushGame(), target{Create: true}, l, false, &Line{}); err != nil {
		t.Fatal(err)
	}
	c := srv.PushCalls[1]
	if c.FileName != "Game.srm" || string(c.Body) != "raw" {
		t.Fatalf("part %q %q", c.FileName, c.Body)
	}
}

func TestPushNativeMultiSendsZip(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(15)},
	}
	members := []savesync.Member{memberOf("a.sav", "aaa"), memberOf("b.sav", "bbb")}
	unit, err := savesync.HashMembers(members)
	if err != nil {
		t.Fatal(err)
	}
	l := local{
		Name:    "Game",
		Save:    &unit.Hashes,
		Shape:   unit.Shape,
		Format:  romm.FormatNative,
		Members: members,
	}
	if err := e.push(context.Background(), pushGame(), target{Create: true}, l, false, &Line{}); err != nil {
		t.Fatal(err)
	}
	c := srv.PushCalls[1]
	if c.FileName != "Game.zip" {
		t.Fatalf("name %q", c.FileName)
	}
	got, err := savesync.HashBlob(bytes.NewReader(c.Body), int64(len(c.Body)))
	if err != nil {
		t.Fatal(err)
	}
	if got != *l.Save {
		t.Fatalf("hash %+v want %+v", got, *l.Save)
	}
	if _, err := zip.NewReader(bytes.NewReader(c.Body), int64(len(c.Body))); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(e.TempDir)
	if len(entries) != 0 {
		t.Fatalf("temp files left: %d", len(entries))
	}
}

func movedResult() romm.PushResult {
	return romm.PushResult{
		Kind:     romm.PushMoved,
		Reason:   romm.ReasonMoved,
		Snapshot: &romm.Snapshot{ID: 21},
		Current:  &romm.Snapshot{ID: 20, Save: &romm.SnapshotSave{ContentHash: "cc", IdentityHash: "ci"}},
	}
}

func TestPushMovedRecordsConflict(t *testing.T) {
	e, srv := newPushEngine(t)
	if err := e.Records.PutRecord(context.Background(), Record{DeviceID: "dev-a", RomFileID: 7, ChannelID: "ch-1", Held: 9, SyncedAt: pushNow}); err != nil {
		t.Fatal(err)
	}
	srv.Pushes = []pushResult{{R: movedResult()}}
	ch := &romm.Channel{ID: "ch-1", CurrentSnapshotID: intp(9)}
	var line Line
	if err := e.push(context.Background(), pushGame(), target{Channel: ch, Label: "Main"}, neutralLocal(), false, &line); err != nil {
		t.Fatal(err)
	}
	c, ok, _ := e.Records.Conflict(context.Background(), "dev-a", 7)
	if !ok {
		t.Fatal("no conflict")
	}
	if c.Reason != savesync.ReasonConflictMoved || c.BranchID != 21 || c.CurrentID != 20 || c.HeldID != 9 || c.GameID != 3 || c.ChannelID != "ch-1" {
		t.Fatalf("conflict %+v", c)
	}
	if c.Local != (savesync.Hashes{Content: "c1", Identity: "i1"}) || c.LocalFormat != romm.FormatNeutral || c.LocalShape != romm.ShapeFolder {
		t.Fatalf("local %+v", c)
	}
	if c.Current != (savesync.Hashes{Content: "cc", Identity: "ci"}) || !c.RecordedAt.Equal(pushNow) {
		t.Fatalf("current %+v", c)
	}
	if line.Outcome != OutcomeRecorded || line.Reason != savesync.ReasonConflictMoved {
		t.Fatalf("line %+v", line)
	}
	rec, _, _ := e.Records.Record(context.Background(), "dev-a", 7)
	if rec.Held != 9 {
		t.Fatalf("record changed %+v", rec)
	}
}

func TestPushMovedWithoutRecordWritesNoRecord(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: movedResult()}}
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &Line{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := e.Records.Record(context.Background(), "dev-a", 7); ok {
		t.Fatal("record written")
	}
}

func TestPushHardcoreDowngradeRecorded(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: romm.PushResult{Kind: romm.PushHardcoreDowngrade, Current: &romm.Snapshot{ID: 30}}}}
	var line Line
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &line); err != nil {
		t.Fatal(err)
	}
	c, ok, _ := e.Records.Conflict(context.Background(), "dev-a", 7)
	if !ok || c.Reason != savesync.ReasonConflictHardcoreDowngrade || c.CurrentID != 30 || c.BranchID != 0 {
		t.Fatalf("conflict %+v", c)
	}
	if line.Outcome != OutcomeRecorded || line.Reason != savesync.ReasonConflictHardcoreDowngrade {
		t.Fatalf("line %+v", line)
	}
}

func TestPushApproveSetsFlag(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: written(16)}}
	l := neutralLocal()
	l.Hardcore = true
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, l, true, &Line{}); err != nil {
		t.Fatal(err)
	}
	m := srv.PushCalls[0].Manifest
	if !m.ApproveHardcoreDowngrade || !m.IsHardcore {
		t.Fatalf("manifest %+v", m)
	}
}

func TestPushStoresSigilState(t *testing.T) {
	e, srv := newPushEngine(t)
	if err := e.Records.SetPreState(context.Background(), "dev-a", 7, []byte{6}); err != nil {
		t.Fatal(err)
	}
	srv.Pushes = []pushResult{{R: romm.PushResult{Kind: romm.PushUnchanged, Snapshot: &romm.Snapshot{ID: 17}}}}
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &Line{}); err != nil {
		t.Fatal(err)
	}
	rec, ok, _ := e.Records.Record(context.Background(), "dev-a", 7)
	if !ok || !bytes.Equal(rec.State, []byte{4, 5}) || len(rec.PreState) != 0 {
		t.Fatalf("record %+v", rec)
	}
	if rec.Hashes != (savesync.Hashes{Content: "c1", Identity: "i1"}) || rec.Shape != romm.ShapeFolder || rec.Format != romm.FormatNeutral || !rec.SyncedAt.Equal(pushNow) {
		t.Fatalf("record %+v", rec)
	}
}

func TestPushClearsConflictOnSuccess(t *testing.T) {
	e, srv := newPushEngine(t)
	if err := e.Records.PutConflict(context.Background(), "dev-a", Conflict{RomFileID: 7, Reason: savesync.ReasonConflictMoved, LocalShape: romm.ShapeFolder, LocalFormat: romm.FormatNeutral}); err != nil {
		t.Fatal(err)
	}
	srv.Pushes = []pushResult{{R: written(18)}}
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &Line{}); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := e.Records.Conflict(context.Background(), "dev-a", 7); ok {
		t.Fatal("conflict kept")
	}
}

func TestPushConflictHeldFromOtherChannelIsZero(t *testing.T) {
	e, srv := newPushEngine(t)
	if err := e.Records.PutRecord(context.Background(), Record{DeviceID: "dev-a", RomFileID: 7, ChannelID: "ch-old", Held: 9, SyncedAt: pushNow}); err != nil {
		t.Fatal(err)
	}
	srv.Pushes = []pushResult{{R: movedResult()}}
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &Line{}); err != nil {
		t.Fatal(err)
	}
	c, ok, _ := e.Records.Conflict(context.Background(), "dev-a", 7)
	if !ok || c.HeldID != 0 {
		t.Fatalf("conflict %+v", c)
	}
}

func TestPushWithoutChannelOrCreateIsError(t *testing.T) {
	e, srv := newPushEngine(t)
	if err := e.push(context.Background(), pushGame(), target{}, neutralLocal(), false, &Line{}); err == nil {
		t.Fatal("no error")
	}
	if len(srv.PushCalls) != 0 {
		t.Fatal("pushed")
	}
}

func TestPushParentNotFoundIsError(t *testing.T) {
	e, srv := newPushEngine(t)
	srv.Pushes = []pushResult{{R: romm.PushResult{Kind: romm.PushParentNotFound}}}
	if err := e.push(context.Background(), pushGame(), target{Channel: &romm.Channel{ID: "ch-1"}}, neutralLocal(), false, &Line{}); err == nil {
		t.Fatal("no error")
	}
}

func TestPushRetriesOnceWithoutMissingParent(t *testing.T) {
	notFound := pushResult{R: romm.PushResult{Kind: romm.PushParentNotFound}}
	ch := &romm.Channel{ID: "ch-1", Label: "Main"}
	cases := []struct {
		name   string
		parent *int
		script []pushResult
		calls  int
		ok     bool
	}{
		{"retry succeeds", intp(3), []pushResult{notFound, {R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}}, {R: written(14)}}, 3, true},
		{"retry fails once", intp(3), []pushResult{notFound, notFound, {R: written(14)}}, 2, false},
		{"no parent named", nil, []pushResult{notFound, {R: written(14)}}, 1, false},
	}
	for _, c := range cases {
		e, srv := newPushEngine(t)
		srv.Pushes = c.script
		var line Line
		err := e.push(context.Background(), pushGame(), target{Channel: ch, Label: "Main", Parent: c.parent}, neutralLocal(), false, &line)
		if (err == nil) != c.ok || len(srv.PushCalls) != c.calls {
			t.Fatalf("%s: err %v pushes %d", c.name, err, len(srv.PushCalls))
		}
		if c.parent != nil {
			if p := srv.PushCalls[0].Manifest.ParentSnapshotID; p == nil || *p != 3 {
				t.Fatalf("%s: first parent %v", c.name, p)
			}
			for _, call := range srv.PushCalls[1:] {
				if call.Manifest.ParentSnapshotID != nil {
					t.Fatalf("%s: retry names parent %v", c.name, *call.Manifest.ParentSnapshotID)
				}
			}
		}
		if c.ok {
			rec, _, _ := e.Records.Record(context.Background(), "dev-a", 7)
			if rec.Held != 14 || line.Outcome != OutcomeDone || string(srv.PushCalls[2].Body) != "unit-bytes" {
				t.Fatalf("%s: record %+v line %+v", c.name, rec, line)
			}
		}
	}
}

func TestPushNativeMultiCreatesTempDir(t *testing.T) {
	e, srv := newPushEngine(t)
	e.TempDir = filepath.Join(t.TempDir(), "missing", "tmp")
	srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(15)},
	}
	members := []savesync.Member{memberOf("Game.srm", "aaa"), memberOf("Game.rtc", "bbb")}
	unit, err := savesync.HashMembers(members)
	if err != nil {
		t.Fatal(err)
	}
	l := local{
		Name:    "Game.srm",
		Save:    &unit.Hashes,
		Shape:   unit.Shape,
		Format:  romm.FormatNative,
		Members: members,
	}
	if err := e.push(context.Background(), pushGame(), target{Create: true}, l, false, &Line{}); err != nil {
		t.Fatal(err)
	}
	if srv.PushCalls[1].FileName != "Game.zip" {
		t.Fatalf("name %q", srv.PushCalls[1].FileName)
	}
}
