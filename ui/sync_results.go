package ui

import (
	"errors"
	"slices"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

var drawResults = gaba.OptionsList

var runResolve = (*grout.Grout).ResolveConflicts

var syncChannels = (*grout.Grout).SyncChannels

var chooseChannel = (*grout.Grout).ChooseChannel

var showRowMessage = func(message string) {
	_, _ = gaba.ConfirmationMessage(message, []gaba.FooterHelpItem{footerItem("A", "button_close", "Close")}, gaba.MessageOptions{})
}

type resultGroup int

const (
	groupUnresolved resultGroup = iota
	groupFailed
	groupDownloaded
	groupUploaded
	groupMigrated
	groupSkipped
	groupHidden
)

func resultGroups() []resultGroup {
	return []resultGroup{groupUnresolved, groupFailed, groupDownloaded, groupUploaded, groupMigrated, groupSkipped}
}

func (g resultGroup) title() string {
	switch g {
	case groupUnresolved:
		return localize("sync_group_unresolved", "Unresolved")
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
	err  error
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

func isConflict(l engine.Line) bool {
	return l.Action == savesync.ActionConflict || l.Outcome != engine.OutcomeDone && l.Reason.Action() == savesync.ActionConflict
}

func groupOf(r resultRow) resultGroup {
	l := r.line
	done := l.Outcome == engine.OutcomeDone
	switch {
	case l.Outcome == engine.OutcomeFailed:
		return groupFailed
	case isConflict(l):
		return groupUnresolved
	case l.Reason == savesync.ReasonSkipLegacySaves, l.Reason == savesync.ReasonNeedsChannelChoice:
		return groupUnresolved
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
	if groupOf(r) == groupFailed {
		return localize("sync_label_failed", "Failed")
	}
	return localize("sync_label_"+strings.ReplaceAll(string(r.line.Reason), "-", "_"), string(r.line.Reason))
}

func choiceItemOption(name string, choice resultChoice) gaba.Option {
	return gaba.Option{DisplayName: name, Value: resultOption{choice: choice}}
}

func rowOptions(r resultRow, channels []engine.ChannelInfo) []gaba.Option {
	switch groupOf(r) {
	case groupSkipped:
		return []gaba.Option{{DisplayName: rowLabel(r)}}
	case groupFailed:
		return []gaba.Option{{Type: gaba.OptionTypeClickable}}
	case groupUnresolved:
	default:
		return []gaba.Option{{}}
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
			items = append(items, gaba.ItemWithOptions{
				Item:    gaba.MenuItem{Text: rowName(r.line), Metadata: r},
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

func footerApply() gaba.FooterHelpItem { return footerItem(icons.Start, "button_apply", "Apply") }

func resultsFooter(items []gaba.ItemWithOptions, selected int) []gaba.FooterHelpItem {
	footer := []gaba.FooterHelpItem{footerItem("B", "button_close", "Close")}
	if selected >= 0 && selected < len(items) {
		if row, ok := items[selected].Item.Metadata.(resultRow); ok {
			g := groupOf(row)
			if g == groupUnresolved && len(items[selected].Options) > 1 {
				footer = append(footer, footerItem(icons.LeftRight, "button_choose", "Choose"))
			}
			if g == groupUnresolved || g == groupFailed {
				footer = append(footer, footerItem("A", "button_details", "Details"))
			}
		}
	}
	if len(pickedChoices(items)) > 0 {
		footer = append(footer, footerApply())
	}
	return footer
}

func newResultRows(lines []engine.Line) []resultRow {
	rows := make([]resultRow, len(lines))
	for i, l := range lines {
		rows[i] = resultRow{line: l, kept: choiceSkip}
	}
	return rows
}

func anyShown(rows []resultRow) bool {
	for _, r := range rows {
		if groupOf(r) != groupHidden {
			return true
		}
	}
	return false
}

func firstRow(items []gaba.ItemWithOptions) int {
	for i, item := range items {
		if !item.Item.Header {
			return i
		}
	}
	return 0
}

func channelsToLoad(rows []resultRow, channels map[int][]engine.ChannelInfo) []int {
	var ids []int
	for _, r := range rows {
		id := r.line.GameID
		if _, seen := channels[id]; seen || r.line.Reason != savesync.ReasonNeedsChannelChoice || id == 0 || slices.Contains(ids, id) {
			continue
		}
		ids = append(ids, id)
	}
	return ids
}

func (s *screens) loadChannels(rows []resultRow, channels map[int][]engine.ChannelInfo) error {
	ids := channelsToLoad(rows, channels)
	if len(ids) == 0 {
		return nil
	}
	res := untilDone(localize("sync_results_loading", "Loading channels..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func() (map[int][]engine.ChannelInfo, error) {
			loaded := map[int][]engine.ChannelInfo{}
			for _, id := range ids {
				list, err := syncChannels(s.g, s.ctx, grout.GameRef{ID: id})
				if grout.CodeOf(err) == grout.CodeUnauthorized {
					return nil, err
				}
				if err != nil {
					gaba.GetLogger().Error("unable to list the save channels", "game", id, "error", err)
					continue
				}
				loaded[id] = list
			}
			return loaded, nil
		})
	if res.err != nil {
		return res.err
	}
	for id, list := range res.value {
		channels[id] = list
	}
	return nil
}

func failedSentence(err error) string {
	switch grout.CodeOf(err) {
	case grout.CodeBusy:
		return busyMessage()
	case grout.CodeServerUnreachable:
		return localize("sync_failed_unreachable", "Could not reach the server.")
	case grout.CodeForbidden:
		return localize("sync_failed_forbidden", "The server refused this change.")
	}
	return localize("sync_reason_failed", "Something went wrong reading, sending or placing this save.")
}

func rowName(l engine.Line) string {
	if l.Game == "" {
		return l.RomPath
	}
	return l.Game
}

func rowMessage(r resultRow, sentence string) string {
	return localizeWith("sync_failed_message", "{{.Game}}\n{{.Sentence}}", map[string]any{"Game": rowName(r.line), "Sentence": sentence})
}

func unresolvedDetail(l engine.Line) string {
	switch l.Reason {
	case savesync.ReasonConflictFirstSync:
		return localize("sync_detail_first_sync", "First sync, and this save differs from the server's.")
	case savesync.ReasonConflictHardcoreDowngrade:
		return localize("sync_detail_hardcore_downgrade", "The server's save is hardcore and this one is not.")
	case savesync.ReasonConflictMoved, savesync.ReasonConflictMovedFromOlder:
		return localize("sync_detail_moved", "Another device saved first.")
	case savesync.ReasonConflictStatesFirstSync:
		return localize("sync_detail_states_first_sync", "First sync, and these save states differ from the server's.")
	case savesync.ReasonConflictStatesBothChanged:
		return localize("sync_detail_states_both_changed", "Save states changed here and on another device.")
	case savesync.ReasonSkipLegacySaves:
		return localize("sync_detail_legacy", "RomM has legacy saves to migrate.")
	case savesync.ReasonNeedsChannelChoice:
		return localize("sync_detail_channel_gone", "The channel this game used is gone.")
	}
	return localize("sync_detail_both_changed", "Changed here and on another device.")
}

func failedMessage(r resultRow) string {
	err := r.err
	if err == nil {
		err = r.line.Err
	}
	return rowMessage(r, failedSentence(err))
}

func (s *screens) showSyncResults(lines []engine.Line, stopped bool) (Outcome, error) {
	rows := newResultRows(lines)
	channels := map[int][]engine.ChannelInfo{}
	var items []gaba.ItemWithOptions
	var selected, visible int
	for {
		if !anyShown(rows) {
			showSyncMessage(noRowsMessage(stopped))
			return Outcome{Kind: OutcomeBack}, nil
		}
		if items == nil {
			if err := s.loadChannels(rows, channels); err != nil {
				return s.syncFailed(err, "unable to list the save channels"), nil
			}
			items = resultItems(rows, channels)
			selected, visible = firstRow(items), 0
		}
		result, err := drawResults(localize("sync_results_title", "Sync Results"), gaba.OptionListSettings{
			InitialSelectedIndex: selected,
			VisibleStartIndex:    visible,
			UseSmallTitle:        true,
			FooterHelpItems:      resultsFooter(items, selected),
			FooterFor:            resultsFooter,
			ActionButton:         icons.VirtualButtonA,
			StatusBar:            s.statusBar(),
		}, items)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeBack}, nil
		}
		if err != nil {
			return Outcome{}, err
		}
		items, selected, visible = result.Items, result.Selected, result.VisibleStartIndex
		switch result.Action {
		case gaba.ListActionSelected, gaba.ListActionTriggered:
			if selected >= 0 && selected < len(items) {
				if row, ok := items[selected].Item.Metadata.(resultRow); ok {
					switch groupOf(row) {
					case groupFailed:
						showRowMessage(failedMessage(row))
					case groupUnresolved:
						showRowMessage(rowMessage(row, unresolvedDetail(row.line)))
					}
				}
			}
		case gaba.ListActionConfirmed:
			picked := pickedChoices(items)
			if len(picked) == 0 {
				continue
			}
			res := untilDone(localize("sync_results_applying", "Applying..."),
				gaba.ProcessMessageOptions{ShowThemeBackground: true},
				func() ([]resultRow, error) { return s.applyChoices(rows, picked) })
			if s.stopped() {
				return Outcome{}, s.ctx.Err()
			}
			if res.err != nil {
				return s.syncFailed(res.err, "unable to apply the sync choices"), nil
			}
			rows, items = res.value, nil
		}
	}
}

func (s *screens) applyChoices(rows []resultRow, picked []pickedChoice) ([]resultRow, error) {
	applied := map[int][]resultRow{}
	settle := func(ps []pickedChoice, lines []engine.Line, err error) {
		kept := map[int]resultChoice{}
		for _, p := range ps {
			kept[p.gameID] = p.choice
		}
		for _, l := range lines {
			if c, ok := kept[l.GameID]; ok {
				applied[l.GameID] = append(applied[l.GameID], resultRow{line: l, kept: c})
			}
		}
		for _, p := range ps {
			if _, ok := applied[p.gameID]; ok {
				continue
			}
			for _, r := range rows {
				if r.line.GameID != p.gameID {
					continue
				}
				r.line.Outcome, r.err, r.kept = engine.OutcomeFailed, err, p.choice
				if err != nil {
					r.line.Error = err.Error()
				}
				applied[p.gameID] = append(applied[p.gameID], r)
			}
		}
	}
	var resolves []pickedChoice
	var choices []grout.ConflictChoice
	for _, p := range picked {
		switch p.choice {
		case choiceKeepLocal:
			choices = append(choices, grout.ConflictChoice{Ref: grout.GameRef{ID: p.gameID}, Choice: engine.ChoiceKeepLocal})
		case choiceKeepRemote:
			choices = append(choices, grout.ConflictChoice{Ref: grout.GameRef{ID: p.gameID}, Choice: engine.ChoiceKeepServer})
		default:
			continue
		}
		resolves = append(resolves, p)
	}
	if len(choices) > 0 {
		report, err := runResolve(s.g, s.ctx, grout.ResolveOptions{Choices: choices, Source: history.SourceUI}, nil)
		if grout.CodeOf(err) == grout.CodeUnauthorized {
			return rows, err
		}
		if err != nil {
			gaba.GetLogger().Error("unable to resolve the conflicts", "error", err)
		}
		settle(resolves, report.Lines, err)
	}
	for _, p := range picked {
		var report engine.Report
		var err error
		switch p.choice {
		case choiceMigrate:
			report, err = runSync(s.g, s.ctx, grout.SyncOptions{GameID: p.gameID, Migrate: true, Source: history.SourceUI}, nil)
		case choiceChannel:
			report, err = chooseChannel(s.g, s.ctx, grout.ChooseOptions{Ref: grout.GameRef{ID: p.gameID}, ChannelID: p.channelID, Source: history.SourceUI})
		default:
			continue
		}
		if grout.CodeOf(err) == grout.CodeUnauthorized {
			return rows, err
		}
		if err != nil {
			gaba.GetLogger().Error("unable to apply a sync choice", "game", p.gameID, "choice", string(p.choice), "error", err)
		}
		settle([]pickedChoice{p}, report.Lines, err)
		if p.choice == choiceMigrate && slices.ContainsFunc(applied[p.gameID], func(r resultRow) bool { return r.line.Outcome != engine.OutcomeFailed }) {
			s.forgetLegacy(p.gameID)
		}
	}
	return mergeRows(rows, applied), nil
}

func mergeRows(rows []resultRow, applied map[int][]resultRow) []resultRow {
	merged := make([]resultRow, 0, len(rows))
	placed := map[int]bool{}
	for _, r := range rows {
		id := r.line.GameID
		next, ok := applied[id]
		if id == 0 || !ok {
			merged = append(merged, r)
			continue
		}
		if !placed[id] {
			merged = append(merged, next...)
			placed[id] = true
		}
	}
	return merged
}
