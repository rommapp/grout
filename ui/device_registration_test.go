package ui

import (
	"strings"
	"testing"

	"grout/cfw"
	"grout/settings"
)

func TestSaveSyncRows_KeysAreUniqueAndPresent(t *testing.T) {
	seen := make(map[string]bool)
	for _, row := range saveSyncRows(settings.Host{}, allSyncHooks) {
		if row.key == "" {
			t.Errorf("%q has no key", row.label)
		}
		if seen[row.key] {
			t.Errorf("two rows share the key %q", row.key)
		}
		seen[row.key] = true
	}
}

// A row that navigates needs somewhere to go, and one that holds a value must
// not also be treated as navigation. Device name is neither: the screen
// handles it itself, so it is deliberately absent from the destinations.
func TestSaveSyncRows_ValueAndNavigationRowsAreDistinct(t *testing.T) {
	for _, row := range saveSyncRows(settings.Host{}, allSyncHooks) {
		_, leads := saveSyncDestinations[row.key]

		if !row.leadsSomewhere() && leads {
			t.Errorf("%q holds a value but is also listed as going somewhere", row.key)
		}
	}
}

// The row shows the name the device is registered under, so the user can see
// what they are about to change.
func TestSaveSyncRows_DeviceNameIsShown(t *testing.T) {
	rows := saveSyncRows(settings.Host{DeviceName: "Living Room RG35XX"}, allSyncHooks)
	items := settingItems(rows, settings.Config{})

	for i, row := range rows {
		if row.key != "device_name" {
			continue
		}
		if got := items[i].Options[0].DisplayName; got != "Living Room RG35XX" {
			t.Errorf("row shows %q, want the registered device name", got)
		}
		return
	}
	t.Fatal("no device name row")
}

// Changing the backup limit has to survive the screen. It used to be written
// into the caller's own config and then compared against that same config to
// decide whether to save, which can never be true, so the setting was lost on
// the next launch.
func TestSaveSyncRows_BackupLimitRoundTrips(t *testing.T) {
	for _, limit := range []int{5, 10, 15, 0} {
		before := settings.Config{SaveBackupLimit: limit}
		after := before

		rows := saveSyncRows(settings.Host{}, allSyncHooks)
		applySettingRows(rows, &after, settingItems(rows, before))

		if after.SaveBackupLimit != limit {
			t.Errorf("limit %d came back as %d", limit, after.SaveBackupLimit)
		}
	}
}

// Zero means no limit, which is also what an unset config holds, so the row
// has to show that rather than fall through to the first entry.
func TestSaveSyncRows_UnsetLimitShowsNoLimit(t *testing.T) {
	rows := saveSyncRows(settings.Host{}, allSyncHooks)
	items := settingItems(rows, settings.Config{})

	for i, row := range rows {
		if row.key != "backup_limit" {
			continue
		}
		if got := items[i].Options[items[i].SelectedOption].Value; got != 0 {
			t.Errorf("an unset limit opened on %v, want No Limit", got)
		}
		return
	}
	t.Fatal("no backup limit row")
}

var allSyncHooks = cfw.SyncHooks{GameLaunch: true, Startup: true, Shutdown: true}

// The settings for syncing without opening grout have to survive the screen
// both ways, each on its own.
func TestSaveSyncRows_SyncTogglesRoundTrip(t *testing.T) {
	fields := map[string]func(*settings.Config) *bool{
		"sync_on_game_launch": func(c *settings.Config) *bool { return &c.SyncOnGameLaunch },
		"sync_on_startup":     func(c *settings.Config) *bool { return &c.SyncOnStartup },
		"sync_on_shutdown":    func(c *settings.Config) *bool { return &c.SyncOnShutdown },
	}

	for key, field := range fields {
		for _, enabled := range []bool{true, false} {
			var before, after settings.Config
			*field(&before) = enabled
			*field(&after) = !enabled

			rows := saveSyncRows(settings.Host{}, allSyncHooks)
			applySettingRows(rows, &after, settingItems(rows, before))

			if *field(&after) != enabled {
				t.Errorf("%s: %v came back as %v", key, enabled, *field(&after))
			}
			// Only the row's own setting may change.
			for other, otherField := range fields {
				if other != key && *otherField(&after) != *otherField(&before) {
					t.Errorf("%s changed %s", key, other)
				}
			}
		}
	}
}

// A moment the firmware runs no hook at has nothing to run the sync, so its
// row would promise something that never happens. muOS 2606 has no shutdown
// hook, for one.
func TestSaveSyncRows_SyncTogglesOnlyWithHooks(t *testing.T) {
	cases := []struct {
		hooks cfw.SyncHooks
		want  []string
	}{
		{cfw.SyncHooks{}, nil},
		{cfw.SyncHooks{GameLaunch: true, Startup: true}, []string{"sync_on_game_launch", "sync_on_startup"}},
		{allSyncHooks, []string{"sync_on_game_launch", "sync_on_startup", "sync_on_shutdown"}},
	}

	for _, tc := range cases {
		var got []string
		for _, row := range saveSyncRows(settings.Host{}, tc.hooks) {
			switch row.key {
			case "sync_on_game_launch", "sync_on_startup", "sync_on_shutdown":
				got = append(got, row.key)
			}
		}
		if strings.Join(got, ",") != strings.Join(tc.want, ",") {
			t.Errorf("%+v offered %v, want %v", tc.hooks, got, tc.want)
		}
	}
}
