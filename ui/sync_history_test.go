package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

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

func stubHistory(t *testing.T, run history.Run, pick func(gaba.ListOptions) (*gaba.ListResult, error)) *[]gaba.ListOptions {
	t.Helper()
	var lists []gaba.ListOptions
	previousRun, previousList, previousClock := syncHistoryRun, showList, clock
	t.Cleanup(func() {
		syncHistoryRun, showList, clock = previousRun, previousList, previousClock
	})
	clock = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }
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

type movesStub struct {
	limits   []int
	lists    []gaba.ListOptions
	messages []string
}

func stubMoves(t *testing.T, moves []history.Move, pick func(gaba.ListOptions) (*gaba.ListResult, error)) *movesStub {
	t.Helper()
	st := &movesStub{}
	previousMoves, previousList, previousMessage, previousClock := syncMoves, showList, showSyncMessage, clock
	t.Cleanup(func() {
		syncMoves, showList, showSyncMessage, clock = previousMoves, previousList, previousMessage, previousClock
	})
	clock = func() time.Time { return time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local) }
	syncMoves = func(_ *grout.Grout, _ context.Context, limit int) ([]history.Move, error) {
		st.limits = append(st.limits, limit)
		return moves, nil
	}
	showSyncMessage = func(m string) { st.messages = append(st.messages, m) }
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		st.lists = append(st.lists, o)
		return pick(o)
	}
	return st
}

func cancelList(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled }

func someMoves() []history.Move {
	return []history.Move{
		{At: time.Date(2026, 12, 21, 19, 12, 0, 0, time.Local).UTC(), GameID: 1, Game: "Tecmo Super Bowl", Direction: history.DirectionDownload},
		{At: time.Date(2026, 12, 20, 23, 56, 0, 0, time.Local), GameID: 2, Game: "Pokemon", Direction: history.DirectionMigrate},
		{At: time.Date(2025, 11, 2, 10, 0, 0, 0, time.Local), GameID: 1, Game: "Tecmo Super Bowl", Direction: history.DirectionUpload},
	}
}

func TestHistoryItemsGroupsByDay(t *testing.T) {
	items := historyItems(someMoves(), time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))
	want := []string{
		"Today", "\U000F0B7D Tecmo Super Bowl",
		"Yesterday", "\U000F063F Pokemon",
		"Nov 2, 2025", "\U000F0B7E Tecmo Super Bowl",
	}
	if got := itemTexts(items); !slices.Equal(got, want) {
		t.Fatalf("items = %q, want %q", got, want)
	}
	for i, item := range items {
		if header := i%2 == 0; item.Header != header || item.NotMultiSelectable != header {
			t.Errorf("item %d header = %v", i, item.Header)
		}
	}
}

func TestHistoryItemsDateOmitsThisYear(t *testing.T) {
	moves := []history.Move{
		{At: time.Date(2026, 3, 4, 8, 5, 0, 0, time.Local), Game: "A", Direction: history.DirectionUpload},
		{At: time.Date(2026, 3, 4, 7, 0, 0, 0, time.Local), Game: "B", Direction: history.DirectionUpload},
	}
	items := historyItems(moves, time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))
	want := []string{"Mar 4", "\U000F0B7E A", "\U000F0B7E B"}
	if got := itemTexts(items); !slices.Equal(got, want) {
		t.Fatalf("items = %q, want %q", got, want)
	}
}

func TestHistoryItemsRowShowsIconNameAndTime(t *testing.T) {
	row := historyItems(someMoves(), time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))[1]
	if !strings.HasPrefix(row.Text, "\U000F0B7D") || !strings.HasSuffix(row.Text, "Tecmo Super Bowl") {
		t.Errorf("text = %q", row.Text)
	}
	if row.Value != "19:12" {
		t.Errorf("value = %q", row.Value)
	}
}

func TestHistoryShowsNewestHundred(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, someMoves(), cancelList)
	if _, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.limits, []int{100}) {
		t.Errorf("limits = %v", st.limits)
	}
}

func TestHistoryEmptyShowsMessage(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, nil, cancelList)
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(st.messages, []string{"No sync history yet."}) || len(st.lists) != 0 {
		t.Errorf("messages = %v lists = %d", st.messages, len(st.lists))
	}
}

func TestHistoryBackReturns(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, someMoves(), cancelList)
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := footerPairs(st.lists[0].FooterHelpItems); !slices.Equal(got, []string{"B Back"}) {
		t.Errorf("footer = %v", got)
	}
}

