package ui

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

var syncHistory = (*grout.Grout).SyncHistory

var syncHistoryRun = (*grout.Grout).SyncHistoryRun

var showSyncLine = func(l engine.Line, migrate bool) (bool, error) {
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = lineSections(l)
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ConfirmButton = icons.VirtualButtonUnassigned
	if migrate {
		options.ConfirmButton = icons.VirtualButtonA
	}
	res, err := gaba.DetailScreen(lineTitle(l), options, lineFooter(migrate))
	if errors.Is(err, gaba.ErrCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return migrate && res.Action == gaba.DetailActionConfirmed, nil
}

func lineFooter(migrate bool) []gaba.FooterHelpItem {
	footer := []gaba.FooterHelpItem{footerBack()}
	if migrate {
		footer = append(footer, footerItem("A", "button_migrate", "Migrate"))
	}
	return footer
}

func canMigrate(l engine.Line) bool {
	return l.Reason == savesync.ReasonSkipLegacySaves && l.MigratedFrom == nil && l.GameID != 0
}

type keyedCursor struct {
	key    string
	cursor listCursor
}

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

func shortReason(l engine.Line) string {
	if l.Outcome == engine.OutcomeFailed {
		return localize("sync_reason_short_failed", "Went wrong")
	}
	if l.MigratedFrom != nil {
		return localize("sync_reason_short_migrated", "Migrated")
	}
	if l.Reason == "" {
		return ""
	}
	return localize("sync_reason_short_"+strings.ReplaceAll(string(l.Reason), "-", "_"), string(l.Reason))
}

func runCountLabel(g grout.SyncGroup, n int) string {
	data := map[string]any{"Count": n}
	switch g {
	case grout.SyncGroupUploaded:
		return localizeWith("sync_run_count_uploaded", "{{.Count}} uploaded", data)
	case grout.SyncGroupDownloaded:
		return localizeWith("sync_run_count_downloaded", "{{.Count}} downloaded", data)
	case grout.SyncGroupConflict:
		return localizeWith("sync_run_count_conflict", "{{.Count}} in conflict", data)
	case grout.SyncGroupSkipped:
		return localizeWith("sync_run_count_skipped", "{{.Count}} skipped", data)
	case grout.SyncGroupFailed:
		return localizeWith("sync_run_count_failed", "{{.Count}} failed", data)
	}
	return ""
}

func runCounts(lines []engine.Line, stopped bool) string {
	counts := map[grout.SyncGroup]int{}
	for _, l := range lines {
		counts[grout.GroupOf(l)]++
	}
	var parts []string
	for _, g := range grout.SyncGroups() {
		if g != grout.SyncGroupUpToDate && counts[g] > 0 {
			parts = append(parts, runCountLabel(g, counts[g]))
		}
	}
	return markStopped(strings.Join(parts, ", "), stopped)
}

func noRowsMessage(stopped bool) string {
	if stopped {
		return localize("save_sync_stopped", "Stopped before every game was checked.")
	}
	return localize("save_sync_everything_up_to_date", "Everything is up to date.")
}

func runItems(lines []engine.Line) []gaba.MenuItem {
	groups := map[grout.SyncGroup][]engine.Line{}
	for _, l := range lines {
		g := grout.GroupOf(l)
		groups[g] = append(groups[g], l)
	}
	var items []gaba.MenuItem
	for _, g := range grout.SyncGroups() {
		if g == grout.SyncGroupUpToDate || len(groups[g]) == 0 {
			continue
		}
		items = append(items, gaba.MenuItem{Text: syncGroupLabel(g), Header: true, NotMultiSelectable: true})
		for _, l := range groups[g] {
			items = append(items, gaba.MenuItem{Text: lineTitle(l), Value: shortReason(l), Metadata: l})
		}
	}
	return items
}

func (s *screens) leaveRun(in Outcome, run history.Run) Outcome {
	if in.FromSync {
		return s.afterSync(run.Lines)
	}
	return Outcome{Kind: OutcomeBack}
}

func (s *screens) syncRun(input any) (any, error) {
	in := outcomeOf(input)
	id := in.RunID
	run, err := syncHistoryRun(s.g, s.ctx, id)
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if err != nil {
		return s.syncFailed(err, "unable to read the sync run"), nil
	}
	items := runItems(run.Lines)
	if len(items) == 0 {
		showSyncMessage(noRowsMessage(run.Stopped))
		return s.leaveRun(in, run), nil
	}
	options := gaba.DefaultListOptions(runCounts(run.Lines, run.Stopped), items)
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
	options.StatusBar = s.statusBar()
	if s.runCursor.key == id && s.runCursor.cursor.index < len(items) {
		s.runCursor.cursor.apply(&options)
	}
	for {
		sel, err := showList(options)
		if errors.Is(err, gaba.ErrCancelled) {
			return s.leaveRun(in, run), nil
		}
		if err != nil {
			return nil, err
		}
		if sel.Action != gaba.ListActionSelected || len(sel.Selected) == 0 {
			return s.leaveRun(in, run), nil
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
	l := outcomeOf(input).Line
	if l == nil {
		return Outcome{Kind: OutcomeBack}, nil
	}
	migrate, err := showSyncLine(*l, canMigrate(*l))
	if err != nil {
		return nil, err
	}
	if !migrate {
		return Outcome{Kind: OutcomeBack}, nil
	}
	return s.runSyncThen(grout.SyncOptions{GameID: l.GameID, Migrate: true, Source: history.SourceUI}, localize("legacy_migrating", "Migrating saves..."), true)
}
