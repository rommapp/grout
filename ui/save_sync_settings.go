package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

var askDeviceName = func(current string) (string, error) {
	res, err := gaba.Keyboard(current, localize("help_exit_text", "Press any button to close help"))
	if err != nil {
		return "", err
	}
	return res.Text, nil
}

var runRename = (*screens).renameDevice

func saveBackupLabel(limit int) string {
	if limit == config.SaveBackupsUnlimited {
		return localize("save_sync_backup_no_limit", "No Limit")
	}
	return strconv.Itoa(limit)
}

func saveBackupOptions() []gaba.Option {
	choices := config.SaveBackupChoices()
	options := make([]gaba.Option, len(choices))
	for i, c := range choices {
		options[i] = gaba.Option{DisplayName: saveBackupLabel(c), Value: c}
	}
	return options
}

func saveSyncRows() []settingRow {
	return []settingRow{
		{key: settingKeyDeviceName, label: localize("save_sync_device_name", "Device Name")},
		{
			key: settingKeySaveBackups, label: localize("save_sync_backup_limit", "Save Backups"),
			options: saveBackupOptions(),
			get:     func(c config.Config) any { return c.SaveBackupLimit },
			set:     func(p *grout.SettingsPatch, v any) { n := v.(int); p.SaveBackupLimit = &n },
			def:     5,
		},
	}
}

func (s *screens) saveSyncSettings(any) (any, error) {
	table := settingsTable{
		title:  localize("settings_save_sync", "Save Sync"),
		footer: generalFooter(),
		rows:   saveSyncRows(),
	}
	return s.loopTable(table, nil, s.openSaveSync)
}

func (s *screens) openSaveSync(key settingKey) OutcomeKind {
	if key == settingKeyDeviceName {
		return s.deviceNameFlow()
	}
	return ""
}

func (s *screens) currentDeviceName() string {
	cfg := s.g.Settings()
	if len(cfg.Hosts) == 0 {
		return ""
	}
	return cfg.Hosts[0].DeviceName
}

func (s *screens) deviceNameFlow() OutcomeKind {
	current := s.currentDeviceName()
	typed, err := askDeviceName(current)
	if errors.Is(err, gaba.ErrCancelled) {
		return ""
	}
	if err != nil {
		gaba.GetLogger().Error("device name keyboard failed", "error", err)
		showAdvancedMessage(unexpectedMessage(), footerContinue())
		return ""
	}
	name := strings.TrimSpace(typed)
	if name == "" || name == current {
		return ""
	}
	res := runRename(s, name)
	if !res.done || s.stopped() || s.cancelledCall(res.err) {
		return ""
	}
	if res.err != nil {
		gaba.GetLogger().Error("device rename failed", "error", res.err)
		if kind := s.signedOutOn(res.err); kind != "" {
			return kind
		}
		showAdvancedMessage(flowErrorMessage(res.err, s.hostURL()), footerContinue())
	}
	return ""
}

func (s *screens) renameDevice(name string) processed[grout.DeviceInfo] {
	return process(s.ctx, localize("device_registration_updating", "Updating device..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
	}, func(ctx context.Context) (grout.DeviceInfo, error) {
		return s.g.RegisterDevice(ctx, name)
	})
}
