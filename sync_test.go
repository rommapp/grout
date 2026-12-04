package grout

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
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
	_, err = e.g.ResolveConflict(context.Background(), GameRef{ID: 2}, engine.ChoiceKeepServer, false)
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
	_, err := e.g.ResolveConflict(ctx, GameRef{ID: 1}, engine.ChoiceKeepServer, false)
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
	r, err = e.g.ResolveConflict(ctx, GameRef{ID: 1}, engine.ChoiceKeepServer, false)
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
	_, err := e.g.ChooseChannel(context.Background(), GameRef{ID: 1}, "nope")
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
		_, err := e.g.ResolveConflict(ctx, GameRef{ID: 1}, engine.ChoiceKeepServer, false)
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
	r, err := e.g.ChooseChannel(ctx, GameRef{ID: 1}, "c2")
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

func TestSyncPushesMultiMemberSave(t *testing.T) {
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
	if l.Outcome != engine.OutcomeDone || l.Action != savesync.ActionPush || l.Shape != romm.ShapeMulti {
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
	r, err := e.g.ResolveConflict(ctx, ref, engine.ChoiceKeepServer, false)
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
	_, err := e.g.ResolveConflict(context.Background(), GameRef{Path: missing}, engine.ChoiceKeepServer, false)
	wantCode(t, err, CodeBadRequest)
	wantMessage(t, err, "no game at "+missing)
	_, err = e.g.ChooseChannel(context.Background(), GameRef{Path: missing}, "c1")
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.SyncChannels(context.Background(), GameRef{Path: missing})
	wantCode(t, err, CodeBadRequest)
}

func TestGameRefBothOrNeither(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	for _, ref := range []GameRef{{}, {ID: 1, Path: "/x/game1.gba"}} {
		_, err := e.g.ResolveConflict(ctx, ref, engine.ChoiceKeepServer, false)
		wantCode(t, err, CodeBadRequest)
		_, err = e.g.ChooseChannel(ctx, ref, "c1")
		wantCode(t, err, CodeBadRequest)
		_, err = e.g.SyncChannels(ctx, ref)
		wantCode(t, err, CodeBadRequest)
	}
}
