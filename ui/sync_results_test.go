package ui

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

func resultLine(id int, reason savesync.Reason, action savesync.Action, outcome engine.Outcome) resultRow {
	return resultRow{
		line: engine.Line{GameID: id, Game: "Game", Reason: reason, Action: action, Outcome: outcome},
		kept: choiceSkip,
	}
}

func skipped(id int, reason savesync.Reason) resultRow {
	return resultLine(id, reason, reason.Action(), engine.OutcomeSkipped)
}

func conflictResult(id int) resultRow {
	return resultLine(id, savesync.ReasonConflictBothChanged, savesync.ActionConflict, engine.OutcomeRecorded)
}

func uploaded(id int) resultRow {
	return resultLine(id, savesync.ReasonPushLocalChanged, savesync.ActionPush, engine.OutcomeDone)
}

func downloaded(id int) resultRow {
	return resultLine(id, savesync.ReasonDownloadServerAhead, savesync.ActionDownload, engine.OutcomeDone)
}

func migratedRow(r resultRow) resultRow {
	from := 414
	r.line.MigratedFrom = &from
	return r
}

func keptRow(r resultRow, c resultChoice) resultRow {
	r.kept = c
	return r
}

func TestGroupOf(t *testing.T) {
	cases := []struct {
		name string
		row  resultRow
		want resultGroup
	}{
		{"failed", resultLine(1, savesync.ReasonFailed, savesync.ActionSkip, engine.OutcomeFailed), groupFailed},
		{"failed conflict", resultLine(1, savesync.ReasonConflictMoved, savesync.ActionConflict, engine.OutcomeFailed), groupFailed},
		{"conflict", conflictResult(1), groupUnresolved},
		{"push that lost a race", resultLine(1, savesync.ReasonConflictMoved, savesync.ActionPush, engine.OutcomeRecorded), groupUnresolved},
		{"download that found a change", resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionDownload, engine.OutcomeRecorded), groupUnresolved},
		{"legacy", skipped(1, savesync.ReasonSkipLegacySaves), groupUnresolved},
		{"lost channel", skipped(1, savesync.ReasonNeedsChannelChoice), groupUnresolved},
		{"migrated", migratedRow(downloaded(1)), groupMigrated},
		{"migrated and adopted", migratedRow(resultLine(1, savesync.ReasonAdoptMatchesCurrent, savesync.ActionAdopt, engine.OutcomeRecorded)), groupMigrated},
		{"migrated into a conflict", migratedRow(conflictResult(1)), groupUnresolved},
		{"uploaded", uploaded(1), groupUploaded},
		{"downloaded", downloaded(1), groupDownloaded},
		{"kept local", resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionPush, engine.OutcomeDone), groupUploaded},
		{"kept remote", resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionDownload, engine.OutcomeDone), groupDownloaded},
		{"untracked", skipped(1, savesync.ReasonUntracked), groupSkipped},
		{"unsupported", skipped(1, savesync.ReasonUnsupported), groupSkipped},
		{"needs sigil choice", skipped(1, savesync.ReasonNeedsSigilChoice), groupSkipped},
		{"up to date", skipped(1, savesync.ReasonNothingUpToDate), groupHidden},
		{"no save", skipped(1, savesync.ReasonNothingNoSave), groupHidden},
		{"adopted", resultLine(1, savesync.ReasonAdoptMatchesCurrent, savesync.ActionAdopt, engine.OutcomeRecorded), groupHidden},
	}
	for _, c := range cases {
		if got := groupOf(c.row); got != c.want {
			t.Errorf("%s: group %v want %v", c.name, got, c.want)
		}
	}
}

