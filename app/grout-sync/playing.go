package main

import (
	"os"
	"strings"
)

// playingFile names the game being played. The launcher's prep step writes it
// and its done step removes it, so the startup sync, running in the background
// while a game may already be open, leaves that game's save alone.
const playingFile = ".playing"

// bootIDFile changes on every boot. It tells a record of this boot from one
// left behind when the device lost power mid-game. File times cannot: these
// devices often have no battery-backed clock, so the time jumps once the
// network sets it.
const bootIDFile = "/proc/sys/kernel/random/boot_id"

// markPlaying records romPath as the game being played.
func markPlaying(romPath string) error {
	return os.WriteFile(playingFile, []byte(playingRecord(currentBootID(), romPath)), 0o644)
}

// clearPlaying records that no game is being played.
func clearPlaying() error {
	err := os.Remove(playingFile)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// playing returns the rom path of the game being played, if any.
func playing() (string, bool) {
	record, err := os.ReadFile(playingFile)
	if err != nil {
		return "", false
	}
	return parsePlaying(string(record), currentBootID())
}

func currentBootID() string {
	id, err := os.ReadFile(bootIDFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(id))
}

// playingRecord is the boot the game was started in, then its rom path.
func playingRecord(bootID, romPath string) string {
	return bootID + "\n" + romPath
}

// parsePlaying reads a record, counting it only if it is from this boot. When
// the boot cannot be told, the record counts: leaving one game out of a sync
// is the safer mistake.
func parsePlaying(record, bootID string) (string, bool) {
	recordBoot, romPath, ok := strings.Cut(record, "\n")
	if !ok || romPath == "" {
		return "", false
	}
	if bootID != "" && recordBoot != "" && recordBoot != bootID {
		return "", false
	}
	return romPath, true
}
