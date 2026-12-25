package engine

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type runEnv struct {
	*measureEnv
	srv *fakeServer
}

func newRunEnv(t *testing.T) *runEnv {
	t.Helper()
	m := newMeasureEnv(t)
	srv := newFakeServer()
	m.e.Server = srv
	m.e.Records = testRecords(t)
	m.e.TempDir = t.TempDir()
	m.e.BackupDir = t.TempDir()
	m.e.BackupLimit = 5
	m.e.Clock = func() time.Time { return pushNow }
	m.units.script(m.real(gbaDir), collectResult{Err: ErrNoLayout})
	return &runEnv{measureEnv: m, srv: srv}
}

func (r *runEnv) snapshot(t *testing.T, id int, body string) *romm.Snapshot {
	t.Helper()
	h := hashOf(t, []byte(body))
	r.srv.Bodies[id] = []byte(body)
	snap := romm.Snapshot{ID: id, Save: &romm.SnapshotSave{
		ID:           id,
		ContentHash:  h.Content,
		IdentityHash: h.Identity,
		Shape:        romm.ShapeSingle,
		Format:       romm.FormatNative,
		DownloadPath: "/dl",
	}}
	r.srv.Snapshots[id] = snap
	return &snap
}

func channelFor(id, label string, romFileID int, current *romm.Snapshot) romm.Channel {
	c := romm.Channel{ID: id, Label: label, IsOwn: true, RomFileID: &romFileID, Current: current}
	if current != nil {
		c.CurrentSnapshotID = &current.ID
	}
	return c
}

func (r *runEnv) run(t *testing.T, games []Game, o RunOptions) Report {
	t.Helper()
	rep, err := r.e.Run(context.Background(), games, nil, o, nil)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func oneLine(t *testing.T, rep Report) Line {
	t.Helper()
	if len(rep.Lines) != 1 {
		t.Fatalf("lines = %+v", rep.Lines)
	}
	return rep.Lines[0]
}

func TestRunPushesNewSave(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	r.srv.Pushes = []pushResult{{R: written(11)}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Action != savesync.ActionPush || line.Reason != savesync.ReasonPushEmptyChannel || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if line.Snapshot == nil || *line.Snapshot != 11 || line.LocalHash != sum("data") || line.SavePath != gbaDir+"/Game.sav" {
		t.Fatalf("line %+v", line)
	}
	if line.Game != "Game" || line.RomFileID != 5 || line.GameID != 1 || line.ChannelLabel != "default" || line.Format != romm.FormatNative {
		t.Fatalf("line %+v", line)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if !ok || rec.Held != 11 {
		t.Fatalf("record %+v", rec)
	}
}

func TestRunUpToDate(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	r.srv.Pushes = []pushResult{{R: written(11)}}
	r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll})
	chID := r.srv.PushCalls[0].Manifest.ChannelID
	r.srv.Channel = []romm.Channel{channelFor(chID, "default", 5, r.snapshot(t, 11, "data"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Action != savesync.ActionNothing || line.Reason != savesync.ReasonNothingUpToDate || line.Outcome != OutcomeSkipped {
		t.Fatalf("line %+v", line)
	}
	if line.RecordedHash != sum("data") || line.ServerCurrent == nil || *line.ServerCurrent != 11 {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes = %d", len(r.srv.PushCalls))
	}
}

func TestRunDownloadsServerAhead(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "old")
	h := hashOf(t, []byte("old"))
	err := r.e.Records.PutRecord(context.Background(), Record{DeviceID: "dev-a", RomFileID: 5, ChannelID: "ch-1", Held: 3, Hashes: h, Shape: romm.ShapeSingle, Format: romm.FormatNative})
	if err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "new"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonDownloadServerAhead || line.Outcome != OutcomeDone || line.Backup == "" {
		t.Fatalf("line %+v", line)
	}
	if get(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav") != "new" {
		t.Fatal("not placed")
	}
	if len(r.srv.HoldCalls) != 1 || r.srv.HoldCalls[0] != 4 {
		t.Fatalf("holds %v", r.srv.HoldCalls)
	}
}

func TestRunAdoptsMatchingSave(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Action != savesync.ActionAdopt || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if !ok || rec.Held != 4 || rec.ChannelID != "ch-1" {
		t.Fatalf("record %+v", rec)
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.DownloadCalls) != 0 {
		t.Fatal("pushed or downloaded")
	}
}

func TestRunRecordsFirstSyncConflict(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "theirs"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonConflictFirstSync || line.Outcome != OutcomeRecorded {
		t.Fatalf("line %+v", line)
	}
	c, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if !ok || c.ChannelID != "ch-1" || c.CurrentID != 4 || c.HeldID != 0 || c.BranchID != 0 || c.Local.Content != sum("mine") {
		t.Fatalf("conflict %+v", c)
	}
	if c.Current.Content != hashOf(t, []byte("theirs")).Content || !c.RecordedAt.Equal(pushNow) || c.LocalFormat != romm.FormatNative {
		t.Fatalf("conflict %+v", c)
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.DownloadCalls) != 0 {
		t.Fatal("acted")
	}
}

func TestRunPreDefersPush(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePre}))
	if line.Action != savesync.ActionPush || line.Outcome != OutcomeDeferred {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatal("pushed")
	}
}

