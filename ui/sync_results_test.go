package ui

import (
	"reflect"
	"slices"
	"testing"

	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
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
		{"conflict", conflictResult(1), groupNeedsYou},
		{"push that lost a race", resultLine(1, savesync.ReasonConflictMoved, savesync.ActionPush, engine.OutcomeRecorded), groupNeedsYou},
		{"download that found a change", resultLine(1, savesync.ReasonConflictBothChanged, savesync.ActionDownload, engine.OutcomeRecorded), groupNeedsYou},
		{"legacy", skipped(1, savesync.ReasonSkipLegacySaves), groupNeedsYou},
		{"lost channel", skipped(1, savesync.ReasonNeedsChannelChoice), groupNeedsYou},
		{"migrated", migratedRow(downloaded(1)), groupMigrated},
		{"migrated and adopted", migratedRow(resultLine(1, savesync.ReasonAdoptMatchesCurrent, savesync.ActionAdopt, engine.OutcomeRecorded)), groupMigrated},
		{"migrated into a conflict", migratedRow(conflictResult(1)), groupNeedsYou},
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
		"# Needs You", "Game Conflict",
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
	items := resultItems([]resultRow{conflictResult(1), uploaded(2)}, nil)
	help := func(selected int) []string {
		var out []string
		for _, f := range resultsFooter(items, selected) {
			out = append(out, f.HelpText)
		}
		return out
	}
	if got := help(1); !slices.Equal(got, []string{"Close", "Choose"}) {
		t.Fatalf("nothing picked %v", got)
	}
	if got := help(-1); !slices.Equal(got, []string{"Close"}) {
		t.Fatalf("no row %v", got)
	}
	items[1].SelectedOption = 1
	if got := help(3); !slices.Equal(got, []string{"Close", "Apply"}) {
		t.Fatalf("on uploaded %v", got)
	}
	if got := help(1); !slices.Equal(got, []string{"Close", "Choose", "Apply"}) {
		t.Fatalf("on needs you %v", got)
	}
}
