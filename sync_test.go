package grout

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
	"github.com/rommapp/grout/test/fakeromm"
)

func newSyncEnv(t *testing.T) *fetchEnv {
	t.Helper()
	e := newFetchEnv(t, "testfw")
	setDevice(t, e.g, "dev-1")
	for _, id := range []int{1, 2} {
		if _, err := e.g.FetchGame(context.Background(), id, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func historyRuns(g *Grout) ([]history.Run, error) {
	var runs []history.Run
	err := g.history.Each(func(r history.Run) bool {
		runs = append(runs, r)
		return true
	})
	return runs, err
}

func setDevice(t *testing.T, g *Grout, id string) {
	t.Helper()
	err := g.update(func(c *config.Config) error {
		c.Hosts[0].DeviceID = id
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (e *fetchEnv) savePath(t *testing.T, game int) string {
	t.Helper()
	real, err := e.w.Real(path.Join(e.g.Firmware().Saves, "GBA", fmt.Sprintf("game%d.srm", game)))
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func (e *fetchEnv) writeSave(t *testing.T, game int, body string) {
	t.Helper()
	real := e.savePath(t, game)
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func lineFor(t *testing.T, r engine.Report, gameID int) engine.Line {
	t.Helper()
	for _, l := range r.Lines {
		if l.GameID == gameID {
			return l
		}
	}
	t.Fatalf("no line for game %d in %+v", gameID, r.Lines)
	return engine.Line{}
}

func seedChannel(srv *fakeromm.Server, id string, romFileID int, save []byte) {
	seedChannelAt(srv, id, romFileID, save, 7, 3)
}

func seedChannelAt(srv *fakeromm.Server, id string, romFileID int, save []byte, sid, saveID int) {
	srv.Mutate(func() {
		srv.Saves[saveID] = save
		hashes, _ := savesync.HashBlob(bytes.NewReader(save), int64(len(save)))
		snap := romm.Snapshot{
			ID:        sid,
			ChannelID: &id,
			Save: &romm.SnapshotSave{
				ID:            saveID,
				FileName:      "game1.srm",
				FileSizeBytes: int64(len(save)),
				ContentHash:   hashes.Content,
				IdentityHash:  hashes.Identity,
				Shape:         romm.ShapeSingle,
				Format:        romm.FormatNative,
				DownloadPath:  fmt.Sprintf("/api/saves/%d/content?name=game1.srm", saveID),
			},
		}
		srv.Channels = append(srv.Channels, romm.Channel{
			ID:                id,
			Label:             "default",
			IsOwn:             true,
			RomFileID:         &romFileID,
			CurrentSnapshotID: &sid,
			Current:           &snap,
		})
	})
}

func TestSyncPushesThenUpToDate(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	ctx := context.Background()
	var dones []int
	r, err := e.g.Sync(ctx, SyncOptions{}, func(p library.Progress) {
		if p.Stage != library.StageSync {
			t.Errorf("stage = %q", p.Stage)
		}
		dones = append(dones, p.Done)
	})
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 1)
	if l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionPush {
		t.Fatalf("line = %+v", l)
	}
	if len(dones) != 2 {
		t.Fatalf("progress = %v", dones)
	}
	if len(e.srv.CallsTo("/api/snapshots")) == 0 {
		t.Fatal("nothing pushed")
	}
	r, err = e.g.Sync(ctx, SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l = lineFor(t, r, 1)
	if l.Reason != savesync.ReasonNothingUpToDate || l.Outcome != engine.OutcomeSkipped {
		t.Fatalf("line = %+v", l)
	}
}

func TestSyncDryRunLeavesNoRecord(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	r, err := e.g.Sync(context.Background(), SyncOptions{GameID: 1, DryRun: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomePlanned || l.Action != savesync.ActionPush {
		t.Fatalf("line = %+v", l)
	}
	if n := len(e.srv.CallsTo("/api/snapshots")); n != 0 {
		t.Fatalf("pushes = %d", n)
	}
	var n int
	if err := e.g.saves.DB.QueryRow(`SELECT COUNT(*) FROM sync_records`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("records = %d err = %v", n, err)
	}
}

func TestSyncRequiresDevice(t *testing.T) {
	e := newSyncEnv(t)
	setDevice(t, e.g, "")
	_, err := e.g.Sync(context.Background(), SyncOptions{}, nil)
	wantCode(t, err, CodeNotConfigured)
	wantMessage(t, err, "this device is not registered; call device.register")
}

func TestSyncRequiresToken(t *testing.T) {
	g := openTest(t)
	_, err := g.Sync(context.Background(), SyncOptions{}, nil)
	wantCode(t, err, CodeNotConfigured)
}

func TestSyncPhaseNeedsGame(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	_, err := e.g.Sync(ctx, SyncOptions{Phase: engine.PhasePre}, nil)
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.Sync(ctx, SyncOptions{GameID: 1, RomPath: "/x"}, nil)
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.Sync(ctx, SyncOptions{GameID: 1, Phase: "later"}, nil)
	wantCode(t, err, CodeBadRequest)
	if _, err := e.g.Sync(ctx, SyncOptions{GameID: 1, Phase: engine.PhasePre}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRomPathUntracked(t *testing.T) {
	e := newSyncEnv(t)
	r, err := e.g.Sync(context.Background(), SyncOptions{RomPath: "/mnt/SDCARD/Roms/GBA/nothing.gba"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 1 || r.Lines[0].Reason != savesync.ReasonUntracked || r.Lines[0].RomPath != "/mnt/SDCARD/Roms/GBA/nothing.gba" {
		t.Fatalf("lines = %+v", r.Lines)
	}
}

func TestSyncRomPathResolvesGame(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	r, err := e.g.Sync(context.Background(), SyncOptions{RomPath: path.Join(e.romDir(t), "game1.gba")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 1 || r.Lines[0].GameID != 1 || r.Lines[0].Outcome != engine.OutcomeDone {
		t.Fatalf("lines = %+v", r.Lines)
	}
}

func TestSyncBusyWhileSyncing(t *testing.T) {
	e := newSyncEnv(t)
	gt := &gate{entered: make(chan struct{}), release: make(chan struct{})}
	e.srv.SetPathHook("/api/channels", func() {
		gt.enter.Do(func() { close(gt.entered) })
		<-gt.release
	})
	t.Cleanup(gt.unblock)
	done := make(chan error, 1)
	go func() {
		_, err := e.g.Sync(context.Background(), SyncOptions{}, nil)
		done <- err
	}()
	<-gt.entered
	_, err := e.g.Sync(context.Background(), SyncOptions{GameID: 2}, nil)
	wantCode(t, err, CodeBusy)
	wantMessage(t, err, "a sync is running")
	_, err = e.g.ResolveConflicts(context.Background(), ResolveOptions{Choices: []ConflictChoice{{Ref: GameRef{ID: 2}, Choice: engine.ChoiceKeepServer}}}, nil)
	wantCode(t, err, CodeBusy)
	gt.unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSyncSkipsGameBeingFetched(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	e.writeSave(t, 2, "save two")
	gt := e.hold(t, 1)
	out := fetchAsync(e.g, 1)
	<-gt.entered
	r, err := e.g.Sync(context.Background(), SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 2 {
		t.Fatalf("lines = %+v", r.Lines)
	}
	l := lineFor(t, r, 1)
	if l.Outcome != engine.OutcomeFailed || l.Error != "the game is downloading" || r.Lines[0].GameID != 1 {
		t.Fatalf("line = %+v lines = %+v", l, r.Lines)
	}
	if CodeOf(l.Err) != CodeBusy {
		t.Fatalf("code = %q", CodeOf(l.Err))
	}
	if l := lineFor(t, r, 2); l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
	gt.unblock()
	if o := <-out; o.err != nil {
		t.Fatal(o.err)
	}
}

func TestResolveConflictKeepServer(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	_, err := e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepServer}}}, nil)
	wantCode(t, err, CodeBadRequest)

	e.writeSave(t, 1, "local save")
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	r, err := e.g.Sync(ctx, SyncOptions{GameID: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeRecorded {
		t.Fatalf("line = %+v", l)
	}
	r, err = e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepServer}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionDownload {
		t.Fatalf("line = %+v", l)
	}
	got, err := os.ReadFile(e.savePath(t, 1))
	if err != nil || string(got) != "server save" {
		t.Fatalf("save = %q err = %v", got, err)
	}
}

func TestChooseChannelUnknown(t *testing.T) {
	e := newSyncEnv(t)
	_, err := e.g.ChooseChannel(context.Background(), ChooseOptions{Ref: GameRef{ID: 1}, ChannelID: "nope"})
	wantCode(t, err, CodeBadRequest)
}

func TestSyncChannels(t *testing.T) {
	e := newSyncEnv(t)
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	chs, err := e.g.SyncChannels(context.Background(), GameRef{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(chs) != 1 || chs[0].ID != "c1" || !chs[0].InUse {
		t.Fatalf("channels = %+v", chs)
	}
	_, err = e.g.SyncChannels(context.Background(), GameRef{ID: 99})
	wantCode(t, err, CodeBadRequest)
}

func TestSyncChannelsWhileWriteLockedIsBusy(t *testing.T) {
	e := newSyncEnv(t)
	e.g.writer.Lock()
	_, err := e.g.SyncChannels(context.Background(), GameRef{ID: 1})
	e.g.writer.Unlock()
	wantCode(t, err, CodeBusy)
}

func TestSyncRecordsSurviveCacheWipe(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	if _, err := e.g.Sync(context.Background(), SyncOptions{GameID: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.g.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(e.dataDir, ".cache", "library.db")); err != nil {
		t.Fatal(err)
	}
	g := open(t, Options{DataDir: e.dataDir, FirmwareID: "testfw", Host: e.w})
	var n int
	if err := g.saves.DB.QueryRow(`SELECT COUNT(*) FROM sync_records`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("records = %d err = %v", n, err)
	}
}

func TestResolveConflictCancelledByClose(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.writeSave(t, 1, "local save")
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	if _, err := e.g.Sync(ctx, SyncOptions{GameID: 1}, nil); err != nil {
		t.Fatal(err)
	}
	gt := &gate{entered: make(chan struct{}), release: make(chan struct{})}
	e.srv.SetPathHook("/api/saves/3/content", func() {
		gt.enter.Do(func() { close(gt.entered) })
		<-gt.release
	})
	t.Cleanup(gt.unblock)
	done := make(chan error, 1)
	go func() {
		_, err := e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepServer}}}, nil)
		done <- err
	}()
	<-gt.entered
	go e.g.Close()
	select {
	case err := <-done:
		wantCode(t, err, CodeCancelled)
	case <-time.After(3 * time.Second):
		t.Fatal("resolve was not cancelled by close")
	}
}

func TestSyncNoChannelFileIsFailedLine(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	e.srv.Mutate(func() {
		rom := e.srv.Roms[1]
		rom.Files = nil
		e.srv.Details = map[int]romm.RomDetail{2: {Rom: rom}}
	})
	r, err := e.g.Sync(context.Background(), SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 2)
	if l.Outcome != engine.OutcomeFailed || l.Reason != savesync.ReasonFailed {
		t.Fatalf("line = %+v", l)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
}

func TestChooseChannelSwitches(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	seedChannelAt(e.srv, "c1", 101, []byte("first"), 7, 3)
	seedChannelAt(e.srv, "c2", 101, []byte("second"), 8, 4)
	r, err := e.g.ChooseChannel(ctx, ChooseOptions{Ref: GameRef{ID: 1}, ChannelID: "c2"})
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.ChannelID != "c2" || l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
	got, err := os.ReadFile(e.savePath(t, 1))
	if err != nil || string(got) != "second" {
		t.Fatalf("save = %q err = %v", got, err)
	}
	chs, err := e.g.SyncChannels(ctx, GameRef{ID: 1})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range chs {
		if c.InUse != (c.ID == "c2") {
			t.Fatalf("channels = %+v", chs)
		}
	}
}

func TestSyncPushesGpspSaveWithoutItsClockFile(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	rtc := filepath.Join(filepath.Dir(e.savePath(t, 1)), "game1.rtc")
	if err := os.WriteFile(rtc, []byte("clock"), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := e.g.Sync(context.Background(), SyncOptions{GameID: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 1)
	if l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionPush || l.Format != romm.FormatNeutral || l.Shape != romm.ShapeSingle {
		t.Fatalf("line = %+v", l)
	}
}

func TestResolveConflictByPath(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.writeSave(t, 1, "local save")
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	if _, err := e.g.Sync(ctx, SyncOptions{GameID: 1}, nil); err != nil {
		t.Fatal(err)
	}
	ref := GameRef{Path: path.Join(e.romDir(t), "game1.gba")}
	r, err := e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{{Ref: ref, Choice: engine.ChoiceKeepServer}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionDownload {
		t.Fatalf("line = %+v", l)
	}
	got, err := os.ReadFile(e.savePath(t, 1))
	if err != nil || string(got) != "server save" {
		t.Fatalf("save = %q err = %v", got, err)
	}
}

func TestSyncChannelsByPath(t *testing.T) {
	e := newSyncEnv(t)
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	chs, err := e.g.SyncChannels(context.Background(), GameRef{Path: path.Join(e.romDir(t), "game1.gba")})
	if err != nil {
		t.Fatal(err)
	}
	if len(chs) != 1 || chs[0].ID != "c1" {
		t.Fatalf("channels = %+v", chs)
	}
}

func TestSyncResolveUnknownPath(t *testing.T) {
	e := newSyncEnv(t)
	missing := path.Join(e.romDir(t), "nothing.gba")
	_, err := e.g.ResolveConflicts(context.Background(), ResolveOptions{Choices: []ConflictChoice{{Ref: GameRef{Path: missing}, Choice: engine.ChoiceKeepServer}}}, nil)
	wantCode(t, err, CodeBadRequest)
	wantMessage(t, err, "no game at "+missing)
	_, err = e.g.ChooseChannel(context.Background(), ChooseOptions{Ref: GameRef{Path: missing}, ChannelID: "c1"})
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.SyncChannels(context.Background(), GameRef{Path: missing})
	wantCode(t, err, CodeBadRequest)
}

func TestGameRefBothOrNeither(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	for _, ref := range []GameRef{{}, {ID: 1, Path: "/x/game1.gba"}} {
		_, err := e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{{Ref: ref, Choice: engine.ChoiceKeepServer}}}, nil)
		wantCode(t, err, CodeBadRequest)
		_, err = e.g.ChooseChannel(ctx, ChooseOptions{Ref: ref, ChannelID: "c1"})
		wantCode(t, err, CodeBadRequest)
		_, err = e.g.SyncChannels(ctx, ref)
		wantCode(t, err, CodeBadRequest)
	}
}

func runFiles(t *testing.T, e *fetchEnv) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.dataDir, "logs", "sync-runs"))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var names []string
	for _, en := range entries {
		names = append(names, en.Name())
	}
	return names
}

func onlyRun(t *testing.T, e *fetchEnv) history.Run {
	t.Helper()
	runs, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 {
		t.Fatalf("runs = %+v", runs)
	}
	return runs[0]
}

func conflictBoth(t *testing.T, e *fetchEnv) {
	t.Helper()
	e.writeSave(t, 1, "local one")
	e.writeSave(t, 2, "local two")
	seedChannelAt(e.srv, "c1", 101, []byte("server one"), 7, 3)
	seedChannelAt(e.srv, "c2", 102, []byte("server two"), 8, 4)
	r, err := e.g.Sync(context.Background(), SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int{1, 2} {
		if l := lineFor(t, r, id); l.Outcome != engine.OutcomeRecorded {
			t.Fatalf("line = %+v", l)
		}
	}
}

func TestSyncSavesRun(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	r, err := e.g.Sync(context.Background(), SyncOptions{Source: history.SourceUI}, nil)
	if err != nil {
		t.Fatal(err)
	}
	run := onlyRun(t, e)
	if run.Source != history.SourceUI || run.Scope != history.ScopeAll || run.Phase != engine.PhaseAll {
		t.Fatalf("run = %+v", run)
	}
	if !reflect.DeepEqual(run.Lines, r.Lines) {
		t.Fatalf("lines = %+v want %+v", run.Lines, r.Lines)
	}
	if !run.Ended.After(run.Started) {
		t.Fatalf("started %v ended %v", run.Started, run.Ended)
	}
	if r.RunID == "" || r.RunID != run.ID {
		t.Fatalf("run id %q want %q", r.RunID, run.ID)
	}
}

func TestSyncScopeGame(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	if _, err := e.g.Sync(context.Background(), SyncOptions{GameID: 1}, nil); err != nil {
		t.Fatal(err)
	}
	if run := onlyRun(t, e); run.Scope != history.ScopeGame || run.Source != history.SourceCLI {
		t.Fatalf("run = %+v", run)
	}
}

func TestSyncDryRunNotSaved(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	r, err := e.g.Sync(context.Background(), SyncOptions{DryRun: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.RunID != "" || len(runFiles(t, e)) != 0 {
		t.Fatalf("run id %q files %v", r.RunID, runFiles(t, e))
	}
}

func TestSyncFailedBeforeLinesNotSaved(t *testing.T) {
	e := newSyncEnv(t)
	setDevice(t, e.g, "")
	if _, err := e.g.Sync(context.Background(), SyncOptions{}, nil); err == nil {
		t.Fatal("no error")
	}
	if files := runFiles(t, e); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
}

func TestSyncStopSavesPartialRun(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "save one")
	e.writeSave(t, 2, "save two")
	var stop atomic.Bool
	r, err := e.g.Sync(context.Background(), SyncOptions{Stop: stop.Load}, func(p library.Progress) {
		if p.Done >= 1 {
			stop.Store(true)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	run := onlyRun(t, e)
	if len(run.Lines) != 1 || !run.Stopped || !r.Stopped || r.RunID != run.ID {
		t.Fatalf("run = %+v report = %+v", run, r)
	}
}

func TestResolveConflictsOneRun(t *testing.T) {
	e := newSyncEnv(t)
	conflictBoth(t, e)
	before, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	var dones []int
	r, err := e.g.ResolveConflicts(context.Background(), ResolveOptions{Source: history.SourceUI, Choices: []ConflictChoice{
		{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal},
		{Ref: GameRef{ID: 2}, Choice: engine.ChoiceKeepLocal},
	}}, func(p library.Progress) {
		if p.Stage != library.StageSync || p.Total != 2 {
			t.Errorf("progress = %+v", p)
		}
		dones = append(dones, p.Done)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(dones, []int{1, 2}) {
		t.Fatalf("dones = %v", dones)
	}
	runs, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != len(before)+1 {
		t.Fatalf("runs = %d before = %d", len(runs), len(before))
	}
	var run history.Run
	for _, x := range runs {
		if x.ID == r.RunID {
			run = x
		}
	}
	if run.ID == "" || len(run.Lines) != 2 || run.Source != history.SourceUI {
		t.Fatalf("run = %+v report = %+v", run, r)
	}
	for i, id := range []int{1, 2} {
		l := run.Lines[i]
		if l.GameID != id || l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionPush {
			t.Fatalf("line = %+v", l)
		}
	}
}

func TestResolveConflictsSkipsNothingSaved(t *testing.T) {
	e := newSyncEnv(t)
	r, err := e.g.ResolveConflicts(context.Background(), ResolveOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 0 || r.RunID != "" || len(runFiles(t, e)) != 0 {
		t.Fatalf("report = %+v files = %v", r, runFiles(t, e))
	}
}

func TestChooseChannelSavesRun(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("first"), 7, 3)
	seedChannelAt(e.srv, "c2", 101, []byte("second"), 8, 4)
	r, err := e.g.ChooseChannel(context.Background(), ChooseOptions{Ref: GameRef{ID: 1}, ChannelID: "c2", Source: history.SourceUI})
	if err != nil {
		t.Fatal(err)
	}
	run := onlyRun(t, e)
	if run.ID != r.RunID || run.Source != history.SourceUI || run.Scope != history.ScopeGame || len(run.Lines) != 1 || run.Lines[0].ChannelID != "c2" {
		t.Fatalf("run = %+v report = %+v", run, r)
	}
}

func TestChooseChannelAutomatic(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	seedChannelAt(e.srv, "c1", 101, []byte("first"), 7, 3)
	seedChannelAt(e.srv, "c2", 101, []byte("second"), 8, 4)
	if _, err := e.g.ChooseChannel(ctx, ChooseOptions{Ref: GameRef{ID: 1}, ChannelID: "c2"}); err != nil {
		t.Fatal(err)
	}
	recs := engine.Records{DB: e.g.saves.DB}
	if _, ok, err := recs.Choice(ctx, "dev-1", 101); err != nil || !ok {
		t.Fatalf("choice ok = %v err = %v", ok, err)
	}
	r, err := e.g.ChooseChannel(ctx, ChooseOptions{Ref: GameRef{ID: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := recs.Choice(ctx, "dev-1", 101); err != nil || ok {
		t.Fatalf("choice ok = %v err = %v", ok, err)
	}
	if l := lineFor(t, r, 1); l.Outcome == engine.OutcomeFailed {
		t.Fatalf("line = %+v", l)
	}
	if r.RunID == "" {
		t.Fatal("run not saved")
	}
}

func TestResolveConflictsContinuesPastBadChoice(t *testing.T) {
	srv := fetchServer(t)
	third := srv.Roms[1]
	third.ID = 3
	third.Name = "Third"
	third.FSName = "game3.gba"
	third.FSNameNoExt = "game3"
	third.Files = []romm.RomFile{{ID: 103, FileName: "game3.gba", FileSizeBytes: int64(len("rom data 3"))}}
	srv.Roms = append(srv.Roms, third)
	srv.Content[3] = []byte("rom data 3")
	srv.Platforms[0].RomCount = 3
	e := newFetchEnvWith(t, "testfw", srv, rootedHost(t))
	setDevice(t, e.g, "dev-1")
	ctx := context.Background()
	for _, id := range []int{1, 2, 3} {
		if _, err := e.g.FetchGame(ctx, id, 0, nil); err != nil {
			t.Fatal(err)
		}
	}
	conflictBoth(t, e)
	before, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.g.ResolveConflicts(ctx, ResolveOptions{Choices: []ConflictChoice{
		{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal},
		{Ref: GameRef{ID: 3}, Choice: engine.ChoiceKeepLocal},
		{Ref: GameRef{ID: 2}, Choice: engine.ChoiceKeepLocal},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Lines) != 3 {
		t.Fatalf("lines = %+v", r.Lines)
	}
	for i, id := range []int{1, 3, 2} {
		l := r.Lines[i]
		want := engine.OutcomeDone
		if id == 3 {
			want = engine.OutcomeFailed
		}
		if l.GameID != id || l.Outcome != want {
			t.Fatalf("line %d = %+v", i, l)
		}
	}
	if r.Lines[1].Error == "" || r.Lines[1].Game == "" {
		t.Fatalf("failed line = %+v", r.Lines[1])
	}
	runs, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != len(before)+1 || runs[0].ID != r.RunID || len(runs[0].Lines) != 3 {
		t.Fatalf("runs = %+v report = %+v", runs, r)
	}
}

func TestResolveConflictsRejectsDuplicates(t *testing.T) {
	e := newSyncEnv(t)
	conflictBoth(t, e)
	_, err := e.g.ResolveConflicts(context.Background(), ResolveOptions{Choices: []ConflictChoice{
		{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal},
		{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepServer},
	}}, nil)
	wantCode(t, err, CodeBadRequest)
	if l, err := e.g.PendingConflicts(context.Background()); err != nil || len(l) != 2 {
		t.Fatalf("conflicts = %+v err = %v", l, err)
	}
}

func TestResolveConflictsDownloadingGame(t *testing.T) {
	e := newSyncEnv(t)
	conflictBoth(t, e)
	before, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	gt := e.hold(t, 2)
	out := fetchAsync(e.g, 2)
	<-gt.entered
	r, err := e.g.ResolveConflicts(context.Background(), ResolveOptions{Choices: []ConflictChoice{
		{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal},
		{Ref: GameRef{ID: 2}, Choice: engine.ChoiceKeepLocal},
	}}, nil)
	gt.unblock()
	if o := <-out; o.err != nil {
		t.Fatal(o.err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
	if l := lineFor(t, r, 2); l.Outcome != engine.OutcomeFailed || l.Error != "the game is downloading" || CodeOf(l.Err) != CodeBusy {
		t.Fatalf("line = %+v", l)
	}
	runs, err := historyRuns(e.g)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != len(before)+1 || runs[0].ID != r.RunID || len(runs[0].Lines) != 2 {
		t.Fatalf("runs = %+v report = %+v", runs, r)
	}
}

func TestSyncUsesUnlimitedBackups(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	if _, err := e.g.UpdateSettings(SettingsPatch{SaveBackupLimit: ptr(config.SaveBackupsUnlimited)}); err != nil {
		t.Fatal(err)
	}
	const pulls = 7
	for i := 0; i <= pulls; i++ {
		e.srv.Mutate(func() { e.srv.Channels = nil })
		seedChannelAt(e.srv, "c1", 101, []byte(fmt.Sprintf("save %d", i)), 7+i, 3+i)
		r, err := e.g.Sync(ctx, SyncOptions{GameID: 1}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionDownload {
			t.Fatalf("sync %d line = %+v", i, l)
		}
	}
	entries, err := os.ReadDir(filepath.Join(e.g.dataDir, "backups", "1"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != pulls {
		t.Fatalf("kept %d backups, want %d", len(entries), pulls)
	}
}

func TestSyncMigrateScope(t *testing.T) {
	for _, o := range []SyncOptions{{Migrate: true, GameID: 1}, {Migrate: true, RomPath: "/x"}} {
		if _, err := checkSyncScope(o); err != nil {
			t.Fatalf("scope %+v: %v", o, err)
		}
	}
	for _, o := range []SyncOptions{{Migrate: true, Phase: engine.PhasePre}, {Migrate: true, GameID: 1, Phase: engine.PhasePre}} {
		_, err := checkSyncScope(o)
		wantCode(t, err, CodeBadRequest)
	}
}

func TestSyncMigrateOneGame(t *testing.T) {
	e := newSyncEnv(t)
	at := time.Now().UTC()
	e.srv.AddSave(1, romm.Save{ID: 414, FileName: "game1.srm", UpdatedAt: at}, []byte("legacy one"))
	e.srv.AddSave(2, romm.Save{ID: 415, FileName: "game2.srm", UpdatedAt: at}, []byte("legacy two"))
	ctx := context.Background()
	r, err := e.g.Sync(ctx, SyncOptions{GameID: 1, Migrate: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range r.Lines {
		if l.GameID != 1 {
			t.Fatalf("line for other game = %+v", l)
		}
	}
	l := lineFor(t, r, 1)
	if l.MigratedFrom == nil || *l.MigratedFrom != 414 || l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
	r, err = e.g.Sync(ctx, SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 2); l.Reason != savesync.ReasonSkipLegacySaves || l.MigratedFrom != nil {
		t.Fatalf("game 2 line = %+v", l)
	}
}

func TestPendingConflictsOnlyForSignedInDevice(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	recs := engine.Records{DB: e.g.saves.DB}
	c := engine.Conflict{RomFileID: 101, GameID: 1, ChannelID: "c1", Reason: savesync.Reasons()[0], LocalShape: romm.ShapeSingle, LocalFormat: romm.FormatNative, RecordedAt: time.Now()}
	if err := recs.PutConflict(ctx, "dev-other", c); err != nil {
		t.Fatal(err)
	}
	if got, err := e.g.PendingConflicts(ctx); err != nil || len(got) != 0 {
		t.Fatalf("conflicts = %+v err = %v", got, err)
	}
	if err := recs.PutConflict(ctx, "dev-1", c); err != nil {
		t.Fatal(err)
	}
	if got, err := e.g.PendingConflicts(ctx); err != nil || len(got) != 1 || got[0].GameID != 1 {
		t.Fatalf("conflicts = %+v err = %v", got, err)
	}
}

func TestClassifyLinesGivesEveryFailureACode(t *testing.T) {
	busy := newError(CodeBusy, errors.New("held"))
	lines := []engine.Line{
		{GameID: 1, Outcome: engine.OutcomeDone},
		{GameID: 2, Outcome: engine.OutcomeFailed, Err: &url.Error{Op: "Get", URL: "https://romm.test", Err: errors.New("refused")}},
		{GameID: 3, Outcome: engine.OutcomeFailed, Err: busy},
		{GameID: 4, Outcome: engine.OutcomeFailed, Err: errors.New("odd")},
	}
	classifyLines(lines)
	want := []Code{"", CodeServerUnreachable, CodeBusy, CodeInternal}
	for i, l := range lines {
		if got := CodeOf(l.Err); got != want[i] {
			t.Errorf("line %d code = %q want %q", l.GameID, got, want[i])
		}
	}
}

func (e *fetchEnv) statePath(t *testing.T, name string) string {
	t.Helper()
	real, err := e.w.Real(path.Join(e.g.Firmware().Card, "States", "GBA", "mgba", "game1", name))
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func (e *fetchEnv) writeState(t *testing.T, name, body string) {
	t.Helper()
	real := e.statePath(t, name)
	if err := os.MkdirAll(filepath.Dir(real), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(real, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (e *fetchEnv) mgba(t *testing.T) map[string]GameRuntime {
	t.Helper()
	return map[string]GameRuntime{path.Join(e.romDir(t), "game1.gba"): {Core: "mgba"}}
}

func TestSyncStatesEndToEnd(t *testing.T) {
	a := newSyncEnv(t)
	ctx := context.Background()
	a.writeSave(t, 1, "save one")
	files := map[string]string{
		"resume.state":                "auto state",
		"3_2026-12-01_10-00-00.state": "slot three",
	}
	for name, body := range files {
		a.writeState(t, name, body)
	}
	r, err := a.g.Sync(ctx, SyncOptions{GameID: 1, Games: a.mgba(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionPush || len(l.States) != 2 {
		t.Fatalf("line = %+v", l)
	}

	b := newFetchEnvWith(t, "testfw", a.srv, rootedHost(t))
	setDevice(t, b.g, "dev-2")
	if _, err := b.g.FetchGame(ctx, 1, 0, nil); err != nil {
		t.Fatal(err)
	}
	r, err = b.g.Sync(ctx, SyncOptions{GameID: 1, Games: b.mgba(t)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionDownload || len(l.States) != 2 {
		t.Fatalf("line = %+v", l)
	}
	if got, err := os.ReadFile(b.savePath(t, 1)); err != nil || string(got) != "save one" {
		t.Fatalf("save = %q err = %v", got, err)
	}
	dir := filepath.Dir(b.statePath(t, "resume.state"))
	for pattern, body := range map[string]string{"resume.state": "auto state", "3_*.state": "slot three"} {
		found, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil || len(found) != 1 {
			t.Fatalf("%s: found %v err %v", pattern, found, err)
		}
		if got, err := os.ReadFile(found[0]); err != nil || string(got) != body {
			t.Fatalf("%s = %q err = %v", pattern, got, err)
		}
	}
}

func TestSyncWithoutGamesUsesRecordedCore(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.writeSave(t, 1, "save one")
	e.writeState(t, "3_2026-12-01_10-00-00.state", "first")
	r, err := e.g.Sync(ctx, SyncOptions{GameID: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Core != "" || l.States != nil {
		t.Fatalf("before naming a core: %+v", l)
	}
	if _, err := e.g.Sync(ctx, SyncOptions{GameID: 1, Games: e.mgba(t)}, nil); err != nil {
		t.Fatal(err)
	}
	e.writeState(t, "3_2026-12-01_10-00-00.state", "second")
	r, err = e.g.Sync(ctx, SyncOptions{GameID: 1}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Core != "mgba" || l.Reason != savesync.ReasonPushStatesChanged || l.Outcome != engine.OutcomeDone || len(l.States) != 1 {
		t.Fatalf("line = %+v", l)
	}
}

func TestSyncEngineLogsToTheFacadeLogger(t *testing.T) {
	e := newSyncEnv(t)
	cfg, src, w, err := e.g.checkSync()
	if err != nil {
		t.Fatal(err)
	}
	s, err := e.g.prepareSync(context.Background(), cfg, src, w)
	if err != nil {
		t.Fatal(err)
	}
	if s.eng.Log == nil || s.eng.Log != e.g.log {
		t.Fatalf("engine log %v facade log %v", s.eng.Log, e.g.log)
	}
}
