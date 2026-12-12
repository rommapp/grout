package ui

import (
	"errors"
	"slices"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	buttons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

type collectionsRow struct{}

type listCursor struct {
	index    int
	position int
}

func (c listCursor) apply(o *gaba.ListOptions) {
	o.SelectedIndex = c.index
	o.VisibleStartIndex = max(0, c.index-c.position)
}

func cursorOf(sel *gaba.ListResult) listCursor {
	if len(sel.Selected) == 0 {
		return listCursor{}
	}
	return listCursor{index: sel.Selected[0], position: sel.VisiblePosition}
}

func (s *screens) platforms(any) (any, error) {
	s.startBackgroundRefresh()
	for {
		rows, err := s.g.Platforms(s.ctx, false)
		if err != nil {
			if s.stopped() {
				return nil, err
			}
			kind, err := s.loadFailed(err, choice{label: localize("button_quit", "Quit"), kind: OutcomeQuit})
			if err != nil {
				return nil, err
			}
			if kind == OutcomeRetry {
				continue
			}
			return Outcome{Kind: kind}, nil
		}
		stored, err := s.g.Collections(s.ctx)
		if err != nil {
			if s.stopped() {
				return nil, err
			}
			kind, err := s.loadFailed(err, choice{label: localize("button_quit", "Quit"), kind: OutcomeQuit})
			if err != nil {
				return nil, err
			}
			if kind == OutcomeRetry {
				continue
			}
			return Outcome{Kind: kind}, nil
		}
		return s.drawPlatforms(rows, len(stored))
	}
}

func showCollectionsRow(cfg config.Config, stored int) bool {
	shown := cfg.ShowRegularCollections || cfg.ShowSmartCollections || cfg.ShowVirtualCollections
	return shown && stored > 0
}

func (s *screens) drawPlatforms(rows []library.Platform, storedCollections int) (any, error) {
	showCollections := showCollectionsRow(s.g.Settings(), storedCollections)
	if len(rows) == 0 && !showCollections {
		return noPlatforms(s.kidMode.Load())
	}
	var items []gaba.MenuItem
	if showCollections {
		items = append(items, gaba.MenuItem{
			Text:           localize("platform_selection_collections", "Collections"),
			Metadata:       collectionsRow{},
			NotReorderable: true,
		})
	}
	for _, p := range rows {
		items = append(items, gaba.MenuItem{Text: p.Name, Metadata: p})
	}
	options := platformsListOptions(s.kidMode.Load(), s.syncAvailable(), items)
	options.StatusBar = s.statusBar()
	s.platformsCursor.apply(&options)

	sel, err := gaba.List(options)
	if sel != nil {
		if order := platformOrder(shownPlatforms(sel.Items)); !slices.Equal(order, platformOrder(rows)) {
			if _, err := s.g.UpdateSettings(grout.SettingsPatch{PlatformOrder: &order}); err != nil {
				gaba.GetLogger().Error("unable to save the platform order", "error", err)
				showMessage(unexpectedMessage())
				return Outcome{Kind: OutcomeRetry}, nil
			}
		}
	}
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeQuit}, nil
	}
	if err != nil {
		return nil, err
	}
	switch sel.Action {
	case gaba.ListActionTriggered:
		return Outcome{Kind: OutcomeOpenSettings}, nil
	case gaba.ListActionSecondaryTriggered:
		return Outcome{Kind: OutcomeOpenSync}, nil
	case gaba.ListActionSelected:
		if len(sel.Selected) == 0 {
			return Outcome{Kind: OutcomeQuit}, nil
		}
		s.platformsCursor = cursorOf(sel)
		switch item := sel.Items[sel.Selected[0]].Metadata.(type) {
		case collectionsRow:
			s.collections = collectionsView{}
			return Outcome{Kind: OutcomeOpenCollections}, nil
		case library.Platform:
			return Outcome{Kind: OutcomeOpenPlatform, Query: startQuery(s.g.Settings(), item.ID, nil), Title: item.Name}, nil
		}
	}
	return Outcome{Kind: OutcomeQuit}, nil
}

