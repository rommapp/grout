package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rommapp/grout/api"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/test/fakeromm"
)

func line(action, reason, outcome string) api.SyncLine {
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
		{"recorded", []api.SyncLine{line("conflict", "conflict-both-changed", "recorded")}, true, ExitPending},
		{"planned conflict", []api.SyncLine{line("conflict", "conflict-both-changed", "planned")}, true, ExitPending},
		{"channel choice", []api.SyncLine{line("skip", "needs-channel-choice", "skipped")}, true, ExitChannelChoice},
		{"sigil choice", []api.SyncLine{line("skip", "needs-sigil-choice", "skipped")}, true, ExitSigilChoice},
		{"unsupported", []api.SyncLine{line("skip", "unsupported", "skipped")}, true, ExitUnsupported},
		{"failed", []api.SyncLine{line("push", "failed", "failed")}, true, ExitFailedLines},
		{"untracked counted", []api.SyncLine{line("skip", "untracked", "skipped")}, true, ExitUntracked},
		{"untracked ignored", []api.SyncLine{line("skip", "untracked", "skipped")}, false, ExitOK},
		{"conflict and failed", []api.SyncLine{line("conflict", "conflict-both-changed", "recorded"), line("push", "failed", "failed")}, true, ExitMixed},
		{"done", []api.SyncLine{line("push", "push-local-changed", "done")}, true, ExitOK},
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
	_, e, raw := f.run(t, "sync", "resolve", "--game", "1", "--choice", "keep-remote", "--dry-run")
	if e.Error == nil || !strings.Contains(e.Error.Message, "no pending conflict") {
		t.Fatalf("env=%s", raw)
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
