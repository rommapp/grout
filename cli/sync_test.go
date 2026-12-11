package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rommapp/grout/api"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/test/fakeromm"
)

func line(action api.SyncAction, reason api.SyncReason, outcome api.SyncOutcome) api.SyncLine {
	return api.SyncLine{Action: action, Reason: reason, Outcome: outcome}
}

func TestReportExit(t *testing.T) {
	cases := []struct {
		name  string
		lines []api.SyncLine
		count bool
		want  ExitCode
	}{
		{"empty", nil, true, ExitOK},
		{"recorded", []api.SyncLine{line(api.SyncActionConflict, api.SyncReasonConflictBothChanged, api.SyncOutcomeRecorded)}, true, ExitPending},
		{"planned conflict", []api.SyncLine{line(api.SyncActionConflict, api.SyncReasonConflictBothChanged, api.SyncOutcomePlanned)}, true, ExitPending},
		{"channel choice", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonNeedsChannelChoice, api.SyncOutcomeSkipped)}, true, ExitChannelChoice},
		{"sigil choice", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonNeedsSigilChoice, api.SyncOutcomeSkipped)}, true, ExitSigilChoice},
		{"unsupported", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonUnsupported, api.SyncOutcomeSkipped)}, true, ExitUnsupported},
		{"failed", []api.SyncLine{line(api.SyncActionPush, api.SyncReasonFailed, api.SyncOutcomeFailed)}, true, ExitFailedLines},
		{"untracked counted", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonUntracked, api.SyncOutcomeSkipped)}, true, ExitUntracked},
		{"untracked ignored", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonUntracked, api.SyncOutcomeSkipped)}, false, ExitOK},
		{"conflict and failed", []api.SyncLine{line(api.SyncActionConflict, api.SyncReasonConflictBothChanged, api.SyncOutcomeRecorded), line(api.SyncActionPush, api.SyncReasonFailed, api.SyncOutcomeFailed)}, true, ExitMixed},
		{"untracked ignored with conflict", []api.SyncLine{line(api.SyncActionSkip, api.SyncReasonUntracked, api.SyncOutcomeSkipped), line(api.SyncActionConflict, api.SyncReasonConflictBothChanged, api.SyncOutcomeRecorded)}, false, ExitPending},
		{"done", []api.SyncLine{line(api.SyncActionPush, api.SyncReasonPushLocalChanged, api.SyncOutcomeDone)}, true, ExitOK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := reportExit(api.SyncReport{Lines: c.lines}, c.count); got != c.want {
				t.Fatalf("got %d, want %d", got, c.want)
			}
		})
	}
}

type syncFixture struct {
	dir  string
	root string
	srv  *fakeromm.Server
}

func newSyncFixture(t *testing.T) *syncFixture {
	t.Helper()
	srv := fetchServer(t)
	dir := fetchDir(t, srv)
	cfg, _, err := config.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Hosts[0].DeviceID = "dev-1"
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	return &syncFixture{dir: dir, root: t.TempDir(), srv: srv}
}

func (f *syncFixture) run(t *testing.T, args ...string) (ExitCode, envelope, string) {
	t.Helper()
	return runFWAt(t, f.dir, "testfw", f.root, args...)
}

