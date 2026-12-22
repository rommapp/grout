package ui

import (
	"errors"
	"slices"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout/core/config"
)

type syncMenuEntry struct {
	label   string
	outcome OutcomeKind
}

type menuCursor struct {
	outcome  OutcomeKind
	position int
}

func (c menuCursor) in(entries []syncMenuEntry) listCursor {
	if c.outcome == "" {
		return listCursor{}
	}
	index := slices.IndexFunc(entries, func(e syncMenuEntry) bool { return e.outcome == c.outcome })
	if index < 0 {
		index = slices.IndexFunc(entries, func(e syncMenuEntry) bool { return e.outcome == OutcomeSyncNow })
	}
	return listCursor{index: index, position: c.position}
}

func (s *screens) syncMenuEntries() []syncMenuEntry {
	var entries []syncMenuEntry
	if len(s.legacy) > 0 {
		entries = append(entries, syncMenuEntry{localize("sync_menu_migrate", "Migrate Old Saves"), OutcomeMigrate})
	}
	return append(entries,
		syncMenuEntry{localize("sync_menu_sync_now", "Sync Now"), OutcomeSyncNow},
		syncMenuEntry{localize("sync_menu_history", "History"), OutcomeOpenHistory},
	)
}

func deviceRegistered(cfg config.Config) bool {
	return len(cfg.Hosts) > 0 && cfg.Hosts[0].DeviceID != ""
}

func (s *screens) syncAvailable() bool {
	return !s.kidMode.Load() && deviceRegistered(s.g.Settings())
}

func (s *screens) syncMenu(any) (any, error) {
	entries := s.syncMenuEntries()
	items := make([]gaba.MenuItem, len(entries))
	for i, e := range entries {
		items[i] = gaba.MenuItem{Text: e.label, Metadata: e}
	}
	options := gaba.DefaultListOptions(localize("sync_menu_title", "Sync"), items)
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
	options.StatusBar = s.statusBar()
	s.syncMenuCursor.in(entries).apply(&options)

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
	if e, ok := sel.Items[sel.Selected[0]].Metadata.(syncMenuEntry); ok {
		s.syncMenuCursor = menuCursor{outcome: e.outcome, position: sel.VisiblePosition}
		return Outcome{Kind: e.outcome}, nil
	}
	return Outcome{Kind: OutcomeBack}, nil
}