func TestRowLabel(t *testing.T) {
	cases := []struct {
		name string
		row  resultRow
		want string
	}{
		{"both changed", conflictResult(1), "Conflict"},
		{"first sync", resultLine(1, savesync.ReasonConflictFirstSync, savesync.ActionConflict, engine.OutcomeRecorded), "Conflict"},
		{"moved", resultLine(1, savesync.ReasonConflictMoved, savesync.ActionPush, engine.OutcomeRecorded), "Conflict"},
		{"moved from older", resultLine(1, savesync.ReasonConflictMovedFromOlder, savesync.ActionConflict, engine.OutcomeRecorded), "Conflict"},
		{"hardcore", resultLine(1, savesync.ReasonConflictHardcoreDowngrade, savesync.ActionConflict, engine.OutcomeRecorded), "Hardcore Downgrade"},
		{"legacy", skipped(1, savesync.ReasonSkipLegacySaves), "Needs Migrating"},
		{"lost channel", skipped(1, savesync.ReasonNeedsChannelChoice), "Pick a Channel"},
		{"newer here", uploaded(1), "Newer Here"},
		{"new on server", resultLine(1, savesync.ReasonPushEmptyChannel, savesync.ActionPush, engine.OutcomeDone), "New on Server"},
		{"newer on server", downloaded(1), "Newer on Server"},
		{"download first sync", resultLine(1, savesync.ReasonDownloadFirstSync, savesync.ActionDownload, engine.OutcomeDone), "First Sync"},
		{"restored", resultLine(1, savesync.ReasonDownloadLocalMissing, savesync.ActionDownload, engine.OutcomeDone), "Restored"},
		{"kept remote", keptRow(resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionDownload, engine.OutcomeDone), choiceKeepRemote), "Kept Remote"},
		{"kept local", keptRow(resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionPush, engine.OutcomeDone), choiceKeepLocal), "Kept Local"},
		{"kept local into a conflict", keptRow(conflictResult(1), choiceKeepLocal), "Conflict"},
		{"migrated", migratedRow(downloaded(1)), "Migrated"},
		{"untracked", skipped(1, savesync.ReasonUntracked), "Not in RomM"},
		{"unsupported", skipped(1, savesync.ReasonUnsupported), "Unsupported"},
		{"needs sigil choice", skipped(1, savesync.ReasonNeedsSigilChoice), "Pick a Save"},
		{"failed", resultLine(1, savesync.ReasonFailed, savesync.ActionSkip, engine.OutcomeFailed), "Failed"},
	}
	for _, c := range cases {
		if got := rowLabel(c.row); got != c.want {
			t.Errorf("%s: label %q want %q", c.name, got, c.want)
		}
	}
}

func TestResultItemsOrderAndHeaders(t *testing.T) {
	rows := []resultRow{
		uploaded(1),
		conflictResult(2),
		skipped(3, savesync.ReasonNothingUpToDate),
		skipped(4, savesync.ReasonUntracked),
		downloaded(5),
	}
	var got []string
	for _, item := range resultItems(rows, nil) {
		if item.Item.Header {
			if len(item.Options) != 0 {
				t.Fatalf("header %q has options", item.Item.Text)
			}
			got = append(got, "# "+item.Item.Text)
			continue
		}
		row, ok := item.Item.Metadata.(resultRow)
		if !ok {
			t.Fatalf("metadata %T", item.Item.Metadata)
		}
		got = append(got, item.Item.Text+" "+rowLabel(row))
	}
	want := []string{
		"# Unresolved", "Game Conflict",
		"# Downloaded", "Game Newer on Server",
		"# Uploaded", "Game Newer Here",
		"# Skipped", "Game Not in RomM",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("items %v", got)
	}
}

func TestResultItemsFallBackToTheRomPath(t *testing.T) {
	r := skipped(0, savesync.ReasonUntracked)
	r.line.Game, r.line.RomPath = "", "GBA/Game.gba"
	if got := resultItems([]resultRow{r}, nil)[1].Item.Text; got != "GBA/Game.gba" {
		t.Fatalf("text %q", got)
	}
}

func TestNeedsYouChoices(t *testing.T) {
	channels := map[int][]engine.ChannelInfo{3: {{ID: "c1", Label: "default"}, {ID: "c2", Label: "speedrun"}}}
	cases := []struct {
		row  resultRow
		want []string
	}{
		{conflictResult(1), []string{"Skip", "Keep Local", "Keep Remote"}},
		{skipped(2, savesync.ReasonSkipLegacySaves), []string{"Skip", "Migrate"}},
		{skipped(3, savesync.ReasonNeedsChannelChoice), []string{"Skip", "default", "speedrun"}},
	}
	for _, c := range cases {
		item := resultItems([]resultRow{c.row}, channels)[1]
		if got := optionNames(item); !slices.Equal(got, c.want) || item.SelectedOption != 0 {
			t.Errorf("game %d: options %v selected %d", c.row.line.GameID, got, item.SelectedOption)
		}
	}
}

