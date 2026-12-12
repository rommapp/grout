package ui

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

var syncHistory = (*grout.Grout).SyncHistory

var syncHistoryRun = (*grout.Grout).SyncHistoryRun

var showSyncLine = func(l engine.Line) error {
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = lineSections(l)
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ConfirmButton = icons.VirtualButtonUnassigned
	_, err := gaba.DetailScreen(lineTitle(l), options, []gaba.FooterHelpItem{footerBack()})
	if errors.Is(err, gaba.ErrCancelled) {
		return nil
	}
	return err
}

type keyedCursor struct {
	key    string
	cursor listCursor
}

type runHeader struct{}

func reasonSentence(r savesync.Reason) string {
	return localize("sync_reason_"+strings.ReplaceAll(string(r), "-", "_"), string(r))
}

func sourceLabel(s history.Source) string {
	switch s {
	case history.SourceUI:
		return localize("sync_source_app", "App")
	case history.SourceCLI:
		return localize("sync_source_cli", "CLI")
	case history.SourceLaunch:
		return localize("sync_source_launch", "Launch")
	}
	return string(s)
}

func historyCounts(counts map[grout.SyncGroup]int) string {
	var parts []string
	for _, g := range grout.SyncGroups() {
		if n := counts[g]; n > 0 {
			parts = append(parts, localizeWith("sync_history_count", "{{.Group}} {{.Count}}", map[string]any{"Group": syncGroupLabel(g), "Count": n}))
		}
	}
	return strings.Join(parts, ", ")
}

func markStopped(row string, stopped bool) string {
	if !stopped {
		return row
	}
	return localizeWith("sync_history_stopped", "{{.Row}} · Stopped", map[string]any{"Row": row})
}

func historyRow(r grout.SyncRunSummary, now time.Time) string {
	data := map[string]any{"Time": relativeTime(now, r.Started), "Source": sourceLabel(r.Source)}
	counts := historyCounts(r.Counts)
	if counts == "" {
		return markStopped(localizeWith("sync_history_row_bare", "{{.Time}} · {{.Source}}", data), r.Stopped)
	}
	data["Counts"] = counts
	return markStopped(localizeWith("sync_history_row", "{{.Time}} · {{.Source}} · {{.Counts}}", data), r.Stopped)
}

func (s *screens) syncHistoryList(any) (any, error) {
	runs, err := syncHistory(s.g, s.ctx)
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if err != nil {
		return s.syncFailed(err, "unable to read the sync history"), nil
	}
	now := clock()
	items := make([]gaba.MenuItem, len(runs))
	for i, r := range runs {
		items[i] = gaba.MenuItem{Text: historyRow(r, now), Metadata: r.ID}
	}
	options := gaba.DefaultListOptions(localize("sync_history_title", "Sync History"), items)
	options.UseSmallTitle = true
	options.EmptyMessage = localize("sync_history_none", "No syncs yet.")
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
	options.StatusBar = s.statusBar()
	if c := s.historyCursor; c.cursor.index < len(items) && items[c.cursor.index].Metadata == c.key {
		c.cursor.apply(&options)
	}
	sel, err := showList(options)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeBack}, nil
	}
	if err != nil {
		return nil, err
	}
	if sel.Action != gaba.ListActionSelected || len(sel.Selected) == 0 {
		return Outcome{Kind: OutcomeBack}, nil
	}
	id, _ := sel.Items[sel.Selected[0]].Metadata.(string)
	s.historyCursor = keyedCursor{key: id, cursor: cursorOf(sel)}
	return Outcome{Kind: OutcomeOpenRun, RunID: id}, nil
}

func lineTitle(l engine.Line) string {
	switch {
	case l.Game != "":
		return l.Game
	case l.RomPath != "":
		return filepath.Base(l.RomPath)
	}
	return localizeWith("sync_line_game_id", "Game {{.ID}}", map[string]any{"ID": l.GameID})
}

