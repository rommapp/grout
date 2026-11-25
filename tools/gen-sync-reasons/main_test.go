package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rommapp/grout/core/savesync"
)

func TestRenderListsEveryReason(t *testing.T) {
	out := render()
	if !strings.HasPrefix(out, "# Sync reason codes\n") || !strings.HasSuffix(out, "\n") || strings.HasSuffix(out, "\n\n") {
		t.Fatalf("framing: %q", out)
	}
	if !strings.Contains(out, intro) {
		t.Fatal("intro missing")
	}
	for _, r := range savesync.Reasons() {
		if !strings.Contains(out, "`"+string(r)+"`") || !strings.Contains(out, r.Description()) {
			t.Errorf("%s missing", r)
		}
	}
	if render() != out {
		t.Fatal("unstable output")
	}
}

func TestCheckFailsOnStaleFile(t *testing.T) {
	out := filepath.Join(t.TempDir(), "reasons.md")
	if err := run(true, out); err == nil {
		t.Fatal("missing file passed the check")
	}
	if err := run(false, out); err != nil {
		t.Fatal(err)
	}
	if err := run(true, out); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, []byte("old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(true, out); err == nil {
		t.Fatal("stale file passed the check")
	}
}
