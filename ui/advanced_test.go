package ui

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/firmware/host"
)

func selectableMuOS(t *testing.T) *firmware.Firmware {
	t.Helper()
	d, err := firmware.Load("muos")
	if err != nil {
		t.Fatal(err)
	}
	h := &host.Fake{Files: fstest.MapFS{"mnt/mmc/ROMS": &fstest.MapFile{Mode: fs.ModeDir | 0o755}}}
	fw, err := firmware.Resolve(d, h, firmware.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if !fw.RomStorageSelectable() {
		t.Fatal("muOS without the union should offer ROM Storage")
	}
	return fw
}

func labelsOf(rows []settingRow) []string {
	var labels []string
	for _, r := range rows {
		labels = append(labels, r.label)
	}
	return labels
}

func TestAdvancedRows(t *testing.T) {
	rows := advancedRows(selectableMuOS(t), true)
	want := []string{
		"Preload Artwork", "Rebuild Cache", "Download Timeout", "API Timeout", "Server Address",
		"Log Level", "Input Mapping", "ROM Storage", "Reset Input Mapping",
	}
	if got := labelsOf(rows); !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
	for _, key := range []settingKey{settingKeyPreloadArtwork, settingKeyRebuildCache, settingKeyServerAddress, settingKeyInputMapping, settingKeyResetInputMapping} {
		if !rowByKey(rows, key).leadsSomewhere() {
			t.Errorf("%s should lead somewhere", key)
		}
	}

	download := rowByKey(rows, settingKeyDownloadTimeout)
	var downloadNames []string
	var downloadValues []any
	for _, o := range download.options {
		downloadNames = append(downloadNames, o.DisplayName)
		downloadValues = append(downloadValues, o.Value)
	}
	wantNames := []string{"15 Minutes", "30 Minutes", "45 Minutes", "60 Minutes", "75 Minutes", "90 Minutes", "105 Minutes", "120 Minutes"}
	if !reflect.DeepEqual(downloadNames, wantNames) {
		t.Errorf("download names = %v", downloadNames)
	}
	for i, m := range []int{15, 30, 45, 60, 75, 90, 105, 120} {
		if downloadValues[i] != time.Duration(m)*time.Minute {
			t.Errorf("download value %d = %v", i, downloadValues[i])
		}
	}
	if download.def != 60*time.Minute {
		t.Errorf("download def = %v", download.def)
	}
	if download.get(config.Config{DownloadTimeout: config.DurationSeconds(30 * time.Minute)}) != 30*time.Minute {
		t.Error("download get")
	}
	if p := patchFor(rows, settingKeyDownloadTimeout, 45*time.Minute); p.DownloadTimeout == nil || *p.DownloadTimeout != 45*time.Minute {
		t.Error("download patch")
	}

	api := rowByKey(rows, settingKeyAPITimeout)
	var apiNames []string
	for i, s := range []int{15, 30, 45, 60, 75, 90, 120, 180, 240, 300} {
		if api.options[i].Value != time.Duration(s)*time.Second {
			t.Errorf("api value %d = %v", i, api.options[i].Value)
		}
		apiNames = append(apiNames, api.options[i].DisplayName)
	}
	wantAPI := []string{"15 Seconds", "30 Seconds", "45 Seconds", "60 Seconds", "75 Seconds", "90 Seconds", "120 Seconds", "180 Seconds", "240 Seconds", "300 Seconds"}
	if len(api.options) != len(wantAPI) || !reflect.DeepEqual(apiNames, wantAPI) {
		t.Errorf("api names = %v", apiNames)
	}
	if api.def != 30*time.Second {
		t.Errorf("api def = %v", api.def)
	}
	if api.get(config.Config{ApiTimeout: config.DurationSeconds(90 * time.Second)}) != 90*time.Second {
		t.Error("api get")
	}
	if p := patchFor(rows, settingKeyAPITimeout, 120*time.Second); p.APITimeout == nil || *p.APITimeout != 120*time.Second {
		t.Error("api patch")
	}

	level := rowByKey(rows, settingKeyLogLevel)
	if len(level.options) != 3 || level.options[0].DisplayName != "Debug" || level.options[1].DisplayName != "Info" || level.options[2].DisplayName != "Error" {
		t.Errorf("log level options = %+v", level.options)
	}
	if level.def != config.LogLevelError {
		t.Errorf("log level def = %v", level.def)
	}
	if p := patchFor(rows, settingKeyLogLevel, config.LogLevelDebug); p.LogLevel == nil || *p.LogLevel != config.LogLevelDebug {
		t.Error("log level patch")
	}
}

func TestAdvancedRomStorageRow(t *testing.T) {
	if r := rowByKey(advancedRows(loadFirmware(t, "nextui"), false), settingKeyRomStorage); r.key != "" {
		t.Error("ROM Storage shown where it is not selectable")
	}
	rows := advancedRows(selectableMuOS(t), false)
	storage := rowByKey(rows, settingKeyRomStorage)
	var names []string
	var values []any
	for _, o := range storage.options {
		names = append(names, o.DisplayName)
		values = append(values, o.Value)
	}
	if !reflect.DeepEqual(names, []string{"Auto", "SD1", "SD2", "USB"}) {
		t.Errorf("names = %v", names)
	}
	want := []any{config.RomStorageAuto, config.RomStorageSD1, config.RomStorageSD2, config.RomStorageUSB}
	if !reflect.DeepEqual(values, want) {
		t.Errorf("values = %v", values)
	}
	if storage.def != config.RomStorageAuto {
		t.Errorf("def = %v", storage.def)
	}
	if p := patchFor(rows, settingKeyRomStorage, config.RomStorageUSB); p.MuOSRomStorage == nil || *p.MuOSRomStorage != config.RomStorageUSB {
		t.Error("rom storage patch")
	}
}

func TestAdvancedResetRow(t *testing.T) {
	fw := loadFirmware(t, "nextui")
	if rowByKey(advancedRows(fw, false), settingKeyResetInputMapping).key != "" {
		t.Error("reset shown without a mapping")
	}
	if rowByKey(advancedRows(fw, true), settingKeyResetInputMapping).key == "" {
		t.Error("reset hidden with a mapping")
	}
}

type eventLog struct {
	mu     sync.Mutex
	events []string
}

func (l *eventLog) add(e string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.events = append(l.events, e)
}

func (l *eventLog) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.events...)
}