func TestRunPostDefersDownload(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "theirs"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePost}))
	if line.Action != savesync.ActionDownload || line.Outcome != OutcomeDeferred {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.DownloadCalls) != 0 || len(r.srv.HoldCalls) != 0 {
		t.Fatal("downloaded")
	}
}

func TestRunDryRunWritesNothing(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	second := Game{ID: 2, Name: "Game2", Platform: "gba", RomFileID: 6, Launch: "/mnt/SDCARD/Roms/GBA/Game2.gba", LegacyLabel: "Old"}
	r.srv.Channel = []romm.Channel{channelFor("ch-2", "Old", 6, r.snapshot(t, 4, "theirs"))}
	rep := r.run(t, []Game{gbaGame(), second}, RunOptions{Phase: PhaseAll, DryRun: true})
	if len(rep.Lines) != 2 || !rep.DryRun {
		t.Fatalf("report %+v", rep)
	}
	if rep.Lines[0].Action != savesync.ActionPush || rep.Lines[0].Outcome != OutcomePlanned {
		t.Fatalf("line %+v", rep.Lines[0])
	}
	if rep.Lines[1].Action != savesync.ActionDownload || rep.Lines[1].Outcome != OutcomePlanned {
		t.Fatalf("line %+v", rep.Lines[1])
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.HoldCalls) != 0 || len(r.srv.DownloadCalls) != 0 {
		t.Fatal("touched the server")
	}
	ctx := context.Background()
	for _, id := range []int{5, 6} {
		if _, ok, _ := r.e.Records.Record(ctx, "dev-a", id); ok {
			t.Fatalf("record %d written", id)
		}
		if _, ok, _ := r.e.Records.Choice(ctx, "dev-a", id); ok {
			t.Fatalf("choice %d written", id)
		}
	}
	if _, err := os.Stat(r.real("mnt/SDCARD/Saves/GBA/Game2.sav")); err == nil {
		t.Fatal("placed")
	}
	entries, _ := os.ReadDir(r.e.BackupDir)
	if len(entries) != 0 {
		t.Fatalf("backups = %d", len(entries))
	}
}

