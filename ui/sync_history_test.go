package ui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/BurntSushi/toml"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

func TestEveryReasonHasSentence(t *testing.T) {
	var keys map[string]any
	if _, err := toml.DecodeFile("../resources/locales/active.en.toml", &keys); err != nil {
		t.Fatal(err)
	}
	for _, r := range savesync.Reasons() {
		key := "sync_reason_" + strings.ReplaceAll(string(r), "-", "_")
		value, _ := keys[key].(string)
		if strings.TrimSpace(value) == "" {
			t.Errorf("%s: no sentence under %s", r, key)
			continue
		}
		if got := reasonSentence(r); got != value {
			t.Errorf("%s: sentence = %q, want %q", r, got, value)
		}
	}
}

func stubHistory(t *testing.T, runs []grout.SyncRunSummary, run history.Run, pick func(gaba.ListOptions) (*gaba.ListResult, error)) *[]gaba.ListOptions {
	t.Helper()
	var lists []gaba.ListOptions
	previousHistory, previousRun, previousList, previousClock := syncHistory, syncHistoryRun, showList, clock
	t.Cleanup(func() {
		syncHistory, syncHistoryRun, showList, clock = previousHistory, previousRun, previousList, previousClock
	})
	clock = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }
	syncHistory = func(*grout.Grout, context.Context) ([]grout.SyncRunSummary, error) { return runs, nil }
	syncHistoryRun = func(_ *grout.Grout, _ context.Context, id string) (history.Run, error) {
		if id != run.ID {
			t.Errorf("run id = %q, want %q", id, run.ID)
		}
		return run, nil
	}
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		lists = append(lists, o)
		return pick(o)
	}
	return &lists
}

func itemTexts(items []gaba.MenuItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Text
	}
	return out
}

func TestHistoryRows(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	runs := []grout.SyncRunSummary{
		{ID: "r3", Source: history.SourceUI, Started: now.Add(-5 * time.Minute), Counts: map[grout.SyncGroup]int{grout.SyncGroupUploaded: 2, grout.SyncGroupConflict: 1, grout.SyncGroupUpToDate: 4}},
		{ID: "r2", Source: history.SourceCLI, Started: now.Add(-3 * time.Hour), Counts: map[grout.SyncGroup]int{grout.SyncGroupDownloaded: 1, grout.SyncGroupFailed: 0}},
		{ID: "r1", Source: history.SourceLaunch, Started: now.Add(-2 * 24 * time.Hour), Counts: map[grout.SyncGroup]int{grout.SyncGroupSkipped: 3, grout.SyncGroupFailed: 1}},
	}
	s := syncScreens(t, "dev-1")
	lists := stubHistory(t, runs, history.Run{ID: "r2"}, pickRow(1))
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(out); got.Kind != OutcomeOpenRun || got.RunID != "r2" {
		t.Errorf("outcome = %+v", got)
	}
	want := []string{
		"5 minutes ago · App · Uploaded 2, Conflicts 1, Up to date 4",
		"3 hours ago · CLI · Downloaded 1",
		"2 days ago · Launch · Skipped 3, Failed 1",
	}
	if got := itemTexts((*lists)[0].Items); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	if got := footerPairs((*lists)[0].FooterHelpItems); !slices.Equal(got, []string{"B Back", "A Select"}) {
		t.Errorf("footer = %v", got)
	}

	lists = stubHistory(t, nil, history.Run{}, func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled })
	out, err = s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("empty outcome = %+v err = %v", out, err)
	}
	if len(*lists) != 1 || len((*lists)[0].Items) != 0 || (*lists)[0].EmptyMessage != "No syncs yet." {
		t.Errorf("empty list = %+v", *lists)
	}
}

