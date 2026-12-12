package ui

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func namedScreens(t *testing.T, name string) *screens {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{Hosts: []config.Host{{RootURI: "http://romm.test", Token: "tok", DeviceID: "dev-1", DeviceName: name}}}
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	g, err := grout.Open(context.Background(), grout.Options{
		DataDir:    dir,
		FirmwareID: "testfw",
		Env:        map[string]string{"GROUT_ROOT": t.TempDir()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	return &screens{ctx: context.Background(), g: g, refreshIcon: gaba.NewDynamicStatusBarIcon("")}
}

type renameStubs struct {
	prompts []string
	names   []string
}

func stubRename(t *testing.T, typed string, typedErr error, renameErr error) *renameStubs {
	t.Helper()
	st := &renameStubs{}
	previousAsk, previousRename := askDeviceName, runRename
	t.Cleanup(func() { askDeviceName, runRename = previousAsk, previousRename })
	askDeviceName = func(current string) (string, error) {
		st.prompts = append(st.prompts, current)
		return typed, typedErr
	}
	runRename = func(_ *screens, name string) processed[grout.DeviceInfo] {
		st.names = append(st.names, name)
		return processed[grout.DeviceInfo]{value: grout.DeviceInfo{DeviceID: "dev-1", Name: name}, err: renameErr, done: true}
	}
	return st
}

func TestSaveSyncRows(t *testing.T) {
	rows := saveSyncRows()
	if got, want := labelsOf(rows), []string{"Device Name", "Save Backups"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("labels = %v, want %v", got, want)
	}
	if !rowByKey(rows, settingKeyDeviceName).leadsSomewhere() {
		t.Error("Device Name should lead somewhere")
	}
}

func TestSaveBackupsRow(t *testing.T) {
	row := rowByKey(saveSyncRows(), settingKeySaveBackups)
	var names []string
	var values []any
	for _, o := range row.options {
		names = append(names, o.DisplayName)
		values = append(values, o.Value)
	}
	if want := []string{"5", "10", "15", "No Limit"}; !reflect.DeepEqual(names, want) {
		t.Errorf("names = %v, want %v", names, want)
	}
	if want := []any{5, 10, 15, config.SaveBackupsUnlimited}; !reflect.DeepEqual(values, want) {
		t.Errorf("values = %v, want %v", values, want)
	}
	if got := storedIndex(row, config.Config{SaveBackupLimit: config.SaveBackupsUnlimited}); got != 3 {
		t.Errorf("stored -1 selects %d, want 3", got)
	}
	if got := storedIndex(row, config.Config{}); got != 0 {
		t.Errorf("unset selects %d, want 0", got)
	}
	if got := storedIndex(row, config.Config{SaveBackupLimit: 10}); got != 1 {
		t.Errorf("stored 10 selects %d, want 1", got)
	}

	s := namedScreens(t, "Miyoo")
	var saved []grout.SettingsPatch
	previous := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		saved = append(saved, p)
		return g.Settings(), nil
	}
	t.Cleanup(func() { updateSettings = previous })
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeySaveBackups, 3)
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	out, err := s.saveSyncSettings(nil)
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(saved) != 1 || saved[0].SaveBackupLimit == nil || *saved[0].SaveBackupLimit != config.SaveBackupsUnlimited {
		t.Errorf("saved = %+v", saved)
	}
}

func TestDeviceNameRenames(t *testing.T) {
	s := namedScreens(t, "Miyoo")
	st := stubRename(t, "Den Handheld", nil, nil)
	calls := stubDrawTable(t,
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			pick(items, settingKeySaveBackups, 2)
			return &gaba.OptionsListResult{Items: items, Selected: 0, VisibleStartIndex: 0, Action: gaba.ListActionSelected}, nil
		},
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			return nil, gaba.ErrCancelled
		},
	)
	out, err := s.saveSyncSettings(nil)
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(st.prompts, []string{"Miyoo"}) {
		t.Errorf("prompts = %v, want the current name", st.prompts)
	}
	if !slices.Equal(st.names, []string{"Den Handheld"}) {
		t.Errorf("renames = %v", st.names)
	}
	if len(*calls) != 2 {
		t.Fatalf("draws = %d", len(*calls))
	}
	second := (*calls)[1]
	if got := selectedOf(second.items, settingKeySaveBackups); got != 2 {
		t.Errorf("save backups draft = %d, want 2", got)
	}
	if second.settings.InitialSelectedIndex != 0 {
		t.Errorf("cursor = %d, want the Device Name row", second.settings.InitialSelectedIndex)
	}
}

func TestDeviceNameEmptyIgnored(t *testing.T) {
	for _, typed := range []string{"", "  ", "Miyoo"} {
		s := namedScreens(t, "Miyoo")
		st := stubRename(t, typed, nil, nil)
		shown := stubConfirm(t)
		if got := s.deviceNameFlow(); got != "" {
			t.Errorf("%q outcome = %q", typed, got)
		}
		if len(st.names) != 0 || len(*shown) != 0 {
			t.Errorf("%q renames = %v shown = %+v", typed, st.names, *shown)
		}
	}

	s := namedScreens(t, "Miyoo")
	st := stubRename(t, "Den Handheld", gaba.ErrCancelled, nil)
	if got := s.deviceNameFlow(); got != "" || len(st.names) != 0 {
		t.Errorf("cancelled keyboard outcome = %q renames = %v", got, st.names)
	}
}

func TestDeviceNameFailures(t *testing.T) {
	s := namedScreens(t, "Miyoo")
	stubRename(t, "Den Handheld", nil, &grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")})
	shown := stubConfirm(t)
	if got := s.deviceNameFlow(); got != "" {
		t.Errorf("forbidden outcome = %q, want the screen kept", got)
	}
	want := "Access forbidden!\nCheck your server permissions."
	if len(*shown) != 1 || (*shown)[0].text != want || !isContinue((*shown)[0].footer) {
		t.Errorf("shown = %+v", *shown)
	}

	s = namedScreens(t, "Miyoo")
	stubRename(t, "Den Handheld", nil, &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")})
	shown = stubConfirm(t)
	if got := s.deviceNameFlow(); got != OutcomeSignedOut || len(*shown) != 0 {
		t.Errorf("unauthorized outcome = %q shown = %+v", got, *shown)
	}
}

func TestSaveSyncFooter(t *testing.T) {
	s := namedScreens(t, "Miyoo")
	calls := stubDrawTable(t, func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) { return nil, gaba.ErrCancelled })
	if _, err := s.saveSyncSettings(nil); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 1 {
		t.Fatalf("draws = %d", len(*calls))
	}
	if (*calls)[0].title != "Save Sync" {
		t.Errorf("title = %q", (*calls)[0].title)
	}
	want := []string{"B Cancel", icons.LeftRight + " Cycle", icons.Start + " Save"}
	if got := footerPairs((*calls)[0].settings.FooterHelpItems); !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
}

func TestSaveSyncRoutes(t *testing.T) {
	table := routes()
	if r := table[ScreenSettings][OutcomeOpenSaveSync]; r.next != ScreenSaveSyncSettings {
		t.Errorf("settings save sync routes to %d", r.next)
	}
	if r := table[ScreenSaveSyncSettings][OutcomeBack]; r.next != screenBack {
		t.Errorf("back routes to %d", r.next)
	}
	if r := table[ScreenSaveSyncSettings][OutcomeSignedOut]; r.next != ScreenSplash || !r.clear {
		t.Errorf("signed out routes to %+v", r)
	}
}