func runItems(lines []engine.Line) ([]gaba.MenuItem, int) {
	groups := map[grout.SyncGroup][]engine.Line{}
	for _, l := range lines {
		g := grout.GroupOf(l)
		groups[g] = append(groups[g], l)
	}
	var items []gaba.MenuItem
	first := -1
	for _, g := range grout.SyncGroups() {
		if len(groups[g]) == 0 {
			continue
		}
		header := localizeWith("sync_run_header", "{{.Group}} ({{.Count}})", map[string]any{"Group": syncGroupLabel(g), "Count": len(groups[g])})
		items = append(items, gaba.MenuItem{Text: header, Metadata: runHeader{}, NotMultiSelectable: true})
		for _, l := range groups[g] {
			if first < 0 {
				first = len(items)
			}
			items = append(items, gaba.MenuItem{Text: lineTitle(l), Metadata: l})
		}
	}
	return items, max(first, 0)
}

func runTitle(r history.Run, now time.Time) string {
	return markStopped(localizeWith("sync_run_title", "{{.Time}} · {{.Source}}", map[string]any{"Time": relativeTime(now, r.Started), "Source": sourceLabel(r.Source)}), r.Stopped)
}

func (s *screens) syncRun(input any) (any, error) {
	id := outcomeOf(input).RunID
	run, err := syncHistoryRun(s.g, s.ctx, id)
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if err != nil {
		return s.syncFailed(err, "unable to read the sync run"), nil
	}
	items, first := runItems(run.Lines)
	options := gaba.DefaultListOptions(runTitle(run, clock()), items)
	options.UseSmallTitle = true
	options.EmptyMessage = localize("sync_run_empty", "No games in this run.")
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
	options.StatusBar = s.statusBar()
	options.SelectedIndex = first
	if s.runCursor.key == id && s.runCursor.cursor.index < len(items) {
		s.runCursor.cursor.apply(&options)
	}
	for {
		sel, err := showList(options)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeBack}, nil
		}
		if err != nil {
			return nil, err
		}
		if sel.Action != gaba.ListActionSelected || len(sel.Selected) == 0 {
			return Outcome{Kind: OutcomeBack}, nil
		}
		cursor := cursorOf(sel)
		s.runCursor = keyedCursor{key: id, cursor: cursor}
		if l, ok := sel.Items[sel.Selected[0]].Metadata.(engine.Line); ok {
			return Outcome{Kind: OutcomeOpenLine, RunID: id, Line: &l}, nil
		}
		cursor.apply(&options)
	}
}

func formatLabel(f romm.SaveFormat) string {
	switch f {
	case romm.FormatNative:
		return localize("sync_line_format_native", "Native")
	case romm.FormatNeutral:
		return localize("sync_line_format_neutral", "Neutral")
	}
	return string(f)
}

func lineSections(l engine.Line) []gaba.Section {
	channel := l.ChannelLabel
	if channel == "" {
		channel = l.ChannelID
	}
	var snapshot string
	if l.Snapshot != nil {
		snapshot = strconv.Itoa(*l.Snapshot)
	}
	rows := []gaba.MetadataItem{
		{Label: localize("sync_line_save_path", "Save path"), Value: l.SavePath},
		{Label: localize("sync_line_channel", "Channel"), Value: channel},
		{Label: localize("sync_line_emulator", "Emulator"), Value: l.Emulator},
		{Label: localize("sync_line_format", "Format"), Value: formatLabel(l.Format)},
		{Label: localize("sync_line_snapshot", "Snapshot"), Value: snapshot},
		{Label: localize("sync_line_backup", "Backup"), Value: l.Backup},
		{Label: localize("sync_line_error", "Error"), Value: l.Error},
	}
	var set []gaba.MetadataItem
	for _, r := range rows {
		if r.Value != "" {
			set = append(set, r)
		}
	}
	var sections []gaba.Section
	if l.Reason != "" {
		sections = append(sections, gaba.NewDescriptionSection("", reasonSentence(l.Reason)))
	}
	if len(set) > 0 {
		sections = append(sections, gaba.NewInfoSection("", set))
	}
	return sections
}

func (s *screens) syncLine(input any) (any, error) {
	if l := outcomeOf(input).Line; l != nil {
		if err := showSyncLine(*l); err != nil {
			return nil, err
		}
	}
	return Outcome{Kind: OutcomeBack}, nil
}
