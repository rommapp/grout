// grout-sync syncs the saves of one game without opening a window.
//
// A firmware's launcher runs it right before a game starts and right after
// it exits (see scripts/muOS/hooks):
//
//	grout-sync before <rom path>
//	grout-sync after  <rom path>
//
// It runs from grout's own folder, reading the same config, cache and device
// registration as the app, and only when Sync on Game Launch is turned on in
// the Save Sync settings. Only save files are synced. Nothing here may hold
// up a game for long or ask anything: with no network the game starts at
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

const usage = "usage: grout-sync before|after <rom path>"

// reachTimeout is the most a launch waits to learn whether RomM is there,
// before or after the game. Past it the game goes on without a sync.
const reachTimeout = 5 * time.Second

// requestTimeout bounds each request to the server. A game is waiting on
// this, so it is kept well under the app's own API timeout.
const requestTimeout = 15 * time.Second

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) != 2 || (args[0] != "before" && args[0] != "after") {
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	phase, romPath := args[0], args[1]

	gaba.SetLogPath(filepath.Join("logs", "sync.log"))
	logger := gaba.GetLogger().With("phase", phase)
	slog.SetDefault(gaba.GetLogger())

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

	// The hooks can outlive the setting (they are removed when grout exits),
	// so the setting is checked here as well.
	if !config.SyncOnGameLaunch {
		logger.Debug("Sync on game launch is off")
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

	// No network: the game starts at once.
	if !onNetwork() {
		logger.Info("Not connected to a network, skipping", "rom", romPath)
		return 0
	}

	// Connected but RomM does not answer in time: the game starts anyway.
	if _, err := romm.NewClientFromHost(host, reachTimeout).GetHeartbeat(); err != nil {
		logger.Info("RomM server unreachable, skipping", "rom", romPath, "error", err)
		return 0
	}

	// The firmware layer finds the rom folder through the environment, as in
	// the app.
	os.Setenv(settings.RomStorageEnvVar, string(config.MuOSRomStorage))

	if err := cache.InitCacheManager(host, *config); err != nil {
		logger.Error("Cannot open the cache", "error", err)
		return 1
	}
	defer cache.GetCacheManager().Close()

	// Every game passes through the hook, RomM's or not; one RomM does not
	// know is let go here.
	rom, err := saves.LocateRom(config, romPath)
	if errors.Is(err, saves.ErrRomNotFound) {
		logger.Debug("Game not in the RomM library, nothing to sync", "rom", romPath)
		return 0
	}
	if err != nil {
		logger.Error("Cannot look up the game", "rom", romPath, "error", err)
		return 1
	}

	timeout := config.ApiTimeout.Duration()
	if timeout <= 0 || timeout > requestTimeout {
		timeout = requestTimeout
	}
	client := romm.NewClientFromHost(host, timeout)

	started := time.Now()
	result, err := saves.ResolveSaveSyncForRom(client, config, host.DeviceID, rom)
	if err != nil {
		logger.Error("Save sync failed", "rom", rom.RomName, "error", err)
		return 1
	}

	items := saves.Unattended(result.Items)
	report := saves.ExecuteSaveSync(client, config, host.DeviceID, items, result.SessionID, nil)

	logger.Info("Save sync done",
		"rom", rom.RomName,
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