func TestRunUpToDateClearsStaleConflict(t *testing.T) {
	for _, c := range []struct {
		name string
		o    RunOptions
		kept bool
	}{
		{"all", RunOptions{Phase: PhaseAll}, false},
		{"pre", RunOptions{Phase: PhasePre}, false},
		{"post", RunOptions{Phase: PhasePost}, false},
		{"dry run", RunOptions{Phase: PhaseAll, DryRun: true}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRunEnv(t)
			put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
			r.srv.Pushes = []pushResult{{R: written(11)}}
			r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll})
			chID := r.srv.PushCalls[0].Manifest.ChannelID
			r.srv.Channel = []romm.Channel{channelFor(chID, "default", 5, r.snapshot(t, 11, "data"))}
			if err := r.e.Records.PutConflict(context.Background(), "dev-a", Conflict{RomFileID: 5, GameID: 1, ChannelID: chID, Reason: savesync.ReasonConflictBothChanged, LocalShape: romm.ShapeSingle, LocalFormat: romm.FormatNative}); err != nil {
				t.Fatal(err)
			}
			line := oneLine(t, r.run(t, []Game{gbaGame()}, c.o))
			if line.Action != savesync.ActionNothing {
				t.Fatalf("line %+v", line)
			}
			if _, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5); ok != c.kept {
				t.Fatalf("conflict kept = %v, want %v", ok, c.kept)
			}
		})
	}
}

func TestRunDryRunStoresNoConflict(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "theirs"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, DryRun: true}))
	if line.Action != savesync.ActionConflict || line.Outcome != OutcomePlanned {
		t.Fatalf("line %+v", line)
	}
	if _, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5); ok {
		t.Fatal("conflict stored")
	}
}

func TestRunBatchesChannelListing(t *testing.T) {
	r := newRunEnv(t)
	var games []Game
	for i := 1; i <= 120; i++ {
		g := gbaGame()
		g.ID, g.RomFileID = i, i
		games = append(games, g)
	}
	var seen []int
	rep, err := r.e.Run(context.Background(), games, nil, RunOptions{Phase: PhaseAll, DryRun: true}, func(done, total int) {
		seen = append(seen, done)
		if total != 120 {
			t.Fatalf("total %d", total)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.srv.ChannelCalls) != 3 || len(r.srv.ChannelCalls[0]) != 50 || len(r.srv.ChannelCalls[2]) != 20 {
		t.Fatalf("calls %v", r.srv.ChannelCalls)
	}
	if len(rep.Lines) != 120 || len(seen) != 120 || seen[119] != 120 {
		t.Fatalf("lines %d progress %d", len(rep.Lines), len(seen))
	}
}

func TestRunChannelAppearedDecidesAgain(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	appeared := channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))
	r.srv.ChannelsSeq = [][]romm.Channel{nil, {appeared}, {appeared}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonAdoptMatchesCurrent || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.ChannelCalls) != 3 || len(r.srv.PushCalls) != 0 {
		t.Fatalf("calls %v pushes %d", r.srv.ChannelCalls, len(r.srv.PushCalls))
	}
}

func TestRunChoiceWinsOverRecord(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	h := hashOf(t, []byte("same"))
	if err := r.e.Records.PutRecord(ctx, Record{DeviceID: "dev-a", RomFileID: 5, ChannelID: "ch-1", Held: 3, Hashes: h, Shape: romm.ShapeSingle, Format: romm.FormatNative}); err != nil {
		t.Fatal(err)
	}
	if err := r.e.Records.SetChoice(ctx, "dev-a", 5, "ch-2"); err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{
		channelFor("ch-1", "default", 5, r.snapshot(t, 3, "same")),
		channelFor("ch-2", "Other", 5, r.snapshot(t, 4, "same")),
	}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.ChannelID != "ch-2" || line.Action != savesync.ActionAdopt || line.RecordedHash != "" {
		t.Fatalf("line %+v", line)
	}
}

func TestRunNewDeviceIDIsFirstSync(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	h := hashOf(t, []byte("same"))
	if err := r.e.Records.PutRecord(ctx, Record{DeviceID: "dev-old", RomFileID: 5, ChannelID: "ch-1", Held: 4, Hashes: h, Shape: romm.ShapeSingle, Format: romm.FormatNative}); err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonAdoptMatchesCurrent {
		t.Fatalf("line %+v", line)
	}
}

func TestReasonUntracked(t *testing.T) {
	r := newRunEnv(t)
	rep, err := r.e.Run(context.Background(), nil, []string{"/saves/Mystery.sav"}, RunOptions{Phase: PhaseAll}, nil)
	if err != nil {
		t.Fatal(err)
	}
	line := oneLine(t, rep)
	if line.Reason != savesync.ReasonUntracked || line.Action != savesync.ActionSkip || line.Outcome != OutcomeSkipped || line.RomPath != "/saves/Mystery.sav" {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.ChannelCalls) != 0 {
		t.Fatal("listed channels")
	}
}

