package main

import (
	"testing"
	"time"

	"grout/settings"
)

func TestParseArgs(t *testing.T) {
	cases := []struct {
		args  []string
		phase phase
		rom   string
		ok    bool
	}{
		{[]string{"before", "/mnt/union/ROMS/GBA/a.gba"}, phaseBefore, "/mnt/union/ROMS/GBA/a.gba", true},
		{[]string{"after", "/mnt/union/ROMS/GBA/a.gba"}, phaseAfter, "/mnt/union/ROMS/GBA/a.gba", true},
		{[]string{"startup"}, phaseStartup, "", true},
		{[]string{"shutdown"}, phaseShutdown, "", true},
		// muOS passes its own argument to shutdown hooks (poweroff or reboot);
		// sync.sh drops it, so grout-sync never sees it.
		{[]string{"shutdown", "poweroff"}, "", "", false},
		{[]string{"before"}, "", "", false},
		{[]string{"before", ""}, "", "", false},
		{[]string{"startup", "/a.gba"}, "", "", false},
		{[]string{"sometime"}, "", "", false},
		{nil, "", "", false},
	}

	for _, tc := range cases {
		p, rom, ok := parseArgs(tc.args)
		if p != tc.phase || rom != tc.rom || ok != tc.ok {
			t.Errorf("%q: got (%q, %q, %v), want (%q, %q, %v)", tc.args, p, rom, ok, tc.phase, tc.rom, tc.ok)
		}
	}
}

// Each moment answers to its own setting only.
func TestPhaseEnabled(t *testing.T) {
	cases := map[phase]settings.Config{
		phaseBefore:   {SyncOnGameLaunch: true},
		phaseAfter:    {SyncOnGameLaunch: true},
		phaseStartup:  {SyncOnStartup: true},
		phaseShutdown: {SyncOnShutdown: true},
	}

	for p, on := range cases {
		if !p.enabled(&on) {
			t.Errorf("%s is off with its setting on", p)
		}
		for other, otherOn := range cases {
			// before and after share Sync on Game Launch.
			if p.aroundGame() && other.aroundGame() {
				continue
			}
			if other != p && p.enabled(&otherOn) {
				t.Errorf("%s is on with only %s's setting", p, other)
			}
		}
	}
}

// Only the startup sync waits for Wi-Fi; a game or a power-off never does.
func TestPhaseNetworkWait(t *testing.T) {
	for _, p := range []phase{phaseBefore, phaseAfter, phaseShutdown} {
		if p.networkWait() != 0 {
			t.Errorf("%s waits %v for the network", p, p.networkWait())
		}
	}
	if phaseStartup.networkWait() <= 0 {
		t.Error("startup does not wait for the network")
	}
}

// A power-off gives a hook about 10 seconds, so a shutdown request must leave
// room for the server check and the upload.
func TestPhaseRequestTimeout(t *testing.T) {
	if got := phaseShutdown.requestTimeout(time.Minute); got > 5*time.Second {
		t.Errorf("shutdown requests may take %v", got)
	}
	if got := phaseBefore.requestTimeout(3 * time.Second); got != 3*time.Second {
		t.Errorf("a shorter configured timeout became %v", got)
	}
	if got := phaseStartup.requestTimeout(0); got <= 0 {
		t.Errorf("no configured timeout became %v", got)
	}
}
