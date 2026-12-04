package ui

import (
	"errors"
	"fmt"
	"strings"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	buttons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

const (
	tellFor  = 2 * time.Second
	flashFor = time.Second
)

type collectionsView struct {
	search string
	cursor listCursor
}

func (s *screens) collectionList(any) (any, error) {
	for {
		rows, err := s.g.Collections(s.ctx)
		if err != nil {
			if s.stopped() {
				return nil, err
			}
			kind, err := s.loadFailed(err, choice{label: localize("button_back", "Back"), kind: OutcomeBack})
			if err != nil {
				return nil, err
			}
			if kind == OutcomeRetry {
				continue
			}
			return Outcome{Kind: kind}, nil
		}
		out, again, err := s.drawCollections(rows)
		if again {
			continue
		}
		return out, err
	}
}

func (s *screens) drawCollections(rows []library.CollectionRow) (any, bool, error) {
	shown := matchCollections(rows, s.collections.search)
	if len(shown) == 0 {
		if s.collections.search == "" {
			return Outcome{Kind: OutcomeBack}, false, nil
		}
		flash(localizeWith("games_list_no_results", `No results found for "{{.Query}}"`,
			map[string]any{"Query": s.collections.search}))
		s.collections = collectionsView{}
		return nil, true, nil
	}
	items := make([]gaba.MenuItem, len(shown))
	for i, c := range shown {
		items[i] = gaba.MenuItem{Text: c.Name, Metadata: c}
	}
	title := localize("collections_title", "Collections")
	if s.collections.search != "" {
		title = localizeWith("games_list_search_prefix", `[Search: "{{.Query}}"]`,
			map[string]any{"Query": s.collections.search}) + " " + title
	}
	options := gaba.DefaultListOptions(title, items)
	options.ActionButton = buttons.VirtualButtonX
	options.FooterHelpItems = []gaba.FooterHelpItem{
		footerBack(),
		footerItem("X", "button_search", "Search"),
		footerSelect(),
	}
	options.StatusBar = s.statusBar()
	s.collections.cursor.apply(&options)

	sel, err := showList(options)
	if errors.Is(err, gaba.ErrCancelled) {
		if s.collections.search != "" {
			s.collections = collectionsView{}
			return nil, true, nil
		}
		return Outcome{Kind: OutcomeBack}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	switch sel.Action {
	case gaba.ListActionTriggered:
		res, err := gaba.Keyboard(s.collections.search, localize("help_exit_text", "Press any button to close help"))
		if err != nil && !errors.Is(err, gaba.ErrCancelled) {
			return nil, false, err
		}
		if err == nil {
			s.collections = collectionsView{search: strings.TrimSpace(res.Text)}
		}
		return nil, true, nil
	case gaba.ListActionSelected:
		if len(sel.Selected) == 0 {
			return Outcome{Kind: OutcomeBack}, false, nil
		}
		s.collections.cursor = cursorOf(sel)
		row, _ := sel.Items[sel.Selected[0]].Metadata.(library.CollectionRow)
		key := row.Key
		cfg := s.g.Settings()
		if cfg.CollectionView == config.CollectionViewUnified {
			return Outcome{Kind: OutcomeOpenPlatform, Query: startQuery(cfg, 0, &key), Title: row.Name, Unified: true}, false, nil
		}
		s.collectionPlatformsCursor = listCursor{}
		return Outcome{Kind: OutcomeOpenCollection, Query: library.Query{Collection: &key}, Title: row.Name}, false, nil
	}
	return Outcome{Kind: OutcomeBack}, false, nil
}

func matchCollections(rows []library.CollectionRow, search string) []library.CollectionRow {
	if search == "" {
		return rows
	}
	needle := strings.ToLower(search)
	matched := make([]library.CollectionRow, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Name), needle) {
			matched = append(matched, r)
		}
	}
	return matched
}

func (s *screens) collectionPlatforms(input any) (any, error) {
	in := outcomeOf(input)
	if in.Query.Collection == nil {
		return Outcome{Kind: OutcomeBack}, nil
	}
	key := *in.Query.Collection
	for {
		rows, err := s.g.CollectionPlatforms(s.ctx, key)
		if err != nil {
			if s.stopped() {
				return nil, err
			}
			kind, err := s.loadFailed(err, choice{label: localize("button_back", "Back"), kind: OutcomeBack})
			if err != nil {
				return nil, err
			}
			if kind == OutcomeRetry {
				continue
			}
			return Outcome{Kind: kind}, nil
		}
		return s.drawCollectionPlatforms(key, in.Title, rows)
	}
}

func (s *screens) drawCollectionPlatforms(key library.CollectionKey, name string, rows []library.Platform) (any, error) {
	if len(rows) == 0 {
		tell(localizeWith("collection_platform_no_mapped",
			"No platforms with mapped games in\n{{.Name}}", map[string]any{"Name": name}))
		return Outcome{Kind: OutcomeBack}, nil
	}
	items := make([]gaba.MenuItem, len(rows))
	for i, p := range rows {
		items[i] = gaba.MenuItem{Text: fmt.Sprintf("%s (%d)", p.Name, p.RomCount), Metadata: p}
	}
	title := localizeWith("collection_platform_title", "{{.Name}} - Platforms", map[string]any{"Name": name})
	options := gaba.DefaultListOptions(title, items)
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
	options.StatusBar = s.statusBar()
	s.collectionPlatformsCursor.apply(&options)

	sel, err := gaba.List(options)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeBack}, nil
	}
	if err != nil {
		return nil, err
	}
	if sel.Action != gaba.ListActionSelected || len(sel.Selected) == 0 {
		return Outcome{Kind: OutcomeBack}, nil
	}
	s.collectionPlatformsCursor = cursorOf(sel)
	p, _ := sel.Items[sel.Selected[0]].Metadata.(library.Platform)
	return Outcome{
		Kind:  OutcomeOpenPlatform,
		Query: startQuery(s.g.Settings(), p.ID, &key),
		Title: collectionTitle(name, p.Name),
	}, nil
}

func tell(message string) {
	_, _ = gaba.ProcessMessage(message, gaba.ProcessMessageOptions{ShowThemeBackground: true}, func() (any, error) {
		time.Sleep(tellFor)
		return nil, nil
	})
}

func flash(message string) {
	_, _ = gaba.ProcessMessage(message, gaba.ProcessMessageOptions{ShowThemeBackground: true}, func() (any, error) {
		time.Sleep(flashFor)
		return nil, nil
	})
}

func collectionTitle(collection, platform string) string {
	return fmt.Sprintf("%s - %s", collection, platform)
}