func TestOtherRowsShowLabelOnly(t *testing.T) {
	item := resultItems([]resultRow{uploaded(1)}, nil)[1]
	if got := optionNames(item); !slices.Equal(got, []string{"Newer Here"}) {
		t.Fatalf("options %v", got)
	}
}

func TestPickedChoicesSkipsSkip(t *testing.T) {
	channels := map[int][]engine.ChannelInfo{3: {{ID: "c1", Label: "default"}, {ID: "c2", Label: "speedrun"}}}
	items := resultItems([]resultRow{
		conflictResult(1),
		skipped(2, savesync.ReasonSkipLegacySaves),
		skipped(3, savesync.ReasonNeedsChannelChoice),
		uploaded(4),
	}, channels)
	items[1].SelectedOption = 2
	items[3].SelectedOption = 2
	got := pickedChoices(items)
	want := []pickedChoice{
		{gameID: 1, choice: choiceKeepRemote},
		{gameID: 3, choice: choiceChannel, channelID: "c2"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("picked %+v", got)
	}
}

func TestResultsFooter(t *testing.T) {
	failedRow := uploaded(4)
	failedRow.line.Outcome = engine.OutcomeFailed
	items := resultItems([]resultRow{conflictResult(1), uploaded(2), failedRow}, nil)
	help := func(selected int) []string {
		var out []string
		for _, f := range resultsFooter(items, selected) {
			out = append(out, f.HelpText)
		}
		return out
	}
	if got := help(1); !slices.Equal(got, []string{"Close", "Choose", "Details"}) {
		t.Fatalf("nothing picked %v", got)
	}
	if got := help(3); !slices.Equal(got, []string{"Close", "Details"}) {
		t.Fatalf("on failed %v", got)
	}
	if got := help(-1); !slices.Equal(got, []string{"Close"}) {
		t.Fatalf("no row %v", got)
	}
	items[1].SelectedOption = 1
	if got := help(5); !slices.Equal(got, []string{"Close", "Apply"}) {
		t.Fatalf("on uploaded %v", got)
	}
	if got := help(1); !slices.Equal(got, []string{"Close", "Choose", "Details", "Apply"}) {
		t.Fatalf("on needs you %v", got)
	}
}

type resultsPress func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error)

type resultsFakes struct {
	channels map[int][]engine.ChannelInfo
	listErr  map[int]error
	resolve  func(grout.ResolveOptions) (engine.Report, error)
	choose   func(grout.ChooseOptions) (engine.Report, error)
	presses  []resultsPress
}

type resultsStubs struct {
	titles   []string
	settings []gaba.OptionListSettings
	drawn    [][]gaba.ItemWithOptions
	resolves []grout.ResolveOptions
	chooses  []grout.ChooseOptions
	listed   []int
	failed   []string
}

func stubResults(t *testing.T, f resultsFakes) *resultsStubs {
	t.Helper()
	st := &resultsStubs{}
	previousDraw, previousResolve, previousChoose, previousChannels, previousFailed, previousList := drawResults, runResolve, chooseChannel, syncChannels, showRowMessage, showList
	t.Cleanup(func() {
		drawResults, runResolve, chooseChannel, syncChannels, showRowMessage, showList = previousDraw, previousResolve, previousChoose, previousChannels, previousFailed, previousList
	})
	drawResults = func(title string, o gaba.OptionListSettings, items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		st.titles = append(st.titles, title)
		st.settings = append(st.settings, o)
		st.drawn = append(st.drawn, slices.Clone(items))
		n := len(st.drawn) - 1
		if n >= len(f.presses) {
			return nil, gaba.ErrCancelled
		}
		return f.presses[n](slices.Clone(items))
	}
	runResolve = func(_ *grout.Grout, _ context.Context, o grout.ResolveOptions, _ func(library.Progress)) (engine.Report, error) {
		st.resolves = append(st.resolves, o)
		if f.resolve == nil {
			return engine.Report{}, nil
		}
		return f.resolve(o)
	}
	chooseChannel = func(_ *grout.Grout, _ context.Context, o grout.ChooseOptions) (engine.Report, error) {
		st.chooses = append(st.chooses, o)
		if f.choose == nil {
			return engine.Report{}, nil
		}
		return f.choose(o)
	}
	syncChannels = func(_ *grout.Grout, _ context.Context, ref grout.GameRef) ([]engine.ChannelInfo, error) {
		st.listed = append(st.listed, ref.ID)
		return f.channels[ref.ID], f.listErr[ref.ID]
	}
	showRowMessage = func(message string) { st.failed = append(st.failed, message) }
	showList = func(gaba.ListOptions) (*gaba.ListResult, error) {
		t.Errorf("a list was opened")
		return nil, gaba.ErrCancelled
	}
	return st
}