func TestHistoryRowsAreReadOnly(t *testing.T) {
	s := syncScreens(t, "dev-1")
	calls := 0
	st := stubMoves(t, someMoves(), func(o gaba.ListOptions) (*gaba.ListResult, error) {
		calls++
		if calls > 1 {
			return nil, gaba.ErrCancelled
		}
		return &gaba.ListResult{Items: o.Items, Selected: []int{3}, VisiblePosition: 3, Action: gaba.ListActionSelected}, nil
	})
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.lists) != 2 || st.lists[1].SelectedIndex != 3 || len(st.limits) != 1 {
		t.Errorf("lists = %d limits = %v", len(st.lists), st.limits)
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
	lists := stubHistory(t, run, pickRow(1))
	out, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r9"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Uploaded", "Mario", "Wario",
		"Downloaded", "Zelda",
		"Conflicts", "Kirby",
		"Skipped", "x.gb",
		"Failed", "Metroid",
	}
	if len(*lists) != 1 {
		t.Fatalf("lists = %d", len(*lists))
	}
	items := (*lists)[0].Items
	if got := itemTexts(items); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
	headers := []int{0, 3, 5, 7, 9}
	for i, item := range items {
		header := slices.Contains(headers, i)
		if item.Header != header {
			t.Errorf("row %d %q: header = %v, want %v", i, item.Text, item.Header, header)
		}
		if _, isLine := item.Metadata.(engine.Line); isLine == header {
			t.Errorf("row %d %q: line metadata = %v", i, item.Text, isLine)
		}
	}
	if items[1].Value != shortReason(pushLine(2)) {
		t.Errorf("Mario value = %q, want %q", items[1].Value, shortReason(pushLine(2)))
	}
	if items[4].Value != shortReason(down) || items[4].Value == "" {
		t.Errorf("Zelda value = %q", items[4].Value)
	}
	got := outcomeOf(out)
	if got.Kind != OutcomeOpenLine || got.RunID != "r9" || got.Line == nil || got.Line.Game != "Mario" {
		t.Errorf("outcome = %+v", got)
	}
	if got := footerPairs((*lists)[0].FooterHelpItems); !slices.Equal(got, []string{"B Back", "A Select"}) {
		t.Errorf("footer = %v", got)
	}
}

func TestShortReasons(t *testing.T) {
	var keys map[string]any
	if _, err := toml.DecodeFile("../resources/locales/active.en.toml", &keys); err != nil {
		t.Fatal(err)
	}
	for _, r := range savesync.Reasons() {
		key := "sync_reason_short_" + strings.ReplaceAll(string(r), "-", "_")
		value, _ := keys[key].(string)
		if strings.TrimSpace(value) == "" {
			t.Errorf("%s: no short reason under %s", r, key)
			continue
		}
		if n := utf8.RuneCountInString(value); n > 16 {
			t.Errorf("%s: %q is %d runes", key, value, n)
		}
		if got := shortReason(engine.Line{Reason: r}); got != value {
			t.Errorf("%s: short reason = %q, want %q", r, got, value)
		}
	}
	id := 7
	if got := shortReason(engine.Line{Reason: savesync.ReasonPushEmptyChannel, MigratedFrom: &id}); got != "Migrated" {
		t.Errorf("migrated = %q", got)
	}
}

func TestFailedLinesShortReason(t *testing.T) {
	want := shortReason(engine.Line{Reason: savesync.ReasonFailed})
	push := engine.Line{GameID: 1, Action: savesync.ActionPush, Reason: savesync.ReasonPushLocalChanged, Outcome: engine.OutcomeFailed}
	if got := shortReason(push); got != want {
		t.Errorf("failed push = %q, want %q", got, want)
	}
	id := 7
	migrated := engine.Line{GameID: 2, Action: savesync.ActionPush, Reason: savesync.ReasonPushEmptyChannel, Outcome: engine.OutcomeFailed, MigratedFrom: &id}
	if got := shortReason(migrated); got != want {
		t.Errorf("failed migrated = %q, want %q", got, want)
	}
}

