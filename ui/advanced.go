package ui

import (
	"context"
	"errors"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/library"
	uatomic "go.uber.org/atomic"
)

type cacheScope int

const (
	cacheScopeMetadata cacheScope = iota
	cacheScopeArtwork
	cacheScopeAll
)

type preloadScope int

const (
	preloadMissing preloadScope = iota
	preloadAll
)

var captureInput = gaba.ShowInputCapture

var showAdvancedMessage = func(message string, footer gaba.FooterHelpItem) {
	_, _ = gaba.ConfirmationMessage(message, []gaba.FooterHelpItem{footer}, gaba.MessageOptions{})
}

var scanRomStorage = (*screens).rescanRoms

func footerExit() gaba.FooterHelpItem { return footerItem("A", "button_exit", "Exit") }

func timeOption(id, fallback string, d time.Duration) gaba.Option {
	return gaba.Option{DisplayName: localize(id, fallback), Value: d}
}

func downloadTimeoutOptions() []gaba.Option {
	return []gaba.Option{
		timeOption("time_15_minutes", "15 Minutes", 15*time.Minute),
		timeOption("time_30_minutes", "30 Minutes", 30*time.Minute),
		timeOption("time_45_minutes", "45 Minutes", 45*time.Minute),
		timeOption("time_60_minutes", "60 Minutes", 60*time.Minute),
		timeOption("time_75_minutes", "75 Minutes", 75*time.Minute),
		timeOption("time_90_minutes", "90 Minutes", 90*time.Minute),
		timeOption("time_105_minutes", "105 Minutes", 105*time.Minute),
		timeOption("time_120_minutes", "120 Minutes", 120*time.Minute),
	}
}

func apiTimeoutOptions() []gaba.Option {
	return []gaba.Option{
		timeOption("time_15_seconds", "15 Seconds", 15*time.Second),
		timeOption("time_30_seconds", "30 Seconds", 30*time.Second),
		timeOption("time_45_seconds", "45 Seconds", 45*time.Second),
		timeOption("time_60_seconds", "60 Seconds", 60*time.Second),
		timeOption("time_75_seconds", "75 Seconds", 75*time.Second),
		timeOption("time_90_seconds", "90 Seconds", 90*time.Second),
		timeOption("time_120_seconds", "120 Seconds", 120*time.Second),
		timeOption("time_180_seconds", "180 Seconds", 180*time.Second),
		timeOption("time_240_seconds", "240 Seconds", 240*time.Second),
		timeOption("time_300_seconds", "300 Seconds", 300*time.Second),
	}
}

func logLevelLabel(l config.LogLevel) string {
	switch l {
	case config.LogLevelDebug:
		return localize("log_level_debug", "Debug")
	case config.LogLevelInfo:
		return localize("log_level_info", "Info")
	}
	return localize("log_level_error", "Error")
}

func logLevelOptions() []gaba.Option {
	levels := config.LogLevels()
	options := make([]gaba.Option, len(levels))
	for i, l := range levels {
		options[i] = gaba.Option{DisplayName: logLevelLabel(l), Value: l}
	}
	return options
}

func romStorageLabel(r config.RomStorage) string {
	switch r {
	case config.RomStorageSD1:
		return "SD1"
	case config.RomStorageSD2:
		return "SD2"
	case config.RomStorageUSB:
		return "USB"
	}
	return localize("settings_rom_storage_auto", "Auto")
}

func romStorageOptions() []gaba.Option {
	storages := config.RomStorages()
	options := make([]gaba.Option, len(storages))
	for i, r := range storages {
		options[i] = gaba.Option{DisplayName: romStorageLabel(r), Value: r}
	}
	return options
}

func advancedRows(fw *firmware.Firmware, hasInputMapping bool) []settingRow {
	rows := []settingRow{
		{key: settingKeyPreloadArtwork, label: localize("settings_sync_artwork", "Preload Artwork")},
		{key: settingKeyRebuildCache, label: localize("settings_rebuild_cache", "Rebuild Cache")},
		{
			key: settingKeyDownloadTimeout, label: localize("settings_download_timeout", "Download Timeout"),
			options: downloadTimeoutOptions(),
			get:     func(c config.Config) any { return c.DownloadTimeout.Duration() },
			set:     func(p *grout.SettingsPatch, v any) { d := v.(time.Duration); p.DownloadTimeout = &d },
			def:     60 * time.Minute,
		},
		{
			key: settingKeyAPITimeout, label: localize("settings_api_timeout", "API Timeout"),
			options: apiTimeoutOptions(),
			get:     func(c config.Config) any { return c.ApiTimeout.Duration() },
			set:     func(p *grout.SettingsPatch, v any) { d := v.(time.Duration); p.APITimeout = &d },
			def:     30 * time.Second,
		},
		{key: settingKeyServerAddress, label: localize("settings_server_address", "Server Address")},
		{
			key: settingKeyLogLevel, label: localize("settings_log_level", "Log Level"),
			options: logLevelOptions(),
			get:     func(c config.Config) any { return c.LogLevel },
			set:     func(p *grout.SettingsPatch, v any) { l := v.(config.LogLevel); p.LogLevel = &l },
			def:     config.LogLevelError,
		},
		{key: settingKeyInputMapping, label: localize("settings_input_mapping", "Input Mapping")},
	}
	if fw.RomStorageSelectable() {
		rows = append(rows, settingRow{
			key: settingKeyRomStorage, label: localize("settings_rom_storage", "ROM Storage"),
			options: romStorageOptions(),
			get:     func(c config.Config) any { return c.MuOSRomStorage },
			set:     func(p *grout.SettingsPatch, v any) { r := v.(config.RomStorage); p.MuOSRomStorage = &r },
			def:     config.RomStorageAuto,
		})
	}
	if hasInputMapping {
		rows = append(rows, settingRow{key: settingKeyResetInputMapping, label: localize("settings_reset_input_mapping", "Reset Input Mapping")})
	}
	return rows
}