func rowAt(items []gaba.ItemWithOptions, gameID int) int {
	for i, item := range items {
		if row, ok := item.Item.Metadata.(resultRow); ok && row.line.GameID == gameID {
			return i
		}
	}
	return -1
}

func sectionOf(items []gaba.ItemWithOptions, gameID int) string {
	header := ""
	for _, item := range items {
		if item.Item.Header {
			header = item.Item.Text
		}
		if row, ok := item.Item.Metadata.(resultRow); ok && row.line.GameID == gameID {
			return header
		}
	}
	return ""
}

func shownChoice(items []gaba.ItemWithOptions, gameID int) string {
	i := rowAt(items, gameID)
	if i < 0 {
		return ""
	}
	return items[i].Options[items[i].SelectedOption].DisplayName
}

func pressB() resultsPress {
	return func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) { return nil, gaba.ErrCancelled }
}

func pressStart(picks map[int]string) resultsPress {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		for id, name := range picks {
			i := rowAt(items, id)
			for j, o := range items[i].Options {
				if o.DisplayName == name {
					items[i].SelectedOption = j
				}
			}
		}
		return &gaba.OptionsListResult{Items: items, Selected: 1, Action: gaba.ListActionConfirmed}, nil
	}
}

func pressA(gameID int) resultsPress {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Selected: rowAt(items, gameID), Action: gaba.ListActionSelected}, nil
	}
}

func named(l engine.Line, name string) engine.Line {
	l.Game = name
	return l
}

func keptRemoteLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionDownload, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeDone}
}

func TestApplyWithNothingPickedDoesNothing(t *testing.T) {
	s := syncScreens(t, "dev-1")
	sync := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{conflictLine(1), legacyLine(2)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{presses: []resultsPress{pressStart(nil), pressB()}})
	out, err := s.syncNow(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.resolves) != 0 || len(st.chooses) != 0 || len(sync.options) != 1 {
		t.Errorf("resolves %v chooses %v syncs %v", st.resolves, st.chooses, sync.options)
	}
	if len(st.drawn) != 2 || shownChoice(st.drawn[1], 1) != "Skip" || shownChoice(st.drawn[1], 2) != "Skip" {
		t.Fatalf("drawn %d", len(st.drawn))
	}
	if want := []string{"Syncing saves..."}; !slices.Equal(sync.waits, want) {
		t.Errorf("waits %v", sync.waits)
	}
}

