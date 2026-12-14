package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParsePlaying(t *testing.T) {
	const rom = "/mnt/union/ROMS/GBA/Pokemon Emerald.gba"

	cases := map[string]struct {
		record, bootID string
		want           bool
	}{
		"this boot":                     {playingRecord("boot-a", rom), "boot-a", true},
		"left from before a power loss": {playingRecord("boot-a", rom), "boot-b", false},
		"boot unknown now":              {playingRecord("boot-a", rom), "", true},
		"boot unknown when written":     {playingRecord("", rom), "boot-b", true},
		"no rom":                        {playingRecord("boot-a", ""), "boot-a", false},
		"not a record":                  {"garbage", "boot-a", false},
	}

	for name, tc := range cases {
		got, ok := parsePlaying(tc.record, tc.bootID)
		if ok != tc.want || (ok && got != rom) {
			t.Errorf("%s: got (%q, %v), want ok=%v", name, got, ok, tc.want)
		}
	}
}

// grout-sync runs from grout's folder, so the record lives in the working
// directory.
func TestMarkAndClearPlaying(t *testing.T) {
	t.Chdir(t.TempDir())

	if err := markPlaying("/roms/a.gba"); err != nil {
		t.Fatal(err)
	}
	if rom, ok := playing(); !ok || rom != "/roms/a.gba" {
		t.Fatalf("got (%q, %v) after marking", rom, ok)
	}

	if err := clearPlaying(); err != nil {
		t.Fatal(err)
	}
	if _, ok := playing(); ok {
		t.Fatal("still playing after clearing")
	}
	// The done step can run without a prep step before it.
	if err := clearPlaying(); err != nil {
		t.Fatalf("clearing twice: %v", err)
	}
}

// A second run waits for the first, then gives up.
func TestAcquireLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), lockFile)

	unlock, err := acquireLock(path, 0)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := acquireLock(path, 300*time.Millisecond); !errors.Is(err, errLocked) {
		t.Fatalf("second lock: %v, want errLocked", err)
	}

	unlock()
	again, err := acquireLock(path, 0)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	again()

	if _, err := os.Stat(path); err != nil {
		t.Fatalf("lock file: %v", err)
	}
}
