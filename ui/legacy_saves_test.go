package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/BurntSushi/toml"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type legacyStubs struct {
	asked  []int
	waits  []string
	accept bool
}

func stubLegacy(t *testing.T, games []engine.LegacyGame, err error, accept bool) *legacyStubs {
	t.Helper()
	st := &legacyStubs{accept: accept}
	previousGames, previousAsk, previousWait := legacyGames, askMigrate, waitForSync
	t.Cleanup(func() { legacyGames, askMigrate, waitForSync = previousGames, previousAsk, previousWait })
	legacyGames = func(*grout.Grout, context.Context) ([]engine.LegacyGame, error) { return games, err }
	askMigrate = func(count int) (bool, error) {
		st.asked = append(st.asked, count)
		return st.accept, nil
	}
	waitForSync = func(message string, _ gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		<-finished
		return false
	}
	return st
}

func legacy(ids ...int) []engine.LegacyGame {
	out := make([]engine.LegacyGame, len(ids))
	for i, id := range ids {
		out[i] = engine.LegacyGame{GameID: id, Game: "game"}
	}
	return out
}

func dismiss(t *testing.T, s *screens, ids ...int) {
	t.Helper()
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{LegacyPromptDismissed: &ids}); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyCheckNoGamesGoesToMenu(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubLegacy(t, nil, nil, true)
	out, err := s.legacyCheck(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeSkipped {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.asked) != 0 {
		t.Errorf("asked = %v", st.asked)
	}
	if want := []string{"Checking saves..."}; !slices.Equal(st.waits, want) {
		t.Errorf("waits = %v, want %v", st.waits, want)
	}
}

func TestLegacyCheckErrorGoesToMenu(t *testing.T) {
	cases := []struct {
		code grout.Code
		want OutcomeKind
	}{
		{grout.CodeServerUnreachable, OutcomeSkipped},
		{grout.CodeUnauthorized, OutcomeSignedOut},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		s.legacy = legacy(7)
		st := stubLegacy(t, nil, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}, true)
		out, err := s.legacyCheck(Outcome{})
		if err != nil || outcomeOf(out).Kind != c.want {
			t.Errorf("%s: outcome = %+v err = %v", c.code, out, err)
		}
		if len(st.asked) != 0 || s.legacy != nil {
			t.Errorf("%s: asked = %v legacy = %v", c.code, st.asked, s.legacy)
		}
	}
}