func TestRunTitleCounts(t *testing.T) {
	lines := []engine.Line{pushLine(1), upToDateLine(2), downloadLine(3), downloadLine(4), conflictLine(5)}
	if got := runCounts(lines, false); got != "1 uploaded, 2 downloaded, 1 in conflict" {
		t.Errorf("counts = %q", got)
	}
	if got := runCounts(lines, true); got != "1 uploaded, 2 downloaded, 1 in conflict · Stopped" {
		t.Errorf("stopped counts = %q", got)
	}
	failed := engine.Line{GameID: 9, Action: savesync.ActionPush, Outcome: engine.OutcomeFailed}
	if got := runCounts([]engine.Line{untrackedLine("/x.gb"), failed}, false); got != "1 skipped, 1 failed" {
		t.Errorf("skip counts = %q", got)
	}
	s := syncScreens(t, "dev-1")
	lists := stubHistory(t, history.Run{ID: "r1", Lines: lines}, pickRow(1))
	if _, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1"}); err != nil {
		t.Fatal(err)
	}
	if got := (*lists)[0].Title; got != "1 uploaded, 2 downloaded, 1 in conflict" {
		t.Errorf("title = %q", got)
	}
}

func downloadLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionDownload, Reason: savesync.ReasonDownloadServerAhead, Outcome: engine.OutcomeDone}
}

func stubRunFollowUps(t *testing.T, conflicts []grout.PendingConflict) *[]string {
	t.Helper()
	var messages []string
	previousConflicts, previousMessage := pendingConflicts, showSyncMessage
	t.Cleanup(func() { pendingConflicts, showSyncMessage = previousConflicts, previousMessage })
	pendingConflicts = func(*grout.Grout, context.Context) ([]grout.PendingConflict, error) { return conflicts, nil }
	showSyncMessage = func(m string) { messages = append(messages, m) }
	return &messages
}

func TestRunNoRowsShowsMessage(t *testing.T) {
	s := syncScreens(t, "dev-1")
	run := history.Run{ID: "r1", Lines: []engine.Line{upToDateLine(1), upToDateLine(2)}}
	messages := stubRunFollowUps(t, nil)
	lists := stubHistory(t, run, func(gaba.ListOptions) (*gaba.ListResult, error) {
		t.Error("list shown for a run with no rows")
		return nil, gaba.ErrCancelled
	})
	out, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1"})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(*messages, []string{"Everything is up to date."}) || len(*lists) != 0 {
		t.Errorf("messages = %q lists = %d", *messages, len(*lists))
	}

	run.Stopped = true
	stubHistory(t, run, func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled })
	messages = stubRunFollowUps(t, nil)
	if _, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*messages, []string{"Stopped before every game was checked."}) {
		t.Errorf("stopped messages = %q", *messages)
	}

	stubRunFollowUps(t, []grout.PendingConflict{{}})
	out, err = s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1", FromSync: true})
	if err != nil || outcomeOf(out).Kind != OutcomeResolve {
		t.Errorf("from sync outcome = %+v err = %v", out, err)
	}
}

func TestRunBackFromSyncRunsFollowUps(t *testing.T) {
	s := syncScreens(t, "dev-1")
	run := history.Run{ID: "r1", Lines: []engine.Line{pushLine(1), channelChoiceLine(4)}}
	stubRunFollowUps(t, nil)
	stubHistory(t, run, func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled })
	out, err := s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1", FromSync: true})
	if got := outcomeOf(out); err != nil || got.Kind != OutcomePickChannel || !slices.Equal(got.GameIDs, []int{4}) {
		t.Errorf("from sync outcome = %+v err = %v", got, err)
	}
	out, err = s.syncRun(Outcome{Kind: OutcomeOpenRun, RunID: "r1"})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("outcome = %+v err = %v", out, err)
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
	showSyncLine = func(l engine.Line, _ bool) (bool, error) { shown = append(shown, l); return false, nil }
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
	step(t, tbl, stack, ScreenSyncHistory, OutcomeBack, ScreenSyncMenu)

	for _, from := range []Screen{ScreenSyncNow} {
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
	if got, want := keys["sync_reason_skip_legacy_saves"], "RomM has legacy saves for this game. They need to be migrated before they can sync to this device."; got != want {
		t.Errorf("skip legacy sentence = %q, want %q", got, want)
	}
	failed := engine.Line{Game: "Mario", Action: savesync.ActionPush, Reason: savesync.ReasonPushLocalChanged, Outcome: engine.OutcomeFailed, Error: "disk full"}
	if got := lineSections(failed)[0].Description; strings.Contains(got, "uploaded") {
		t.Errorf("failed push says %q", got)
	}
}

func stubLine(t *testing.T, migrate bool) *[]bool {
	t.Helper()
	var offered []bool
	previous := showSyncLine
	showSyncLine = func(_ engine.Line, m bool) (bool, error) {
		offered = append(offered, m)
		return migrate && m, nil
	}
	t.Cleanup(func() { showSyncLine = previous })
	return &offered
}

func legacyLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionSkip, Reason: savesync.ReasonSkipLegacySaves, Outcome: engine.OutcomeSkipped}
}

