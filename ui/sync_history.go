package ui

import (
	"errors"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync/history"
)

var syncMoves = (*grout.Grout).SyncMoves

const (
	historyLimit = 100

	iconMoveUpload   = "\U000F0B7E"
	iconMoveDownload = "\U000F0B7D"
	iconMoveMigrate  = "\U000F063F"
)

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

func noRowsMessage(stopped bool) string {
	if stopped {
		return localize("save_sync_stopped", "Stopped before every game was checked.")
	}
	return localize("save_sync_everything_up_to_date", "Everything is up to date.")
}