func platformsListOptions(kid, sync bool, items []gaba.MenuItem) gaba.ListOptions {
	options := gaba.DefaultListOptions("Grout", items)
	if !kid {
		options.ActionButton = buttons.VirtualButtonX
		options.ReorderButton = buttons.VirtualButtonSelect
	}
	if sync && !kid {
		options.SecondaryActionButton = buttons.VirtualButtonY
	}
	options.FooterHelpItems = platformsFooter(kid, sync)
	return options
}

func platformsFooter(kid, sync bool) []gaba.FooterHelpItem {
	if kid {
		return []gaba.FooterHelpItem{footerItem("B", "button_quit", "Quit"), footerSelect()}
	}
	footer := []gaba.FooterHelpItem{footerItem("X", "button_settings", "Settings")}
	if sync {
		footer = append(footer, footerItem("Y", "button_sync", "Sync"))
	}
	return append(footer, footerSelect())
}

func noPlatforms(kid bool) (any, error) {
	_, err := gaba.ConfirmationMessage(noPlatformsMessage(kid), noPlatformsFooter(kid), gaba.MessageOptions{ConfirmButton: buttons.VirtualButtonX})
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeQuit}, nil
	}
	if err != nil {
		return nil, err
	}
	return noPlatformsConfirmed(kid), nil
}

func noPlatformsConfirmed(kid bool) Outcome {
	if kid {
		return Outcome{Kind: OutcomeRetry}
	}
	return Outcome{Kind: OutcomeOpenSettings}
}

func noPlatformsMessage(kid bool) string {
	message := localize("platform_selection_none", "None of your mapped platforms have games in RomM.")
	if kid {
		return message
	}
	return message + "\n" + localize("platform_selection_none_hint", "Check your directory mappings in Settings.")
}

func noPlatformsFooter(kid bool) []gaba.FooterHelpItem {
	quit := footerItem("B", "button_quit", "Quit")
	if kid {
		return []gaba.FooterHelpItem{quit}
	}
	return []gaba.FooterHelpItem{quit, footerItem("X", "button_settings", "Settings")}
}

func shownPlatforms(items []gaba.MenuItem) []library.Platform {
	platforms := make([]library.Platform, 0, len(items))
	for _, item := range items {
		if p, ok := item.Metadata.(library.Platform); ok {
			platforms = append(platforms, p)
		}
	}
	return platforms
}

func platformOrder(rows []library.Platform) []string {
	order := make([]string, len(rows))
	for i, p := range rows {
		order[i] = p.FSSlug
	}
	return order
}

func (s *screens) loadFailed(err error, leave choice) (OutcomeKind, error) {
	gaba.GetLogger().Error("unable to read the library", "error", err)
	return choose(loadErrorMessage(err, s.hostURL()), []choice{
		{label: localize("button_retry", "Retry"), kind: OutcomeRetry},
		leave,
	}, leave.kind)
}

func loadErrorMessage(err error, host string) string {
	if grout.CodeOf(err) == grout.CodeForbidden {
		return causeMessage(romm.CauseForbidden, host)
	}
	if grout.CodeOf(err) != grout.CodeServerUnreachable {
		return unexpectedMessage()
	}
	return causeMessage(grout.CauseOf(err), host)
}

func (s *screens) signOutConfirm(any) (any, error) {
	_, err := gaba.ConfirmationMessage(
		localize("sign_out_confirm_message", "Are you sure you want to sign out?"),
		[]gaba.FooterHelpItem{
			footerCancel(),
			footerItem("X", "button_confirm", "Confirm"),
		},
		gaba.MessageOptions{ConfirmButton: buttons.VirtualButtonX},
	)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeCancelled}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.g.Logout(); err != nil {
		gaba.GetLogger().Error("sign out failed", "error", err)
		showMessage(unexpectedMessage())
		return Outcome{Kind: OutcomeCancelled}, nil
	}
	s.stopBackgroundRefresh()
	return Outcome{Kind: OutcomeConfirmed}, nil
}