func TestAdvancedSavePausesRefresh(t *testing.T) {
	cases := []struct {
		name  string
		index int
		want  []string
	}{
		{"changed", 2, []string{"paused", "save", "scan"}},
		{"unchanged", 0, []string{"save"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := testScreens(t)
			log := &eventLog{}
			s.background.start(context.Background(), func(ctx context.Context) error {
				<-ctx.Done()
				log.add("paused")
				return nil
			})
			t.Cleanup(s.background.stopAndWait)

			previousSave := updateSettings
			updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
				log.add("save")
				cfg := g.Settings()
				if p.MuOSRomStorage != nil {
					cfg.MuOSRomStorage = *p.MuOSRomStorage
				}
				return cfg, nil
			}
			t.Cleanup(func() { updateSettings = previousSave })

			previousScan := scanRomStorage
			scanRomStorage = func(*screens) OutcomeKind { log.add("scan"); return "" }
			t.Cleanup(func() { scanRomStorage = previousScan })

			stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
				pick(items, settingKeyRomStorage, c.index)
				return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
			})

			out, err := s.runAdvanced(advancedRows(selectableMuOS(t), false))
			if err != nil {
				t.Fatal(err)
			}
			if o, _ := out.(Outcome); o.Kind != OutcomeBack {
				t.Errorf("outcome = %+v, want back", out)
			}
			if got := log.all(); !reflect.DeepEqual(got, c.want) {
				t.Errorf("events = %v, want %v", got, c.want)
			}
		})
	}
}

type shownMessage struct {
	text   string
	footer gaba.FooterHelpItem
}

func stubConfirm(t *testing.T) *[]shownMessage {
	t.Helper()
	shown := &[]shownMessage{}
	previous := showAdvancedMessage
	showAdvancedMessage = func(text string, footer gaba.FooterHelpItem) {
		*shown = append(*shown, shownMessage{text: text, footer: footer})
	}
	t.Cleanup(func() { showAdvancedMessage = previous })
	return shown
}

func isContinue(f gaba.FooterHelpItem) bool { return f.ButtonName == "A" && f.HelpText == "Continue" }
func isExit(f gaba.FooterHelpItem) bool     { return f.ButtonName == "A" && f.HelpText == "Exit" }

