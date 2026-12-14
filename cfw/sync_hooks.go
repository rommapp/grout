package cfw

import "grout/files"

// SyncHooks says at which moments the firmware runs a hook grout installs, so
// saves can sync without opening grout.
type SyncHooks struct {
	// GameLaunch: right before a game starts and right after it exits.
	GameLaunch bool
	// Startup: once the system has booted.
	Startup bool
	// Shutdown: while the system powers off or reboots.
	Shutdown bool
}

// muOSEventHooks is the script newer muOS runs user hooks through, for events
// such as startup and shutdown. muOS 2606 has none: it runs only startup
// scripts, through its User Init Scripts.
const muOSEventHooks = "/opt/muos/script/system/hook.sh"

// ActiveSyncHooks reports the hooks the running firmware offers.
func ActiveSyncHooks() SyncHooks {
	if GetCFW() != MuOS {
		return SyncHooks{}
	}
	return SyncHooks{
		GameLaunch: true,
		Startup:    true,
		Shutdown:   files.FileExists(muOSEventHooks),
	}
}
