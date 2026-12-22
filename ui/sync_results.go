package ui

import (
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

type resultGroup int

const (
	groupNeedsYou resultGroup = iota
	groupFailed
	groupDownloaded
	groupUploaded
	groupMigrated
	groupSkipped
	groupHidden
)

func resultGroups() []resultGroup {
	return []resultGroup{groupNeedsYou, groupFailed, groupDownloaded, groupUploaded, groupMigrated, groupSkipped}
}

func (g resultGroup) title() string {
	switch g {
	case groupNeedsYou:
		return localize("sync_group_needs_you", "Needs You")
	case groupFailed:
		return localize("sync_group_failed", "Failed")
	case groupDownloaded:
		return localize("sync_group_downloaded", "Downloaded")
	case groupUploaded:
		return localize("sync_group_uploaded", "Uploaded")
	case groupMigrated:
		return localize("sync_group_migrated", "Migrated")
	case groupSkipped:
		return localize("sync_group_skipped", "Skipped")
	}
	return ""
}

type resultChoice string

const (
	choiceSkip       resultChoice = "skip"
	choiceKeepLocal  resultChoice = "keep_local"
	choiceKeepRemote resultChoice = "keep_remote"
	choiceMigrate    resultChoice = "migrate"
	choiceChannel    resultChoice = "channel"
)

func resultChoices() []resultChoice {
	return []resultChoice{choiceSkip, choiceKeepLocal, choiceKeepRemote, choiceMigrate, choiceChannel}
}

type resultRow struct {
	line engine.Line
	kept resultChoice
}

type resultOption struct {
	choice    resultChoice
	channelID string
}

type pickedChoice struct {
	gameID    int
	choice    resultChoice
	channelID string
}

func groupOf(r resultRow) resultGroup {
	l := r.line
	done := l.Outcome == engine.OutcomeDone
	switch {
	case l.Outcome == engine.OutcomeFailed:
		return groupFailed
	case l.Action == savesync.ActionConflict || !done && l.Reason.Action() == savesync.ActionConflict:
		return groupNeedsYou
	case l.Reason == savesync.ReasonSkipLegacySaves, l.Reason == savesync.ReasonNeedsChannelChoice:
		return groupNeedsYou
	case l.MigratedFrom != nil && (done || l.Outcome == engine.OutcomeRecorded):
		return groupMigrated
	case l.Action == savesync.ActionPush && done:
		return groupUploaded
	case l.Action == savesync.ActionDownload && done:
		return groupDownloaded
	case l.Reason == savesync.ReasonUntracked, l.Reason == savesync.ReasonUnsupported, l.Reason == savesync.ReasonNeedsSigilChoice:
		return groupSkipped
	}
	return groupHidden
}

func rowLabel(r resultRow) string {
	switch g := groupOf(r); {
	case g == groupFailed:
		return localize("sync_label_failed", "Failed")
	case g == groupMigrated:
		return localize("sync_label_migrated", "Migrated")
	case g == groupUploaded && r.kept == choiceKeepLocal:
		return localize("sync_label_kept_local", "Kept Local")
	case g == groupDownloaded && r.kept == choiceKeepRemote:
		return localize("sync_label_kept_remote", "Kept Remote")
	}
	return localize("sync_label_"+strings.ReplaceAll(string(r.line.Reason), "-", "_"), string(r.line.Reason))
}

func choiceItemOption(name string, choice resultChoice) gaba.Option {
	return gaba.Option{DisplayName: name, Value: resultOption{choice: choice}}
}

func rowOptions(r resultRow, channels []engine.ChannelInfo) []gaba.Option {
	if groupOf(r) != groupNeedsYou {
		return []gaba.Option{{DisplayName: rowLabel(r)}}
	}
	options := []gaba.Option{choiceItemOption(localize("sync_choice_skip", "Skip"), choiceSkip)}
	switch r.line.Reason {
	case savesync.ReasonSkipLegacySaves:
		return append(options, choiceItemOption(localize("sync_choice_migrate", "Migrate"), choiceMigrate))
	case savesync.ReasonNeedsChannelChoice:
		for _, c := range channels {
			options = append(options, gaba.Option{DisplayName: c.Label, Value: resultOption{choice: choiceChannel, channelID: c.ID}})
		}
		return options
	}
	return append(options,
		choiceItemOption(localize("sync_choice_keep_local", "Keep Local"), choiceKeepLocal),
		choiceItemOption(localize("sync_choice_keep_remote", "Keep Remote"), choiceKeepRemote),
	)
}

func resultItems(rows []resultRow, channels map[int][]engine.ChannelInfo) []gaba.ItemWithOptions {
	groups := map[resultGroup][]resultRow{}
	for _, r := range rows {
		g := groupOf(r)
		groups[g] = append(groups[g], r)
	}
	var items []gaba.ItemWithOptions
	for _, g := range resultGroups() {
		if len(groups[g]) == 0 {
			continue
		}
		items = append(items, gaba.ItemWithOptions{Item: gaba.MenuItem{Text: g.title(), Header: true}})
		for _, r := range groups[g] {
			name := r.line.Game
			if name == "" {
				name = r.line.RomPath
			}
			items = append(items, gaba.ItemWithOptions{
				Item:    gaba.MenuItem{Text: name, Metadata: r},
				Options: rowOptions(r, channels[r.line.GameID]),
			})
		}
	}
	return items
}

func pickedChoices(items []gaba.ItemWithOptions) []pickedChoice {
	var picked []pickedChoice
	for _, item := range items {
		row, ok := item.Item.Metadata.(resultRow)
		if !ok || item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			continue
		}
		option, ok := item.Options[item.SelectedOption].Value.(resultOption)
		if !ok || option.choice == choiceSkip {
			continue
		}
		picked = append(picked, pickedChoice{gameID: row.line.GameID, choice: option.choice, channelID: option.channelID})
	}
	return picked
}

func resultsFooter(items []gaba.ItemWithOptions, selected int) []gaba.FooterHelpItem {
	footer := []gaba.FooterHelpItem{footerItem("B", "button_close", "Close")}
	if selected >= 0 && selected < len(items) {
		if row, ok := items[selected].Item.Metadata.(resultRow); ok && groupOf(row) == groupNeedsYou {
			footer = append(footer, footerItem(icons.LeftRight, "button_choose", "Choose"))
		}
	}
	if len(pickedChoices(items)) > 0 {
		footer = append(footer, footerApply())
	}
	return footer
}
