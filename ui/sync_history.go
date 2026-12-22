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

var syncMoves = (*grout.Grout).SyncMoves

const (
	historyLimit = 100

	iconMoveUpload   = "\U000F0B7E"
	iconMoveDownload = "\U000F0B7D"
	iconMoveMigrate  = "\U000F063F"
)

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

func reasonSentence(r savesync.Reason) string {
	return localize("sync_reason_"+strings.ReplaceAll(string(r), "-", "_"), string(r))
}

func moveIcon(d history.Direction) string {
	switch d {
	case history.DirectionUpload:
		return iconMoveUpload
	case history.DirectionDownload:
		return iconMoveDownload
	case history.DirectionMigrate:
		return iconMoveMigrate
	}
	return ""
}

func historyDay(t, now time.Time) string {
	day := t.Format(time.DateOnly)
	switch {
	case day == now.Format(time.DateOnly):
		return localize("sync_history_today", "Today")
	case day == now.AddDate(0, 0, -1).Format(time.DateOnly):
		return localize("sync_history_yesterday", "Yesterday")
	case t.Year() == now.Year():
		return t.Format("Jan 2")
	}
	return t.Format("Jan 2, 2006")
}

func historyItems(moves []history.Move, now time.Time) []gaba.MenuItem {
	var items []gaba.MenuItem
	var day string
	for _, m := range moves {
		at := m.At.In(now.Location())
		if d := historyDay(at, now); d != day {
			day = d
			items = append(items, gaba.MenuItem{Text: d, Header: true, NotMultiSelectable: true})
		}
		items = append(items, gaba.MenuItem{Text: moveIcon(m.Direction) + " " + m.Game, Value: at.Format("15:04")})
	}
	return items
}

func (s *screens) syncHistoryList(any) (any, error) {
	moves, err := syncMoves(s.g, s.ctx, historyLimit)
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if err != nil {
		return s.syncFailed(err, "unable to read the sync history"), nil
	}
	if len(moves) == 0 {
		showSyncMessage(localize("sync_history_empty", "No sync history yet."))
		return Outcome{Kind: OutcomeBack}, nil
	}
	options := gaba.DefaultListOptions(localize("sync_history_title", "Sync History"), historyItems(moves, clock()))
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack()}
	options.StatusBar = s.statusBar()
	for {
		sel, err := showList(options)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeBack}, nil
		}
		if err != nil {
			return nil, err
		}
		if sel.Action != gaba.ListActionSelected {
			return Outcome{Kind: OutcomeBack}, nil
		}
		cursorOf(sel).apply(&options)
	}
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

func noRowsMessage(stopped bool) string {
	if stopped {
		return localize("save_sync_stopped", "Stopped before every game was checked.")
	}
	return localize("save_sync_everything_up_to_date", "Everything is up to date.")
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
	return s.runSyncScreen(grout.SyncOptions{GameID: l.GameID, Migrate: true, Source: history.SourceUI}, localize("legacy_migrating", "Migrating saves..."))
}