func TestLineOffersMigrateOnlyForLegacy(t *testing.T) {
	s := syncScreens(t, "dev-1")
	offered := stubLine(t, false)
	from := 414
	migrated := legacyLine(3)
	migrated.MigratedFrom = &from
	untracked := legacyLine(0)
	cases := []struct {
		line engine.Line
		want bool
	}{
		{legacyLine(3), true},
		{migrated, false},
		{untracked, false},
		{pushLine(3), false},
	}
	for _, c := range cases {
		if got := canMigrate(c.line); got != c.want {
			t.Errorf("canMigrate(%+v) = %v, want %v", c.line, got, c.want)
		}
		*offered = nil
		l := c.line
		out, err := s.syncLine(Outcome{Kind: OutcomeOpenLine, Line: &l})
		if err != nil || outcomeOf(out).Kind != OutcomeBack {
			t.Fatalf("outcome = %+v err = %v", out, err)
		}
		if want := []bool{c.want}; !slices.Equal(*offered, want) {
			t.Errorf("line %+v offered = %v, want %v", c.line, *offered, want)
		}
	}
	if got, want := footerPairs(lineFooter(true)), []string{"B Back", "A Migrate"}; !slices.Equal(got, want) {
		t.Errorf("migrate footer = %v, want %v", got, want)
	}
	if got, want := footerPairs(lineFooter(false)), []string{"B Back"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
}

func TestLineMigrateOpensRun(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.legacy = legacy(3, 5)
	stubLine(t, true)
	from := 414
	st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{RunID: "r2", Lines: []engine.Line{{GameID: 3, Action: savesync.ActionDownload, Reason: savesync.ReasonDownloadFirstSync, Outcome: engine.OutcomeDone, MigratedFrom: &from}}}, nil
	}, false, nil)
	l := legacyLine(3)
	out, err := s.syncLine(Outcome{Kind: OutcomeOpenLine, Line: &l})
	if got := outcomeOf(out); err != nil || got.Kind != OutcomeOpenRun || got.RunID != "r2" || !got.FromSync {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.options) != 1 {
		t.Fatalf("options = %+v", st.options)
	}
	if o := st.options[0]; o.GameID != 3 || !o.Migrate || o.Source != history.SourceUI {
		t.Errorf("options = %+v", o)
	}
	if want := []string{"Migrating saves..."}; !slices.Equal(st.waits, want) {
		t.Errorf("waits = %v, want %v", st.waits, want)
	}
	if len(s.legacy) != 1 || s.legacy[0].GameID != 5 {
		t.Errorf("legacy = %v", s.legacy)
	}
}

func TestLineMigrateFailureReturnsBack(t *testing.T) {
	cases := []struct {
		code grout.Code
		want OutcomeKind
		msg  bool
	}{
		{grout.CodeServerUnreachable, OutcomeBack, true},
		{grout.CodeUnauthorized, OutcomeSignedOut, false},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		s.legacy = legacy(3, 5)
		stubLine(t, true)
		st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: c.code, Err: errors.New("boom")}
		}, false, nil)
		l := legacyLine(3)
		out, err := s.syncLine(Outcome{Kind: OutcomeOpenLine, Line: &l})
		if err != nil || outcomeOf(out).Kind != c.want {
			t.Fatalf("%s: outcome = %+v err = %v", c.code, out, err)
		}
		if got := len(st.messages) > 0; got != c.msg {
			t.Errorf("%s: messages = %v", c.code, st.messages)
		}
		if len(s.legacy) != 2 {
			t.Errorf("%s: legacy = %v", c.code, s.legacy)
		}
	}
}

func TestLineMigrateWithoutRowsOpensRun(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.legacy = legacy(3, 5)
	stubLine(t, true)
	from := 414
	st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{RunID: "r2", Lines: []engine.Line{{GameID: 3, Action: savesync.ActionNothing, Reason: savesync.ReasonNothingUpToDate, Outcome: engine.OutcomeDone, MigratedFrom: &from}}}, nil
	}, false, []grout.PendingConflict{{}})
	l := legacyLine(3)
	out, err := s.syncLine(Outcome{Kind: OutcomeOpenLine, Line: &l})
	if got := outcomeOf(out); err != nil || got.Kind != OutcomeOpenRun || got.RunID != "r2" || !got.FromSync {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.messages) != 0 {
		t.Errorf("messages = %v", st.messages)
	}
	if len(s.legacy) != 1 || s.legacy[0].GameID != 5 {
		t.Errorf("legacy = %v", s.legacy)
	}
}
