// grout-sync syncs saves without opening a window, from hooks the firmware
// runs (see scripts/muOS/hooks):
//
//	grout-sync before <rom path>   right before a game starts: that game's saves
//	grout-sync after  <rom path>   right after it exits: that game's saves
//	grout-sync startup             once the system has booted: every save
//	grout-sync shutdown            while it powers off: uploads only
//
// It runs from grout's own folder, reading the same config, cache and device
// registration as the app, and only when the setting for that moment is on in
// the Save Sync settings. Only save files are synced. Nothing here may hold up
// a game or a power-off for long, or ask anything: with no network it stops at
// once, a server that does not answer within 5 seconds is skipped, a conflict
// or a slot choice waits for the next manual sync, and everything is written
// to logs/sync.log.
package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"grout/cache"
	"grout/cfw"
	"grout/romm"
	"grout/saves"
	"grout/settings"

	_ "github.com/BrandonKowalski/certifiable"
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

// reachTimeout is the most a run waits to learn whether RomM is there. Past
// it the game, or the power-off, goes on without a sync.
const reachTimeout = 5 * time.Second

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	phase, romPath, ok := parseArgs(args)
	if !ok {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}

	gaba.SetLogPath(filepath.Join("logs", "sync.log"))
	logger := gaba.GetLogger().With("phase", string(phase))
	slog.SetDefault(gaba.GetLogger())

	// Kept whatever the settings say: the startup sync relies on it to leave
	// the game being played alone.
	switch phase {
	case phaseBefore:
		if err := markPlaying(romPath); err != nil {
			logger.Warn("Cannot record the game being played", "error", err)
		}
	case phaseAfter:
		if err := clearPlaying(); err != nil {
			logger.Warn("Cannot clear the game being played", "error", err)
		}
	}

	if _, err := cfw.Active(); err != nil {
		logger.Error("Unknown firmware", "error", err)
		return 1
	}

	config, err := settings.LoadConfig()
	if err != nil {
		logger.Error("Cannot read the config", "error", err)
		return 1
	}
	gaba.SetRawLogLevel(string(config.LogLevel))

	if !phase.enabled(config) {
		logger.Debug("Sync is off for this moment")
		return 0
	}
	if len(config.Hosts) == 0 {
		logger.Info("No RomM server configured")
		return 0
	}
	host := config.Hosts[0]
	if host.DeviceID == "" {
		logger.Info("Device not registered for save sync")
		return 0
	}
	if !host.HasTokenAuth() {
		logger.Warn("Stored credentials need re-pairing; open grout to sign in again")
		return 1
	}

	// No network: stop at once, unless this is the startup sync, which runs in
	// the background while Wi-Fi comes up.
	if !waitForNetwork(phase.networkWait()) {
		logger.Info("Not connected to a network, skipping", "rom", romPath)
		return 0
	}

	// Connected but RomM does not answer in time: go on without a sync.
	if _, err := romm.NewClientFromHost(host, reachTimeout).GetHeartbeat(); err != nil {
		logger.Info("RomM server unreachable, skipping", "rom", romPath, "error", err)
		return 0
	}

	unlock, err := acquireLock(lockFile, phase.lockWait())
	if err != nil {
		logger.Info("Another sync is running, skipping", "rom", romPath, "error", err)
		return 0
	}
	defer unlock()

	// The firmware layer finds the rom folder through the environment, as in
	// the app.
	os.Setenv(settings.RomStorageEnvVar, string(config.MuOSRomStorage))

	if err := cache.InitCacheManager(host, *config); err != nil {
		logger.Error("Cannot open the cache", "error", err)
		return 1
	}
	defer cache.GetCacheManager().Close()

	client := romm.NewClientFromHost(host, phase.requestTimeout(config.ApiTimeout.Duration()))

	started := time.Now()
	var result saves.SyncResult
	var subject string

	switch phase {
	case phaseBefore, phaseAfter:
		// Every game passes through the hook, RomM's or not; one RomM does
		// not know is let go here.
		rom, err := saves.LocateRom(config, romPath)
		if errors.Is(err, saves.ErrRomNotFound) {
			logger.Debug("Game not in the RomM library, nothing to sync", "rom", romPath)
			return 0
		}
		if err != nil {
			logger.Error("Cannot look up the game", "rom", romPath, "error", err)
			return 1
		}
		subject = rom.RomName
		result, err = saves.ResolveSaveSyncForRom(client, config, host.DeviceID, rom)
		if err != nil {
			logger.Error("Save sync failed", "rom", rom.RomName, "error", err)
			return 1
		}

	case phaseStartup:
		subject = "all games"
		result, err = saves.ResolveSaveSync(client, config, host.DeviceID)
		if err != nil {
			logger.Error("Save sync failed", "error", err)
			return 1
		}
		// A game may have been opened while this one waited for the network.
		// The emulator owns that save until the game exits, and the sync after
		// it takes care of it.
		if path, ok := playing(); ok {
			if rom, err := saves.LocateRom(config, path); err == nil {
				logger.Info("Leaving out the game being played", "rom", rom.RomName)
				result.Items = saves.WithoutRom(result.Items, rom.RomID)
			}
		}

	case phaseShutdown:
		subject = "changed saves"
		result, err = saves.ResolveSaveUploads(client, config, host.DeviceID)
		if err != nil {
			logger.Error("Save upload failed", "error", err)
			return 1
		}
	}

	items := saves.Unattended(result.Items)
	report := saves.ExecuteSaveSync(client, config, host.DeviceID, items, result.SessionID, nil)

	logger.Info("Save sync done",
		"rom", subject,
		"uploaded", report.Uploaded,
		"downloaded", report.Downloaded,
		"conflicts", report.Conflicts,
		"errors", report.Errors,
		"took", time.Since(started).Round(time.Millisecond).String(),
	)

	if report.Errors > 0 {
		return 1
	}
	return 0
}

// waitForNetwork reports whether the device is on a network, waiting up to
// wait for it to join one.
func waitForNetwork(wait time.Duration) bool {
	deadline := time.Now().Add(wait)
	for {
		if onNetwork() {
			return true
		}
		if !time.Now().Before(deadline) {
			return false
		}
		time.Sleep(time.Second)
	}
}