func TestApplyRunsEveryChoiceOnce(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.legacy = legacy(2, 7)
	from := 414
	sync := stubSyncNow(t, func(o grout.SyncOptions) (engine.Report, error) {
		if o.GameID == 2 {
			return engine.Report{Lines: []engine.Line{{GameID: 2, Action: savesync.ActionDownload, Reason: savesync.ReasonDownloadFirstSync, Outcome: engine.OutcomeDone, MigratedFrom: &from}}}, nil
		}
		return engine.Report{Lines: []engine.Line{conflictLine(1), legacyLine(2), channelChoiceLine(3)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{
		channels: map[int][]engine.ChannelInfo{3: {{ID: "c1", Label: "default"}, {ID: "c2", Label: "speedrun"}}},
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{Lines: []engine.Line{keptRemoteLine(1)}}, nil
		},
		choose: func(grout.ChooseOptions) (engine.Report, error) {
			return engine.Report{Lines: []engine.Line{pushLine(3)}}, nil
		},
		presses: []resultsPress{pressStart(map[int]string{1: "Keep Remote", 2: "Migrate", 3: "speedrun"}), pressB()},
	})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if len(st.resolves) != 1 {
		t.Fatalf("resolves %+v", st.resolves)
	}
	want := []grout.ConflictChoice{{Ref: grout.GameRef{ID: 1}, Choice: engine.ChoiceKeepServer}}
	if r := st.resolves[0]; !reflect.DeepEqual(r.Choices, want) || r.Source != history.SourceUI {
		t.Errorf("resolve %+v", r)
	}
	if len(sync.options) != 2 {
		t.Fatalf("syncs %+v", sync.options)
	}
	if o := sync.options[1]; o.GameID != 2 || !o.Migrate || o.Source != history.SourceUI {
		t.Errorf("migrate %+v", o)
	}
	if len(st.chooses) != 1 || st.chooses[0] != (grout.ChooseOptions{Ref: grout.GameRef{ID: 3}, ChannelID: "c2", Source: history.SourceUI}) {
		t.Errorf("chooses %+v", st.chooses)
	}
	if want := []string{"Syncing saves...", "Loading channels...", "Applying..."}; !slices.Equal(sync.waits, want) {
		t.Errorf("waits %v", sync.waits)
	}
	if !slices.Equal(st.listed, []int{3}) {
		t.Errorf("channels listed for %v", st.listed)
	}
	if len(s.legacy) != 1 || s.legacy[0].GameID != 7 {
		t.Errorf("legacy %v", s.legacy)
	}
}

func TestApplyRedrawsInPlace(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{RunID: "r1", Lines: []engine.Line{pushLine(5), conflictLine(1)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{RunID: "r2", Lines: []engine.Line{keptRemoteLine(1)}}, nil
		},
		presses: []resultsPress{pressStart(map[int]string{1: "Keep Remote"}), pressB()},
	})
	out, err := s.syncNow(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.drawn) != 2 {
		t.Fatalf("drawn %d", len(st.drawn))
	}
	next := st.drawn[1]
	if sectionOf(next, 1) != "Downloaded" || shownChoice(next, 1) != "Kept Remote" {
		t.Errorf("row 1 under %q as %q", sectionOf(next, 1), shownChoice(next, 1))
	}
	if sectionOf(next, 5) != "Uploaded" {
		t.Errorf("row 5 under %q", sectionOf(next, 5))
	}
	if st.settings[1].InitialSelectedIndex != 1 || next[1].Item.Header {
		t.Errorf("cursor %d", st.settings[1].InitialSelectedIndex)
	}
	if st.titles[1] != "Sync Results" {
		t.Errorf("title %q", st.titles[1])
	}
}

func TestMigrateEndingInConflictReturnsToNeedsYou(t *testing.T) {
	s := syncScreens(t, "dev-1")
	from := 414
	stubSyncNow(t, func(o grout.SyncOptions) (engine.Report, error) {
		if o.GameID == 2 {
			l := conflictLine(2)
			l.MigratedFrom = &from
			return engine.Report{Lines: []engine.Line{l}}, nil
		}
		return engine.Report{Lines: []engine.Line{pushLine(5), legacyLine(2)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{presses: []resultsPress{pressStart(map[int]string{2: "Migrate"}), pressB()}})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if len(st.drawn) != 2 {
		t.Fatalf("drawn %d", len(st.drawn))
	}
	next := st.drawn[1]
	i := rowAt(next, 2)
	if sectionOf(next, 2) != "Unresolved" || i < 0 {
		t.Fatalf("row 2 under %q", sectionOf(next, 2))
	}
	if got := optionNames(next[i]); !slices.Equal(got, []string{"Skip", "Keep Local", "Keep Remote"}) || next[i].SelectedOption != 0 {
		t.Errorf("options %v selected %d", got, next[i].SelectedOption)
	}
	if st.settings[1].InitialSelectedIndex != i {
		t.Errorf("cursor %d want %d", st.settings[1].InitialSelectedIndex, i)
	}
}

func TestApplyFailureMovesRowToFailed(t *testing.T) {
	down := func() error { return &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")} }
	failedLine := conflictLine(1)
	failedLine.Outcome = engine.OutcomeFailed
	failedLine.Error = "boom"
	keptLocal := engine.Line{GameID: 1, Action: savesync.ActionPush, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeDone}
	all := map[int]string{1: "Keep Local", 2: "Keep Local", 3: "Migrate", 4: "speedrun"}
	cases := []struct {
		name    string
		picks   map[int]string
		resolve func(grout.ResolveOptions) (engine.Report, error)
		migrate func() (engine.Report, error)
		choose  func(grout.ChooseOptions) (engine.Report, error)
		want    map[int]string
	}{
		{name: "call error", picks: map[int]string{1: "Keep Local"},
			resolve: func(grout.ResolveOptions) (engine.Report, error) { return engine.Report{}, down() },
			want:    map[int]string{1: "Failed"}},
		{name: "failed line", picks: map[int]string{1: "Keep Local"},
			resolve: func(grout.ResolveOptions) (engine.Report, error) {
				return engine.Report{Lines: []engine.Line{failedLine}}, nil
			},
			want: map[int]string{1: "Failed"}},
		{name: "partial resolve", picks: map[int]string{1: "Keep Local", 2: "Keep Local"},
			resolve: func(grout.ResolveOptions) (engine.Report, error) {
				return engine.Report{Lines: []engine.Line{keptLocal}}, down()
			},
			want: map[int]string{1: "Uploaded", 2: "Failed"}},
		{name: "no line back", picks: all,
			want: map[int]string{1: "Failed", 2: "Failed", 3: "Failed", 4: "Failed"}},
		{name: "migrate and channel errors", picks: map[int]string{3: "Migrate", 4: "speedrun"},
			migrate: func() (engine.Report, error) { return engine.Report{}, down() },
			choose:  func(grout.ChooseOptions) (engine.Report, error) { return engine.Report{}, down() },
			want:    map[int]string{3: "Failed", 4: "Failed"}},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		s.legacy = legacy(3)
		sync := stubSyncNow(t, func(o grout.SyncOptions) (engine.Report, error) {
			if o.GameID == 3 {
				if c.migrate == nil {
					return engine.Report{}, nil
				}
				return c.migrate()
			}
			return engine.Report{Lines: []engine.Line{conflictLine(1), conflictLine(2), legacyLine(3), channelChoiceLine(4)}}, nil
		}, false)
		st := stubResults(t, resultsFakes{
			channels: map[int][]engine.ChannelInfo{4: {{ID: "c1", Label: "default"}, {ID: "c2", Label: "speedrun"}}},
			resolve:  c.resolve,
			choose:   c.choose,
			presses:  []resultsPress{pressStart(c.picks), pressB()},
		})
		out, err := s.syncNow(Outcome{})
		if err != nil || outcomeOf(out).Kind != OutcomeBack {
			t.Fatalf("%s: outcome = %+v err = %v", c.name, out, err)
		}
		if len(st.drawn) != 2 {
			t.Fatalf("%s: drawn %d", c.name, len(st.drawn))
		}
		for id, section := range c.want {
			if got := sectionOf(st.drawn[1], id); got != section {
				t.Errorf("%s: game %d under %q, want %q", c.name, id, got, section)
			}
			if section == "Failed" && shownChoice(st.drawn[1], id) != "Failed" {
				t.Errorf("%s: game %d shown as %q", c.name, id, shownChoice(st.drawn[1], id))
			}
		}
		if len(sync.messages) != 0 {
			t.Errorf("%s: messages %v", c.name, sync.messages)
		}
		if c.want[3] == "Failed" && len(s.legacy) != 1 {
			t.Errorf("%s: legacy %v", c.name, s.legacy)
		}
	}
}

func TestApplyUnauthorizedSignsOut(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{conflictLine(1)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}
		},
		presses: []resultsPress{pressStart(map[int]string{1: "Keep Local"})},
	})
	out, err := s.syncNow(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeSignedOut {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.drawn) != 1 {
		t.Errorf("drawn %d", len(st.drawn))
	}
}

func TestFailedRowShowsOneSentence(t *testing.T) {
	broken := named(engine.Line{GameID: 4, Action: savesync.ActionSkip, Reason: savesync.ReasonFailed, Outcome: engine.OutcomeFailed, Error: "read: input/output error"}, "Zelda")
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{broken, named(conflictLine(1), "Kirby")}}, nil
	}, false)
	st := stubResults(t, resultsFakes{
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")}
		},
		presses: []resultsPress{pressA(4), pressStart(map[int]string{1: "Keep Local"}), pressA(1), pressB()},
	})
	out, err := s.syncNow(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	want := []string{
		"Zelda\nSomething went wrong reading, sending or placing this save.",
		"Kirby\nCould not reach the server.",
	}
	if !slices.Equal(st.failed, want) {
		t.Errorf("failed %q", st.failed)
	}
	if len(st.drawn) != 4 {
		t.Errorf("drawn %d", len(st.drawn))
	}
	if i := rowAt(st.drawn[0], 4); st.drawn[0][i].Options[0].Type != gaba.OptionTypeClickable {
		t.Errorf("failed row is not clickable")
	}
}