func TestRunGroups(t *testing.T) {
	failed := engine.Line{GameID: 8, Game: "Metroid", Action: savesync.ActionPush, Reason: savesync.ReasonPushLocalChanged, Outcome: engine.OutcomeFailed, Error: "boom"}
	down := engine.Line{GameID: 6, Game: "Zelda", Action: savesync.ActionDownload, Reason: savesync.ReasonDownloadServerAhead, Outcome: engine.OutcomeDone}
	named := func(l engine.Line, name string) engine.Line { l.Game = name; return l }
	run := history.Run{ID: "r9", Source: history.SourceUI, Lines: []engine.Line{
		named(upToDateLine(1), "Tetris"),
		named(pushLine(2), "Mario"),
		failed,
		named(conflictLine(3), "Kirby"),
		named(pushLine(4), "Wario"),
		untrackedLine("/roms/gb/x.gb"),
		down,
	}}
	s := syncScreens(t, "dev-1")
	picks := []int{0, 2}
	lists := stubHistory(t, nil, run, func(o gaba.ListOptions) (*gaba.ListResult, error) {
		i := picks[0]
		picks = picks[1:]
		return &gaba.ListResult{Items: o.Items, Selected: []int{i}, Action: gaba.ListActionSelected}, nil
	})
	out, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r9"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Uploaded (2)", "Mario", "Wario",
		"Downloaded (1)", "Zelda",
		"Conflicts (1)", "Kirby",
		"Skipped (1)", "x.gb",
		"Failed (1)", "Metroid",
		"Up to date (1)", "Tetris",
	}
	if len(*lists) != 2 {
		t.Fatalf("lists = %d, want the header pick to show the list again", len(*lists))
	}
	if got := itemTexts((*lists)[0].Items); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	for i, item := range (*lists)[0].Items {
		header := strings.HasSuffix(item.Text, ")")
		if _, isLine := item.Metadata.(engine.Line); isLine == header {
			t.Errorf("row %d %q: header = %v, line metadata = %v", i, item.Text, header, isLine)
		}
	}
	if (*lists)[0].SelectedIndex != 1 {
		t.Errorf("first selected = %d, want the first game", (*lists)[0].SelectedIndex)
	}
	if (*lists)[1].SelectedIndex != 0 {
		t.Errorf("after header pick selected = %d, want 0", (*lists)[1].SelectedIndex)
	}
	got := outcomeOf(out)
	if got.Kind != OutcomeOpenLine || got.Line == nil || got.Line.Game != "Wario" {
		t.Errorf("outcome = %+v", got)
	}
	if got := footerPairs((*lists)[0].FooterHelpItems); !slices.Equal(got, []string{"B Back", "A Select"}) {
		t.Errorf("footer = %v", got)
	}
}

func TestLineRowsOnlyWhenSet(t *testing.T) {
	snap := 42
	l := engine.Line{
		Game:         "Mario",
		Action:       savesync.ActionPush,
		Reason:       savesync.ReasonPushLocalChanged,
		Outcome:      engine.OutcomeDone,
		SavePath:     "/saves/gb/mario.sav",
		ChannelID:    "c1",
		ChannelLabel: "Main",
		Snapshot:     &snap,
	}
	sections := lineSections(l)
	if len(sections) != 2 {
		t.Fatalf("sections = %+v", sections)
	}
	if sections[0].Description != reasonSentence(savesync.ReasonPushLocalChanged) || sections[0].Description == "" {
		t.Errorf("reason = %q", sections[0].Description)
	}
	var rows []string
	for _, m := range sections[1].Metadata {
		rows = append(rows, m.Label+": "+m.Value)
	}
	if want := []string{"Save path: /saves/gb/mario.sav", "Channel: Main", "Snapshot: 42"}; !slices.Equal(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}

	l.Emulator, l.Format, l.Backup, l.Error = "gpSP", romm.FormatNative, "/backups/mario.sav", "disk full"
	rows = nil
	for _, m := range lineSections(l)[1].Metadata {
		rows = append(rows, m.Label)
	}
	if want := []string{"Save path", "Channel", "Emulator", "Format", "Snapshot", "Backup", "Error"}; !slices.Equal(rows, want) {
		t.Errorf("full rows = %q, want %q", rows, want)
	}
}

func TestSyncLineScreen(t *testing.T) {
	s := syncScreens(t, "dev-1")
	var shown []engine.Line
	previous := showSyncLine
	showSyncLine = func(l engine.Line) error { shown = append(shown, l); return nil }
	t.Cleanup(func() { showSyncLine = previous })
	l := pushLine(3)
	out, err := s.syncLine(Outcome{Kind: OutcomeOpenLine, Line: &l})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(shown) != 1 || shown[0].GameID != 3 {
		t.Errorf("outcome = %+v err = %v shown = %+v", out, err, shown)
	}
	out, err = s.syncLine(Outcome{Kind: OutcomeOpenLine})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(shown) != 1 {
		t.Errorf("nil line outcome = %+v err = %v shown = %d", out, err, len(shown))
	}
}

func TestHistoryRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeOpenHistory, ScreenSyncHistory)
	step(t, tbl, stack, ScreenSyncHistory, OutcomeOpenRun, ScreenSyncRun)
	step(t, tbl, stack, ScreenSyncRun, OutcomeOpenLine, ScreenSyncLine)
	step(t, tbl, stack, ScreenSyncLine, OutcomeBack, ScreenSyncRun)
	step(t, tbl, stack, ScreenSyncRun, OutcomeBack, ScreenSyncHistory)
	step(t, tbl, stack, ScreenSyncHistory, OutcomeBack, ScreenSyncMenu)

	for _, from := range []Screen{ScreenSyncNow, ScreenResolveConflicts, ScreenChannelPicker} {
		tbl, stack := newTable(), router.NewStack()
		step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
		step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
		step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
		step(t, tbl, stack, ScreenSyncMenu, OutcomeSyncNow, ScreenSyncNow)
		if from != ScreenSyncNow {
			kind := OutcomeResolve
			if from == ScreenChannelPicker {
				kind = OutcomePickChannel
			}
			step(t, tbl, stack, ScreenSyncNow, kind, from)
		}
		step(t, tbl, stack, from, OutcomeOpenRun, ScreenSyncRun)
		step(t, tbl, stack, ScreenSyncRun, OutcomeBack, ScreenSyncMenu)
	}

	for _, from := range []Screen{ScreenSyncHistory, ScreenSyncRun} {
		if next, _ := newTable().transition(from, Outcome{Kind: OutcomeSignedOut}, router.NewStack()); next != ScreenSplash {
			t.Errorf("%d signed out = %d", from, next)
		}
	}
}

func TestReasonSentencesExplainCause(t *testing.T) {
	var keys map[string]any
	if _, err := toml.DecodeFile("../resources/locales/active.en.toml", &keys); err != nil {
		t.Fatal(err)
	}
	for key, v := range keys {
		value, _ := v.(string)
		if !strings.HasPrefix(key, "sync_reason_") {
			continue
		}
		for _, claim := range []string{"was uploaded", "was downloaded", "was skipped", "Choose", "Pick"} {
			if strings.Contains(value, claim) {
				t.Errorf("%s = %q claims %q", key, value, claim)
			}
		}
	}
	failed := engine.Line{Game: "Mario", Action: savesync.ActionPush, Reason: savesync.ReasonPushLocalChanged, Outcome: engine.OutcomeFailed, Error: "disk full"}
	if got := lineSections(failed)[0].Description; strings.Contains(got, "uploaded") {
		t.Errorf("failed push says %q", got)
	}
}

func TestStoppedRunsMarked(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	started := now.Add(-5 * time.Minute)
	counts := map[grout.SyncGroup]int{grout.SyncGroupUploaded: 1}
	if got := historyRow(grout.SyncRunSummary{Source: history.SourceUI, Started: started, Stopped: true, Counts: counts}, now); got != "5 minutes ago · App · Uploaded 1 · Stopped" {
		t.Errorf("row = %q", got)
	}
	if got := historyRow(grout.SyncRunSummary{Source: history.SourceUI, Started: started, Stopped: true}, now); got != "5 minutes ago · App · Stopped" {
		t.Errorf("bare row = %q", got)
	}
	if got := historyRow(grout.SyncRunSummary{Source: history.SourceUI, Started: started, Counts: counts}, now); got != "5 minutes ago · App · Uploaded 1" {
		t.Errorf("finished row = %q", got)
	}
	if got := runTitle(history.Run{Source: history.SourceCLI, Started: started, Stopped: true}, now); got != "5 minutes ago · CLI · Stopped" {
		t.Errorf("title = %q", got)
	}
	if got := runTitle(history.Run{Source: history.SourceCLI, Started: started}, now); got != "5 minutes ago · CLI" {
		t.Errorf("finished title = %q", got)
	}
}