func TestReasonFailed(t *testing.T) {
	r := newRunEnv(t)
	g := gbaGame()
	g.Platform = "nowhere"
	line := oneLine(t, r.run(t, []Game{g}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonFailed || line.Outcome != OutcomeFailed || line.Error == "" || line.Action != savesync.ActionSkip {
		t.Fatalf("line %+v", line)
	}
}

func TestRunFailedListingGivesFailedLines(t *testing.T) {
	r := newRunEnv(t)
	r.srv.ChannelsErr = errors.New("boom")
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonFailed || line.Outcome != OutcomeFailed || line.Error == "" {
		t.Fatalf("line %+v", line)
	}
}

func TestRunUnauthorizedStops(t *testing.T) {
	r := newRunEnv(t)
	r.srv.ChannelsErr = &romm.StatusError{Code: 401}
	rep, err := r.e.Run(context.Background(), []Game{gbaGame()}, []string{"/x.sav"}, RunOptions{Phase: PhaseAll}, nil)
	if !romm.IsUnauthorized(err) {
		t.Fatalf("err = %v", err)
	}
	if len(rep.Lines) != 1 || rep.Lines[0].Reason != savesync.ReasonUntracked {
		t.Fatalf("lines %+v", rep.Lines)
	}
}

func TestRunLegacyLabelSeedsChoice(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	g := gbaGame()
	g.LegacyLabel = "Old"
	r.srv.Channel = []romm.Channel{channelFor("ch-9", "Old", 5, r.snapshot(t, 4, "same"))}
	line := oneLine(t, r.run(t, []Game{g}, RunOptions{Phase: PhaseAll}))
	if line.ChannelID != "ch-9" || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if id, ok, _ := r.e.Records.Choice(context.Background(), "dev-a", 5); !ok || id != "ch-9" {
		t.Fatalf("choice %q %v", id, ok)
	}
}

func TestRunUnauthorizedPushStops(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "one")
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game2.sav", "two")
	second := Game{ID: 2, Name: "Game2", Platform: "gba", RomFileID: 6, Launch: "/mnt/SDCARD/Roms/GBA/Game2.gba"}
	r.srv.Pushes = []pushResult{{Err: &romm.StatusError{Code: 401}}}
	rep, err := r.e.Run(context.Background(), []Game{gbaGame(), second}, nil, RunOptions{Phase: PhaseAll}, nil)
	if !romm.IsUnauthorized(err) {
		t.Fatalf("err = %v", err)
	}
	if len(rep.Lines) != 1 || rep.Lines[0].Outcome != OutcomeFailed || rep.Lines[0].Error == "" {
		t.Fatalf("lines %+v", rep.Lines)
	}
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes = %d", len(r.srv.PushCalls))
	}
}

func TestRunForbiddenPushContinues(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "one")
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game2.sav", "two")
	second := Game{ID: 2, Name: "Game2", Platform: "gba", RomFileID: 6, Launch: "/mnt/SDCARD/Roms/GBA/Game2.gba"}
	r.srv.Pushes = []pushResult{{Err: &romm.StatusError{Code: 403}}, {R: written(9)}}
	rep, err := r.e.Run(context.Background(), []Game{gbaGame(), second}, nil, RunOptions{Phase: PhaseAll}, nil)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(rep.Lines) != 2 || rep.Lines[0].Outcome != OutcomeFailed || rep.Lines[0].Error == "" {
		t.Fatalf("lines %+v", rep.Lines)
	}
	if rep.Lines[1].Outcome == OutcomeFailed {
		t.Fatalf("second %+v", rep.Lines[1])
	}
	if len(r.srv.PushCalls) != 2 {
		t.Fatalf("pushes = %d", len(r.srv.PushCalls))
	}
}

