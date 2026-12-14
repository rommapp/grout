package main

import (
	"time"

	"grout/settings"
)

// phase is the moment grout-sync runs at.
type phase string

const (
	// before and after run around one game, from the launcher's prep and
	// done steps, with that game's rom path.
	phaseBefore phase = "before"
	phaseAfter  phase = "after"
	// startup runs once the system has booted, in the background.
	phaseStartup phase = "startup"
	// shutdown runs while the system powers off, which waits for it only a
	// few seconds.
	phaseShutdown phase = "shutdown"
)

const usage = `usage: grout-sync before|after <rom path>
       grout-sync startup|shutdown`

// parseArgs reads the phase and, for the phases around a game, its rom path.
func parseArgs(args []string) (phase, string, bool) {
	if len(args) == 0 {
		return "", "", false
	}
	switch p := phase(args[0]); p {
	case phaseBefore, phaseAfter:
		if len(args) == 2 && args[1] != "" {
			return p, args[1], true
		}
	case phaseStartup, phaseShutdown:
		if len(args) == 1 {
			return p, "", true
		}
	}
	return "", "", false
}

// aroundGame is true for the phases a launcher runs around one game.
func (p phase) aroundGame() bool {
	return p == phaseBefore || p == phaseAfter
}

// enabled reports whether the setting for this phase is on. The hooks can
// outlive their setting (they are updated only when grout exits), so it is
// checked on every run.
func (p phase) enabled(config *settings.Config) bool {
	switch p {
	case phaseBefore, phaseAfter:
		return config.SyncOnGameLaunch
	case phaseStartup:
		return config.SyncOnStartup
	case phaseShutdown:
		return config.SyncOnShutdown
	}
	return false
}

// networkWait is how long the phase waits for the device to join a network.
// Only startup waits: it runs in the background while Wi-Fi is still coming
// up. A game or a power-off never waits for it.
func (p phase) networkWait() time.Duration {
	if p == phaseStartup {
		return 60 * time.Second
	}
	return 0
}

// lockWait is how long the phase waits for another grout-sync to finish.
// Startup can wait for a game's quick sync; a game or a power-off would
// rather skip than wait for a whole-library sync.
func (p phase) lockWait() time.Duration {
	switch p {
	case phaseStartup:
		return 30 * time.Second
	case phaseShutdown:
		return 2 * time.Second
	}
	return reachTimeout
}

// requestTimeout bounds each request to the server. Around a game the player
// is waiting, and a power-off gives a hook only about 10 seconds in all.
func (p phase) requestTimeout(configured time.Duration) time.Duration {
	limit := 15 * time.Second
	switch p {
	case phaseStartup:
		limit = 30 * time.Second
	case phaseShutdown:
		limit = 5 * time.Second
	}
	if configured <= 0 || configured > limit {
		return limit
	}
	return configured
}
