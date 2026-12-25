package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/rommapp/grout/test/fakeromm"
)

func installsDir(t *testing.T) (string, *fakeromm.Server, string) {
	t.Helper()
	srv := fetchServer(t)
	dir := fetchDir(t, srv)
	code, e, raw := runCLI(t, dir, "call", "device.register", `{"name":"brick"}`)
	if code != ExitOK {
		t.Fatalf("register code=%d env=%s", code, raw)
	}
	var d struct {
		DeviceID string `json:"device_id"`
	}
	if err := json.Unmarshal(e.Result, &d); err != nil || d.DeviceID == "" {
		t.Fatalf("register result=%s err=%v", e.Result, err)
	}
	return dir, srv, d.DeviceID
}

type cancelOnWrite struct {
	bytes.Buffer
	cancel context.CancelFunc
	after  string
}

func (w *cancelOnWrite) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	if strings.Contains(w.String(), w.after) {
		w.cancel()
	}
	return n, err
}

func runInstalls(ctx context.Context, t *testing.T, dir string, out *cancelOnWrite, args ...string) (ExitCode, string) {
	t.Helper()
	var errb bytes.Buffer
	code := Run(ctx, Env{
		Dir:      dir,
		Stdout:   out,
		Stderr:   &errb,
		Firmware: "testfw",
		Environ:  map[string]string{"GROUT_ROOT": t.TempDir()},
	}, append([]string{"installs"}, args...))
	return code, errb.String()
}

func TestInstallsCheckCmd(t *testing.T) {
	dir, srv, device := installsDir(t)
	srv.QueueInstall(device, 1, []int{101})
	out := &cancelOnWrite{cancel: func() {}}
	code, errs := runInstalls(context.Background(), t, dir, out, "check")
	if code != ExitOK {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errs)
	}
	name := srv.Roms[0].Name
	done := regexp.MustCompile(`(?m)^\d+ install done game=1 platform="Game Boy Advance" name="` + regexp.QuoteMeta(name) + `"$`)
	if !done.MatchString(out.String()) {
		t.Fatalf("out=%q", out.String())
	}
	if strings.Contains(out.String(), "progress") {
		t.Fatalf("progress printed: %q", out.String())
	}
}

func TestInstallsCheckDisabled(t *testing.T) {
	dir, srv, _ := installsDir(t)
	srv.SetInstallsEnabled(false)
	out := &cancelOnWrite{cancel: func() {}}
	code, errs := runInstalls(context.Background(), t, dir, out, "check")
	if code != ExitNotConfigured || !strings.Contains(out.String(), "installs_disabled") {
		t.Fatalf("code=%d out=%q err=%q", code, out.String(), errs)
	}
}

func TestInstallsWatchCancelledExitsZero(t *testing.T) {
	for _, mode := range []string{"live", "adaptive"} {
		t.Run(mode, func(t *testing.T) {
			dir, _, _ := installsDir(t)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			ctx, stop := context.WithCancel(ctx)
			defer stop()
			out := &cancelOnWrite{cancel: stop, after: " online true "}
			code, errs := runInstalls(ctx, t, dir, out, "watch", "--mode", mode)
			if code != ExitOK {
				t.Fatalf("code=%d out=%q err=%q", code, out.String(), errs)
			}
			if !regexp.MustCompile(`^\d+ online true via=(poll|socket)\n`).MatchString(out.String()) || strings.Contains(out.String(), "cancelled") {
				t.Fatalf("out=%q", out.String())
			}
		})
	}
}

func TestInstallsWatchBadMode(t *testing.T) {
	for _, args := range [][]string{
		{"watch", "--mode", "sometimes"},
		{"watch"},
		{"watch", "--mode", "live", "--active-seconds", "-1"},
		{"watch", "--mode", "live", "--idle-max-seconds", "-1"},
	} {
		out := &cancelOnWrite{cancel: func() {}}
		code, errs := runInstalls(context.Background(), t, t.TempDir(), out, args...)
		if code != ExitUsage || !strings.Contains(errs, "grout: ") || out.Len() != 0 {
			t.Fatalf("%v: code=%d out=%q err=%q", args, code, out.String(), errs)
		}
	}
}