func neutralRunEnv(t *testing.T) *runEnv {
	t.Helper()
	r := newRunEnv(t)
	root := r.real(gbaDir)
	r.units.Collects[root] = nil
	r.units.script(root, collectResult{C: Collected{
		Data:     []byte("same"),
		Artifact: "game.sigil",
		Shape:    romm.ShapeSingle,
		Hashes:   hashOf(t, []byte("same")),
		State:    []byte{1},
		Unowned:  []string{"x"},
	}})
	return r
}

func TestRunPreFailedClaimKeepsNoPreState(t *testing.T) {
	r := neutralRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	r.srv.HoldErr = errors.New("hold failed")
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePre}))
	if line.Action != savesync.ActionAdopt || line.Outcome != OutcomeFailed {
		t.Fatalf("line %+v", line)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if ok && len(rec.PreState) != 0 {
		t.Fatalf("record %+v", rec)
	}
}

func TestRunPreStoresPreStateWhenDeferred(t *testing.T) {
	r := neutralRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, nil)}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePre}))
	if line.Outcome != OutcomeDeferred {
		t.Fatalf("line %+v", line)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if !ok || string(rec.PreState) != "\x01" {
		t.Fatalf("record %+v", rec)
	}
}

func TestRunPlaceholderRecordIsFirstSync(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	if err := r.e.Records.SetPreState(ctx, "dev-a", 5, []byte{9}); err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonAdoptMatchesCurrent || line.RecordedHash != "" {
		t.Fatalf("line %+v", line)
	}
}

func preStateOf(t *testing.T, r *runEnv) []byte {
	t.Helper()
	rec, _, err := r.e.Records.Record(context.Background(), "dev-a", 5)
	if err != nil {
		t.Fatal(err)
	}
	return rec.PreState
}

func TestRunPostClearsPreState(t *testing.T) {
	r := neutralRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	if err := r.e.Records.SetPreState(context.Background(), "dev-a", 5, []byte{9}); err != nil {
		t.Fatal(err)
	}
	r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePost})
	if got := preStateOf(t, r); len(got) != 0 {
		t.Fatalf("pre state %v", got)
	}
}

func TestRunPostDryRunKeepsPreState(t *testing.T) {
	r := neutralRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "same"))}
	if err := r.e.Records.SetPreState(context.Background(), "dev-a", 5, []byte{9}); err != nil {
		t.Fatal(err)
	}
	r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhasePost, DryRun: true})
	if got := preStateOf(t, r); string(got) != "\x09" {
		t.Fatalf("pre state %v", got)
	}
}

func TestRunStopsBetweenGames(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	second := Game{ID: 2, Name: "Game2", Platform: "gba", RomFileID: 6, Launch: "/mnt/SDCARD/Roms/GBA/Game2.gba", LegacyLabel: "Old"}
	third := Game{ID: 3, Name: "Game3", Platform: "gba", RomFileID: 7, Launch: "/mnt/SDCARD/Roms/GBA/Game3.gba", LegacyLabel: "Old"}
	r.srv.Channel = []romm.Channel{
		channelFor("ch-2", "Old", 6, r.snapshot(t, 4, "theirs")),
		channelFor("ch-3", "Old", 7, r.snapshot(t, 5, "theirs")),
	}
	done := 0
	o := RunOptions{Phase: PhaseAll, Stop: func() bool { return done >= 1 }}
	rep, err := r.e.Run(context.Background(), []Game{gbaGame(), second, third}, nil, o, func(d, total int) { done = d })
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Lines) != 1 || !rep.Stopped || rep.Lines[0].RomFileID != 5 {
		t.Fatalf("report %+v", rep)
	}
	for _, name := range []string{"Game2.sav", "Game3.sav"} {
		if _, err := os.Stat(r.real("mnt/SDCARD/Saves/GBA/" + name)); err == nil {
			t.Fatalf("%s placed", name)
		}
	}
}

func TestRunNilStopNeverStops(t *testing.T) {
	r := newRunEnv(t)
	rep := r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, DryRun: true})
	if rep.Stopped {
		t.Fatal("stopped")
	}
}