func (s *screens) advanced(any) (any, error) {
	return s.runAdvanced(advancedRows(s.g.Firmware(), s.g.HasInputMapping()))
}

func (s *screens) runAdvanced(rows []settingRow) (any, error) {
	table := settingsTable{
		title:      localize("settings_advanced", "Advanced"),
		footer:     settingsFooter(),
		rows:       rows,
		beforeSave: s.pauseForRomStorage,
	}
	signedOut := false
	out, err := s.loopTable(table, func(res tableResult) {
		if res.before.MuOSRomStorage != res.after.MuOSRomStorage {
			signedOut = scanRomStorage(s) == OutcomeSignedOut
		}
	}, s.openAdvanced)
	if err == nil && signedOut {
		return Outcome{Kind: OutcomeSignedOut}, nil
	}
	return out, err
}

func (s *screens) openAdvanced(key settingKey) OutcomeKind {
	switch key {
	case settingKeyPreloadArtwork:
		return s.preloadArtwork()
	case settingKeyRebuildCache:
		return s.rebuildCache()
	case settingKeyServerAddress:
		return s.changeServerAddressFlow()
	case settingKeyInputMapping:
		return s.inputMappingFlow()
	case settingKeyResetInputMapping:
		return s.resetInputMappingFlow()
	}
	return ""
}

func (s *screens) pauseForRomStorage(p grout.SettingsPatch) {
	if p.MuOSRomStorage != nil && *p.MuOSRomStorage != s.g.Settings().MuOSRomStorage {
		s.pauseBackgroundRefresh()
	}
}

func progressFraction(p library.Progress) (float64, bool) {
	if p.Total <= 0 {
		return 0, false
	}
	return float64(min(max(p.Done, 0), p.Total)) / float64(p.Total), true
}

func (s *screens) rescanRoms() OutcomeKind {
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := process(s.ctx, localize("tools_scanning", "Scanning..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
	}, func(ctx context.Context) (library.ScanResult, error) {
		return s.g.Scan(ctx, func(p library.Progress) {
			if f, ok := progressFraction(p); ok {
				progress.Store(f)
			}
		})
	})
	if !res.done || s.stopped() {
		return ""
	}
	if res.err != nil {
		gaba.GetLogger().Error("rom storage scan failed", "error", res.err)
		if kind := s.signedOutOn(res.err); kind != "" {
			return kind
		}
		showAdvancedMessage(flowErrorMessage(res.err, s.hostURL()), footerContinue())
	}
	return ""
}

func askScope[T any](message string, options []gaba.SelectionOption) (T, bool) {
	var zero T
	res, err := gaba.SelectionMessage(message, options, []gaba.FooterHelpItem{footerCancel(), footerContinue()}, gaba.SelectionMessageSettings{})
	if errors.Is(err, gaba.ErrCancelled) {
		return zero, false
	}
	if err != nil {
		gaba.GetLogger().Error("scope prompt failed", "error", err)
		showAdvancedMessage(unexpectedMessage(), footerContinue())
		return zero, false
	}
	value, ok := res.SelectedValue.(T)
	return value, ok
}

func preloadMessage(r grout.CoverSyncResult) string {
	return localizeWith("artwork_preload_done", "{{.Fetched}} covers downloaded, {{.Skipped}} already cached, {{.Failed}} failed.",
		map[string]any{"Fetched": r.Fetched, "Skipped": r.Skipped, "Failed": r.Failed})
}

func (s *screens) preloadArtwork() OutcomeKind {
	scope, ok := askScope[preloadScope](localize("artwork_sync_preload_choice", "Do you want to preload all or missing artwork ?"), []gaba.SelectionOption{
		{DisplayName: localize("artwork_sync_preload_missing", "Missing Only"), Value: preloadMissing},
		{DisplayName: localize("artwork_sync_preload_all", "All"), Value: preloadAll},
	})
	if !ok {
		return ""
	}
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := process(s.ctx, localize("artwork_sync_processing", "Processing artwork..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
		CancelButton:        icons.VirtualButtonB,
	}, func(ctx context.Context) (grout.CoverSyncResult, error) {
		if scope == preloadAll {
			if err := s.g.ClearCovers(ctx); err != nil {
				return grout.CoverSyncResult{}, err
			}
		}
		return s.g.SyncCovers(ctx, func(p library.Progress) {
			if f, ok := progressFraction(p); ok {
				progress.Store(f)
			}
		})
	})
	if !res.done || s.stopped() || s.cancelledCall(res.err) {
		return ""
	}
	return s.finishPreload(res.value, res.err)
}