func TestRebuildCacheMessages(t *testing.T) {
	cases := []struct {
		scope cacheScope
		want  string
	}{
		{cacheScopeMetadata, "Metadata rebuilt."},
		{cacheScopeArtwork, "Artwork cleared."},
		{cacheScopeAll, "Metadata rebuilt and artwork cleared."},
	}
	for _, c := range cases {
		s := testScreens(t)
		shown := stubConfirm(t)
		s.finishRebuild(c.scope, nil)
		if len(*shown) != 1 || (*shown)[0].text != c.want || !isContinue((*shown)[0].footer) {
			t.Errorf("scope %d shown %+v, want %q with A Continue", c.scope, *shown, c.want)
		}
	}

	s := testScreens(t)
	shown := stubConfirm(t)
	s.finishRebuild(cacheScopeAll, &grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")})
	want := "Cache rebuild failed\nAccess forbidden!\nCheck your server permissions."
	if len(*shown) != 1 || (*shown)[0].text != want || !isContinue((*shown)[0].footer) {
		t.Errorf("failure shown %+v, want %q", *shown, want)
	}

	s = testScreens(t)
	shown = stubConfirm(t)
	s.finishPreload(grout.CoverSyncResult{}, &grout.Error{Code: grout.CodeBusy, Err: errors.New("busy")})
	if len(*shown) != 1 || (*shown)[0].text != "Grout is busy, try again." {
		t.Errorf("busy preload shown %+v", *shown)
	}
}

func TestPreloadMessage(t *testing.T) {
	cases := []struct {
		result grout.CoverSyncResult
		want   string
	}{
		{grout.CoverSyncResult{Fetched: 266}, "266 covers downloaded"},
		{grout.CoverSyncResult{Fetched: 0}, "0 covers downloaded"},
		{grout.CoverSyncResult{Fetched: 5, Skipped: 3}, "5 covers downloaded\n3 already cached"},
		{grout.CoverSyncResult{Fetched: 5, Skipped: 3, Failed: 1}, "5 covers downloaded\n3 already cached\n1 failed\nCheck the logs for more info."},
		{grout.CoverSyncResult{Fetched: 5, Failed: 2}, "5 covers downloaded\n2 failed\nCheck the logs for more info."},
	}
	for _, c := range cases {
		if got := preloadMessage(c.result); got != c.want {
			t.Errorf("%+v = %q, want %q", c.result, got, c.want)
		}
	}

	s := testScreens(t)
	shown := stubConfirm(t)
	s.finishPreload(grout.CoverSyncResult{Fetched: 2}, nil)
	if len(*shown) != 1 || (*shown)[0].text != "2 covers downloaded" || !isContinue((*shown)[0].footer) {
		t.Errorf("shown %+v", *shown)
	}
}

func stubCapture(t *testing.T, mapping *gaba.InputMapping) *[]gaba.InputCaptureOptions {
	t.Helper()
	calls := &[]gaba.InputCaptureOptions{}
	previous := captureInput
	captureInput = func(o gaba.InputCaptureOptions) *gaba.InputMapping {
		*calls = append(*calls, o)
		return mapping
	}
	t.Cleanup(func() { captureInput = previous })
	return calls
}

func blockInputMapping(t *testing.T, s *screens) {
	t.Helper()
	path := s.g.InputMappingPath()
	if err := os.MkdirAll(filepath.Join(path, "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestInputMappingFlow(t *testing.T) {
	t.Run("cancelled", func(t *testing.T) {
		s := testScreens(t)
		shown := stubConfirm(t)
		calls := stubCapture(t, nil)
		if got := s.inputMappingFlow(); got != "" {
			t.Errorf("outcome = %q, want back to the table", got)
		}
		if len(*calls) != 1 || len(*shown) != 0 || s.g.HasInputMapping() {
			t.Errorf("calls %d shown %+v mapped %v", len(*calls), *shown, s.g.HasInputMapping())
		}
		o := (*calls)[0]
		if o.Title != "Grout Input Mapping" || o.InstructionText != "Press and hold each button when prompted." ||
			o.ReleasedEarlyText != "Released too early!" || o.CompleteText != "Input Mapping Complete!" || o.RegisteredText != "Got it! You can let go" || o.HoldDuration != 500*time.Millisecond {
			t.Errorf("options = %+v", o)
		}
	})
	t.Run("saved", func(t *testing.T) {
		s := testScreens(t)
		shown := stubConfirm(t)
		stubCapture(t, &gaba.InputMapping{})
		if got := s.inputMappingFlow(); got != OutcomeExit {
			t.Errorf("outcome = %q, want exit", got)
		}
		if !s.g.HasInputMapping() {
			t.Error("mapping not saved")
		}
		want := "Input mapping saved.\nGrout needs to restart to apply changes."
		if len(*shown) != 1 || (*shown)[0].text != want || !isExit((*shown)[0].footer) {
			t.Errorf("shown %+v", *shown)
		}
	})
	t.Run("save failed", func(t *testing.T) {
		s := testScreens(t)
		blockInputMapping(t, s)
		shown := stubConfirm(t)
		stubCapture(t, &gaba.InputMapping{})
		if got := s.inputMappingFlow(); got != "" {
			t.Errorf("outcome = %q, want back to the table", got)
		}
		want := "Could not save the input mapping.\nCheck the logs for more info."
		if len(*shown) != 1 || (*shown)[0].text != want || !isContinue((*shown)[0].footer) {
			t.Errorf("shown %+v", *shown)
		}
	})
}

func TestResetInputMappingFlow(t *testing.T) {
	t.Run("reset", func(t *testing.T) {
		s := testScreens(t)
		if err := s.g.SaveInputMapping([]byte("{}")); err != nil {
			t.Fatal(err)
		}
		shown := stubConfirm(t)
		if got := s.resetInputMappingFlow(); got != OutcomeExit {
			t.Errorf("outcome = %q, want exit", got)
		}
		if s.g.HasInputMapping() {
			t.Error("mapping still present")
		}
		want := "Input mapping reset.\nGrout needs to restart to apply changes."
		if len(*shown) != 1 || (*shown)[0].text != want || !isExit((*shown)[0].footer) {
			t.Errorf("shown %+v", *shown)
		}
	})
	t.Run("failed", func(t *testing.T) {
		s := testScreens(t)
		blockInputMapping(t, s)
		shown := stubConfirm(t)
		if got := s.resetInputMappingFlow(); got != "" {
			t.Errorf("outcome = %q, want back to the table", got)
		}
		want := "Could not reset the input mapping.\nCheck the logs for more info."
		if len(*shown) != 1 || (*shown)[0].text != want || !isContinue((*shown)[0].footer) {
			t.Errorf("shown %+v", *shown)
		}
	})
}