func (f *syncFixture) card(t *testing.T, rel, body string) {
	t.Helper()
	p := filepath.Join(f.root, "mnt", "SDCARD", rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSyncRomPushes(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.card(t, "Saves/GBA/game1.srm", "save one")
	code, e, raw := f.run(t, "sync", "rom", "--game", "1")
	if code != ExitOK || !e.OK {
		t.Fatalf("code=%d env=%s", code, raw)
	}
	if !strings.Contains(raw, `"outcome": "done"`) {
		t.Fatalf("env=%s", raw)
	}
}

func TestSyncAllIgnoresUntracked(t *testing.T) {
	f := newSyncFixture(t)
	f.card(t, "Roms/GBA/stray.gba", "not on the server")
	if code, _, raw := f.run(t, "library", "refresh"); code != ExitOK {
		t.Fatalf("refresh code=%d env=%s", code, raw)
	}
	code, e, raw := f.run(t, "sync", "all")
	if code != ExitOK || !e.OK {
		t.Fatalf("code=%d env=%s", code, raw)
	}
	if !strings.Contains(raw, `"reason": "untracked"`) {
		t.Fatalf("env=%s", raw)
	}
}

func runSyncRaw(t *testing.T, dir string, args ...string) (ExitCode, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(context.Background(), Env{
		Dir:      dir,
		Stdout:   &out,
		Stderr:   &errb,
		Firmware: "testfw",
		Environ:  map[string]string{"GROUT_ROOT": t.TempDir()},
	}, args)
	return code, out.String()
}

func TestSyncRomNeedsPathOrGame(t *testing.T) {
	code, out := runSyncRaw(t, t.TempDir(), "sync", "rom")
	if code != ExitUsage || out != "" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestSyncRomBothPathAndGame(t *testing.T) {
	code, out := runSyncRaw(t, t.TempDir(), "sync", "rom", "--game", "1", "--path", "/x.gba")
	if code != ExitUsage || out != "" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func (f *syncFixture) seedChannel(t *testing.T, save []byte) {
	t.Helper()
	hashes, err := savesync.HashBlob(bytes.NewReader(save), int64(len(save)))
	if err != nil {
		t.Fatal(err)
	}
	id, sid, saveID, romFileID := "chan-1", 7, 3, 101
	f.srv.Mutate(func() {
		f.srv.Saves[saveID] = save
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
		f.srv.Channels = append(f.srv.Channels, romm.Channel{
			ID:                id,
			Label:             "default",
			IsOwn:             true,
			RomFileID:         &romFileID,
			CurrentSnapshotID: &sid,
			Current:           &snap,
		})
	})
}

func TestSyncResolveKeepRemote(t *testing.T) {
	if got := syncChoiceKeepRemote.wire(); got != "keep_server" {
		t.Fatalf("wire = %q", got)
	}
	if got := syncChoiceKeepLocal.wire(); got != "keep_local" {
		t.Fatalf("wire = %q", got)
	}
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.seedChannel(t, []byte("server save"))
	f.card(t, "Saves/GBA/game1.srm", "local save")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1"); code != ExitPending {
		t.Fatalf("sync code=%d env=%s", code, raw)
	}
	code, _, raw := f.run(t, "sync", "resolve", "--game", "1", "--choice", "keep-remote")
	if code != ExitOK {
		t.Fatalf("resolve code=%d env=%s", code, raw)
	}
	got, err := os.ReadFile(filepath.Join(f.root, "mnt", "SDCARD", "Saves", "GBA", "game1.srm"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "server save" {
		t.Fatalf("card save = %q", got)
	}
}

func TestSyncResolveBadChoice(t *testing.T) {
	code, out := runSyncRaw(t, t.TempDir(), "sync", "resolve", "--game", "1", "--choice", "keep-server")
	if code != ExitUsage || out != "" {
		t.Fatalf("code=%d out=%q", code, out)
	}
}

func TestSyncCommandUnknownPath(t *testing.T) {
	f := newSyncFixture(t)
	code, e, raw := f.run(t, "sync", "channels", "--path", "/nope.gba")
	if code != ExitUsage || e.Error == nil || e.Error.Code != api.CodeBadRequest {
		t.Fatalf("code=%d env=%s", code, raw)
	}
}

func TestSyncNotConfigured(t *testing.T) {
	code, e, raw := runCLI(t, t.TempDir(), "sync", "all")
	if code != ExitNotConfigured || e.OK {
		t.Fatalf("code=%d env=%s", code, raw)
	}
}

func TestSyncHistoryCommand(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.card(t, "Saves/GBA/game1.srm", "save one")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1"); code != ExitOK {
		t.Fatalf("sync code=%d env=%s", code, raw)
	}
	code, e, raw := f.run(t, "sync", "history")
	if code != ExitOK || !e.OK {
		t.Fatalf("history code=%d env=%s", code, raw)
	}
	var runs []struct {
		ID     string `json:"id"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal(e.Result, &runs); err != nil || len(runs) != 1 || runs[0].Source != "cli" {
		t.Fatalf("runs = %s", e.Result)
	}
	code, e, raw = f.run(t, "sync", "history", runs[0].ID)
	if code != ExitOK || !e.OK || !strings.Contains(raw, `"lines"`) || !strings.Contains(raw, `"outcome": "done"`) {
		t.Fatalf("run code=%d env=%s", code, raw)
	}
	code, e, raw = f.run(t, "sync", "history", "nope")
	if code != ExitUsage || e.Error == nil || e.Error.Code != api.CodeBadRequest {
		t.Fatalf("unknown code=%d env=%s", code, raw)
	}
	if code, out := runSyncRaw(t, t.TempDir(), "sync", "history", "a", "b"); code != ExitUsage || out != "" {
		t.Fatalf("two args code=%d out=%q", code, out)
	}
}

func TestSyncConflictsCommand(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.seedChannel(t, []byte("server save"))
	f.card(t, "Saves/GBA/game1.srm", "local save")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1"); code != ExitPending {
		t.Fatalf("sync code=%d env=%s", code, raw)
	}
	code, e, raw := f.run(t, "sync", "conflicts")
	if code != ExitOK || !e.OK || !strings.Contains(raw, `"game_id": 1`) {
		t.Fatalf("conflicts code=%d env=%s", code, raw)
	}
}

func TestSyncTimelineCommand(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.card(t, "Saves/GBA/game1.srm", "save one")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1"); code != ExitOK {
		t.Fatalf("sync code=%d env=%s", code, raw)
	}
	code, e, raw := f.run(t, "sync", "timeline", "--game", "1")
	if code != ExitOK || !e.OK {
		t.Fatalf("timeline code=%d env=%s", code, raw)
	}
	var tl struct {
		Channels  []json.RawMessage `json:"channels"`
		Snapshots []json.RawMessage `json:"snapshots"`
		Next      *string           `json:"next"`
	}
	if err := json.Unmarshal(e.Result, &tl); err != nil || len(tl.Channels) != 1 || len(tl.Snapshots) != 1 || tl.Next == nil || *tl.Next != "" {
		t.Fatalf("timeline = %s", e.Result)
	}
	code, e, raw = f.run(t, "sync", "timeline", "--game", "1", "--cursor", "!!")
	if code != ExitUsage || e.Error == nil || e.Error.Code != api.CodeBadRequest {
		t.Fatalf("bad cursor code=%d env=%s", code, raw)
	}
	if code, out := runSyncRaw(t, t.TempDir(), "sync", "timeline"); code != ExitUsage || out != "" {
		t.Fatalf("no ref code=%d out=%q", code, out)
	}
}

func TestSyncChooseAutomatic(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.card(t, "Saves/GBA/game1.srm", "save one")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1"); code != ExitOK {
		t.Fatalf("sync code=%d env=%s", code, raw)
	}
	code, e, raw := f.run(t, "sync", "choose", "--game", "1", "--automatic")
	if code != ExitOK || !e.OK || !strings.Contains(raw, `"lines"`) {
		t.Fatalf("choose code=%d env=%s", code, raw)
	}
}

func TestSyncChooseNeedsOne(t *testing.T) {
	if code, out := runSyncRaw(t, t.TempDir(), "sync", "choose", "--game", "1"); code != ExitUsage || out != "" {
		t.Fatalf("neither code=%d out=%q", code, out)
	}
	if code, out := runSyncRaw(t, t.TempDir(), "sync", "choose", "--game", "1", "--channel", "c", "--automatic"); code != ExitUsage || out != "" {
		t.Fatalf("both code=%d out=%q", code, out)
	}
}

func TestSyncLaunchSource(t *testing.T) {
	f := newSyncFixture(t)
	if code, _, raw := f.run(t, "fetch", "game", "1"); code != ExitOK {
		t.Fatalf("fetch code=%d env=%s", code, raw)
	}
	f.card(t, "Saves/GBA/game1.srm", "save one")
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1", "--phase", "pre"); code != ExitOK {
		t.Fatalf("pre code=%d env=%s", code, raw)
	}
	if code, _, raw := f.run(t, "sync", "rom", "--game", "1", "--phase", "post"); code != ExitOK {
		t.Fatalf("post code=%d env=%s", code, raw)
	}
	if code, _, raw := f.run(t, "sync", "all"); code != ExitOK {
		t.Fatalf("all code=%d env=%s", code, raw)
	}
	_, e, raw := f.run(t, "sync", "history")
	var runs []struct {
		Source string `json:"source"`
		Scope  string `json:"scope"`
	}
	if err := json.Unmarshal(e.Result, &runs); err != nil || len(runs) != 3 {
		t.Fatalf("history = %s", raw)
	}
	got := []string{runs[0].Source, runs[1].Source, runs[2].Source}
	if got[0] != "cli" || got[1] != "launch" || got[2] != "launch" {
		t.Fatalf("sources newest first = %v", got)
	}
}