func (s *screens) finishPreload(r grout.CoverSyncResult, err error) OutcomeKind {
	if err != nil {
		gaba.GetLogger().Error("artwork preload failed", "error", err)
		if kind := s.signedOutOn(err); kind != "" {
			return kind
		}
		showAdvancedMessage(flowErrorMessage(err, s.hostURL()), footerContinue())
		return ""
	}
	gaba.GetLogger().Info("artwork preload complete", "fetched", r.Fetched, "skipped", r.Skipped, "failed", r.Failed)
	showAdvancedMessage(preloadMessage(r), footerContinue())
	return ""
}

func rebuildDoneMessage(scope cacheScope) string {
	switch scope {
	case cacheScopeArtwork:
		return localize("cache_rebuilt_artwork", "Artwork cleared.")
	case cacheScopeAll:
		return localize("cache_rebuilt_all", "Metadata rebuilt and artwork cleared.")
	}
	return localize("cache_rebuilt_metadata", "Metadata rebuilt.")
}

func (s *screens) rebuildCache() OutcomeKind {
	scope, ok := askScope[cacheScope](localize("cache_clear_prompt", "What would you like to clear?"), []gaba.SelectionOption{
		{DisplayName: localize("cache_clear_metadata", "Metadata"), Value: cacheScopeMetadata},
		{DisplayName: localize("cache_clear_artwork", "Artwork"), Value: cacheScopeArtwork},
		{DisplayName: localize("cache_clear_both", "All"), Value: cacheScopeAll},
	})
	if !ok {
		return ""
	}
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := process(s.ctx, localize("cache_building", "Building cache..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
	}, func(ctx context.Context) (struct{}, error) {
		if scope != cacheScopeMetadata {
			if err := s.g.ClearCovers(ctx); err != nil {
				return struct{}{}, err
			}
		}
		if scope == cacheScopeArtwork {
			progress.Store(1)
			return struct{}{}, nil
		}
		_, err := s.g.Refresh(ctx, grout.RefreshOptions{Full: true, Scan: true}, func(p library.Progress) {
			if f, ok := refreshProgress(p); ok {
				progress.Store(f)
			}
		})
		return struct{}{}, err
	})
	if !res.done || s.stopped() {
		return ""
	}
	if res.err == nil && scope != cacheScopeArtwork {
		s.background.skip()
	}
	return s.finishRebuild(scope, res.err)
}

func (s *screens) finishRebuild(scope cacheScope, err error) OutcomeKind {
	if err != nil {
		gaba.GetLogger().Error("cache rebuild failed", "error", err)
		if kind := s.signedOutOn(err); kind != "" {
			return kind
		}
		showAdvancedMessage(localize("cache_rebuild_failed", "Cache rebuild failed")+"\n"+flowErrorMessage(err, s.hostURL()), footerContinue())
		return ""
	}
	showAdvancedMessage(rebuildDoneMessage(scope), footerContinue())
	return ""
}

func (s *screens) changeServerAddressFlow() OutcomeKind {
	kind, err := s.changeServerAddress()
	if err != nil {
		gaba.GetLogger().Error("server address change failed", "error", err)
		showAdvancedMessage(unexpectedMessage(), footerContinue())
		return ""
	}
	return kind
}

func (s *screens) inputMappingFlow() OutcomeKind {
	mapping := captureInput(gaba.InputCaptureOptions{
		Title:             localize("input_capture_title", "Grout Input Mapping"),
		InstructionText:   localize("input_capture_instruction", "Press and hold each button when prompted."),
		ReleasedEarlyText: localize("input_capture_released_early", "Released too early!"),
		CompleteText:      localize("input_capture_complete", "Input Mapping Complete!"),
		HoldDuration:      500 * time.Millisecond,
	})
	if mapping == nil {
		return ""
	}
	data, err := mapping.ToJSON()
	if err == nil {
		err = s.g.SaveInputMapping(data)
	}
	if err != nil {
		gaba.GetLogger().Error("unable to save the input mapping", "error", err)
		showAdvancedMessage(localize("input_mapping_save_failed", "Could not save the input mapping.\nCheck the logs for more info."), footerContinue())
		return ""
	}
	showAdvancedMessage(localize("input_mapping_saved", "Input mapping saved.\nGrout needs to restart to apply changes."), footerExit())
	return OutcomeExit
}

func (s *screens) resetInputMappingFlow() OutcomeKind {
	if err := s.g.ResetInputMapping(); err != nil {
		gaba.GetLogger().Error("unable to reset the input mapping", "error", err)
		showAdvancedMessage(localize("input_mapping_reset_failed", "Could not reset the input mapping.\nCheck the logs for more info."), footerContinue())
		return ""
	}
	showAdvancedMessage(localize("input_mapping_reset", "Input mapping reset.\nGrout needs to restart to apply changes."), footerExit())
	return OutcomeExit
}