func TestOtherRowsIgnoreA(t *testing.T) {
	s := syncScreens(t, "dev-1")
	sync := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{pushLine(1), conflictLine(2)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{presses: []resultsPress{pressA(1), pressActionOn(1), pressB()}})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if len(st.drawn) != 3 || len(st.failed) != 0 || len(sync.messages) != 0 {
		t.Errorf("drawn %d failed %v messages %v", len(st.drawn), st.failed, sync.messages)
	}
	if i := rowAt(st.drawn[0], 1); st.drawn[0][i].Options[0].Type == gaba.OptionTypeClickable {
		t.Errorf("uploaded row is clickable")
	}
	if st.settings[1].InitialSelectedIndex != rowAt(st.drawn[0], 1) {
		t.Errorf("cursor moved to %d", st.settings[1].InitialSelectedIndex)
	}
}

func TestFailedRowSentenceFollowsItsCause(t *testing.T) {
	busy := named(engine.Line{GameID: 4, Action: savesync.ActionSkip, Reason: savesync.ReasonFailed, Outcome: engine.OutcomeFailed,
		Error: "the game is downloading", Err: &grout.Error{Code: grout.CodeBusy, Err: errors.New("the game is downloading")}}, "Zelda")
	down := named(engine.Line{GameID: 5, Action: savesync.ActionPush, Reason: savesync.ReasonPushLocalChanged, Outcome: engine.OutcomeFailed,
		Error: "dial", Err: &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("dial")}}, "Kirby")
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{busy, down}}, nil
	}, false)
	st := stubResults(t, resultsFakes{presses: []resultsPress{pressA(4), pressA(5), pressB()}})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	want := []string{"Zelda\nGrout is busy, try again.", "Kirby\nCould not reach the server."}
	if !slices.Equal(st.failed, want) {
		t.Errorf("failed %q", st.failed)
	}
}