func TestLegacyCheckPromptsForNewGames(t *testing.T) {
	s := syncScreens(t, "dev-1")
	dismiss(t, s, 40)
	st := stubLegacy(t, legacy(303, 40), nil, true)
	out, err := s.legacyCheck(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeMigrate {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(st.asked, []int{2}) {
		t.Errorf("asked = %v", st.asked)
	}
	if got := s.g.Settings().LegacyPromptDismissed; !slices.Equal(got, []int{40}) {
		t.Errorf("dismissed = %v", got)
	}
}

func TestLegacyCheckNotNowStoresSet(t *testing.T) {
	s := syncScreens(t, "dev-1")
	dismiss(t, s, 40)
	stubLegacy(t, legacy(303, 40), nil, false)
	out, err := s.legacyCheck(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeSkipped {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := s.g.Settings().LegacyPromptDismissed; !slices.Equal(got, []int{40, 303}) {
		t.Errorf("dismissed = %v", got)
	}
	if len(s.legacy) != 2 {
		t.Errorf("legacy = %v", s.legacy)
	}
}

func TestLegacyCheckAllDismissedNoPrompt(t *testing.T) {
	s := syncScreens(t, "dev-1")
	dismiss(t, s, 40, 303)
	st := stubLegacy(t, legacy(303, 40), nil, true)
	out, err := s.legacyCheck(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeSkipped {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.asked) != 0 {
		t.Errorf("asked = %v", st.asked)
	}
	if len(s.legacy) != 2 {
		t.Errorf("legacy = %v", s.legacy)
	}
}

func TestLegacyPromptText(t *testing.T) {
	for _, c := range []struct {
		count int
		want  string
	}{
		{1, "1 game has a legacy RomM save.\nIt needs to be migrated before\nit can sync to this device."},
		{3, "3 games have legacy RomM saves.\nThey need to be migrated before\nthey can sync to this device."},
	} {
		got := legacyPrompt(c.count)
		if got != c.want {
			t.Errorf("legacyPrompt(%d) = %q, want %q", c.count, got, c.want)
		}
	}
	for _, line := range strings.Split(legacyPrompt(999), "\n") {
		if len(line) > 36 {
			t.Errorf("line %q is %d characters, wraps on the device", line, len(line))
		}
	}
}

func TestLegacyPromptStrings(t *testing.T) {
	var keys map[string]any
	if _, err := toml.DecodeFile("../resources/locales/active.en.toml", &keys); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]string{
		"legacy_prompt":     "{{.Count}} games have legacy RomM saves.\nThey need to be migrated before\nthey can sync to this device.",
		"legacy_prompt_one": "1 game has a legacy RomM save.\nIt needs to be migrated before\nit can sync to this device.",
	} {
		if got, _ := keys[key].(string); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
	for key, value := range map[string]string{
		"button_not_now":     "Not Now",
		"button_migrate":     "Migrate",
		"legacy_checking":    "Checking saves...",
		"legacy_migrating":   "Migrating saves...",
		"sync_menu_migrate":  "Migrate Old Saves",
		"save_sync_migrated": "Migrated",
	} {
		if got, _ := keys[key].(string); got != value {
			t.Errorf("%s = %q, want %q", key, got, value)
		}
	}
}

func TestSyncMenuMigrateRowOnlyWithLegacy(t *testing.T) {
	s := syncScreens(t, "dev-1")
	labels := func() []string {
		var out []string
		for _, e := range s.syncMenuEntries() {
			out = append(out, e.label)
		}
		return out
	}
	if want := []string{"Sync Now", "History"}; !slices.Equal(labels(), want) {
		t.Errorf("rows = %v, want %v", labels(), want)
	}
	s.legacy = legacy(5)
	if want := []string{"Migrate Old Saves", "Sync Now", "History"}; !slices.Equal(labels(), want) {
		t.Errorf("rows = %v, want %v", labels(), want)
	}
	if got := s.syncMenuEntries()[0].outcome; got != OutcomeMigrate {
		t.Errorf("migrate row outcome = %s", got)
	}
}

func TestMigrateRunPassesMigrate(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.legacy = legacy(5)
	st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{RunID: "r1", Lines: []engine.Line{pushLine(1)}}, nil
	}, false, false, nil)
	out, err := s.migrateSaves(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.options) != 1 {
		t.Fatalf("options = %+v", st.options)
	}
	o := st.options[0]
	if !o.Migrate || o.Source != history.SourceUI || o.Stop == nil || o.GameID != 0 {
		t.Errorf("options = %+v", o)
	}
	if want := []string{"Migrating saves..."}; !slices.Equal(st.waits, want) {
		t.Errorf("waits = %v, want %v", st.waits, want)
	}
	if s.legacy != nil {
		t.Errorf("legacy = %v", s.legacy)
	}
}

func TestMigrateRunFailureKeepsLegacy(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.legacy = legacy(5)
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{}, &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")}
	}, false, false, nil)
	out, err := s.migrateSaves(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(s.legacy) != 1 {
		t.Errorf("legacy = %v", s.legacy)
	}
}

func TestSummaryCountsMigrated(t *testing.T) {
	from := 414
	migrated := func(id int) engine.Line {
		l := engine.Line{GameID: id, Action: savesync.ActionDownload, Outcome: engine.OutcomeDone}
		l.MigratedFrom = &from
		return l
	}
	r := engine.Report{Lines: []engine.Line{migrated(1), migrated(2), pushLine(3)}}
	var items []string
	for _, m := range summarySections(r)[0].Metadata {
		items = append(items, m.Label+" "+m.Value)
	}
	if !slices.Contains(items, "Migrated 2") {
		t.Errorf("items = %v", items)
	}
	plain := engine.Report{Lines: []engine.Line{pushLine(3)}}
	for _, m := range summarySections(plain)[0].Metadata {
		if m.Label == "Migrated" {
			t.Errorf("migrated row without migrations: %+v", m)
		}
	}
}

func TestOpenSyncGoesThroughLegacyCheck(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
}

func TestMigrateRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeMigrate, ScreenMigrateSaves)
	step(t, tbl, stack, ScreenMigrateSaves, OutcomeBack, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeMigrate, ScreenMigrateSaves)
	step(t, tbl, stack, ScreenMigrateSaves, OutcomeResolve, ScreenResolveConflicts)
	step(t, tbl, stack, ScreenResolveConflicts, OutcomeBack, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)

	tbl, stack = newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSignedOut, ScreenSplash)

	for _, kind := range []OutcomeKind{OutcomeOpenRun, OutcomePickChannel, OutcomeSignedOut} {
		if routes()[ScreenMigrateSaves][kind] != routes()[ScreenSyncNow][kind] {
			t.Errorf("%s: migrate route differs from sync now", kind)
		}
	}
	if len(routes()[ScreenMigrateSaves]) != len(routes()[ScreenSyncNow]) {
		t.Errorf("migrate routes = %v", routes()[ScreenMigrateSaves])
	}
	if !isTransient(ScreenLegacyCheck) || !isTransient(ScreenMigrateSaves) {
		t.Errorf("legacy screens are not transient")
	}
}

func TestLegacyCheckStopsBackgroundRefresh(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubLegacy(t, nil, nil, true)
	s.background.start(s.ctx, func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	ran := false
	legacyGames = func(*grout.Grout, context.Context) ([]engine.LegacyGame, error) {
		ran = true
		if s.background.running() {
			t.Error("background refresh still running during the legacy check")
		}
		return nil, nil
	}
	if _, err := s.legacyCheck(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if !ran {
		t.Fatal("legacy check did not run")
	}
}