func TestLostChannelRowWithoutChannels(t *testing.T) {
	down := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")}
	keptLocal := engine.Line{GameID: 1, Action: savesync.ActionPush, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeDone}
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{channelChoiceLine(4), conflictLine(1)}}, nil
	}, false)
	st := stubResults(t, resultsFakes{
		listErr: map[int]error{4: down},
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{Lines: []engine.Line{keptLocal}}, nil
		},
		presses: []resultsPress{pressStart(map[int]string{1: "Keep Local"}), pressB()},
	})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	first := st.drawn[0]
	var help []string
	for _, f := range resultsFooter(first, rowAt(first, 4)) {
		help = append(help, f.HelpText)
	}
	if !slices.Equal(help, []string{"Close", "Details"}) {
		t.Errorf("footer %v", help)
	}
	if !slices.Equal(st.listed, []int{4, 4}) {
		t.Errorf("listed %v", st.listed)
	}
}

func TestChannelsLoadBehindAProgress(t *testing.T) {
	s := syncScreens(t, "dev-1")
	sync := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{channelChoiceLine(4)}}, nil
	}, false)
	stubResults(t, resultsFakes{
		channels: map[int][]engine.ChannelInfo{4: {{ID: "c1", Label: "default"}, {ID: "c2", Label: "speedrun"}}},
		presses:  []resultsPress{pressB()},
	})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sync.waits, []string{"Syncing saves...", "Loading channels..."}) {
		t.Errorf("waits %q", sync.waits)
	}
}

func TestNoChannelRowsSkipTheChannelProgress(t *testing.T) {
	s := syncScreens(t, "dev-1")
	sync := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{conflictLine(1)}}, nil
	}, false)
	stubResults(t, resultsFakes{presses: []resultsPress{pressB()}})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(sync.waits, []string{"Syncing saves..."}) {
		t.Errorf("waits %q", sync.waits)
	}
}

func TestApplyRacingAServerMoveReturnsQuietly(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{named(conflictLine(1), "Kirby"), named(conflictLine(2), "Zelda")}}, nil
	}, false)
	keptLocal := engine.Line{GameID: 2, Game: "Zelda", Action: savesync.ActionPush, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeDone}
	st := stubResults(t, resultsFakes{
		resolve: func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{Lines: []engine.Line{named(conflictLine(1), "Kirby"), keptLocal}}, nil
		},
		presses: []resultsPress{pressStart(map[int]string{1: "Keep Local", 2: "Keep Local"}), pressB()},
	})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if len(st.failed) != 0 {
		t.Errorf("messages %q", st.failed)
	}
	if next := st.drawn[1]; sectionOf(next, 1) != "Unresolved" || shownChoice(next, 1) != "Skip" {
		t.Errorf("row 1 under %q as %q", sectionOf(next, 1), shownChoice(next, 1))
	}
}

func pressActionOn(gameID int) resultsPress {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Selected: rowAt(items, gameID), Action: gaba.ListActionTriggered}, nil
	}
}

func TestUnresolvedDetail(t *testing.T) {
	cases := []struct {
		reason savesync.Reason
		action savesync.Action
		want   string
	}{
		{savesync.ReasonConflictBothChanged, savesync.ActionConflict, "Changed here and on another device."},
		{savesync.ReasonConflictFirstSync, savesync.ActionConflict, "First sync, and this save differs from the server's."},
		{savesync.ReasonConflictHardcoreDowngrade, savesync.ActionConflict, "The server's save is hardcore and this one is not."},
		{savesync.ReasonConflictMoved, savesync.ActionConflict, "Another device saved first."},
		{savesync.ReasonConflictMovedFromOlder, savesync.ActionConflict, "Another device saved first."},
		{savesync.ReasonSkipLegacySaves, savesync.ActionSkip, "RomM has legacy saves to migrate."},
		{savesync.ReasonNeedsChannelChoice, savesync.ActionSkip, "The channel this game used is gone."},
	}
	for _, c := range cases {
		if got := unresolvedDetail(engine.Line{Reason: c.reason, Action: c.action}); got != c.want {
			t.Errorf("%s = %q want %q", c.reason, got, c.want)
		}
	}
}

func TestAOnUnresolvedRowShowsDetail(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{named(conflictLine(1), "Kirby"), named(pushLine(5), "Zelda")}}, nil
	}, false)
	st := stubResults(t, resultsFakes{presses: []resultsPress{pressActionOn(1), pressActionOn(5), pressB()}})
	if _, err := s.syncNow(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Kirby\nChanged here and on another device."}; !slices.Equal(st.failed, want) {
		t.Errorf("details %q", st.failed)
	}
	if o := st.settings[0]; o.ActionButton != icons.VirtualButtonA || o.ListPickerButton == icons.VirtualButtonA {
		t.Errorf("buttons action %v picker %v", o.ActionButton, o.ListPickerButton)
	}
	if len(st.drawn) != 3 || st.settings[1].InitialSelectedIndex != rowAt(st.drawn[0], 1) {
		t.Errorf("drawn %d cursor %d", len(st.drawn), st.settings[1].InitialSelectedIndex)
	}
}
