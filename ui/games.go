package ui

import (
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

const (
	multipleFilesIcon      = "\U000F0222"
	multipleDownloadedIcon = "\U000F09E9"
)

func (s *screens) games(input any) (any, error) {
	in := outcomeOf(input)
	for {
		games, err := s.g.Games(s.ctx, in.Query)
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
		return s.drawGames(in, games)
	}
}

func (s *screens) drawGames(in Outcome, games []library.Game) (any, error) {
	filtered := in.Query.Search != "" || len(in.Query.Filters) > 0 || in.Query.HideDownloaded
	if len(games) == 0 && !filtered {
		tell(localizeWith("games_list_no_games", "No games found for {{.Name}}", map[string]any{"Name": in.Title}))
		return Outcome{Kind: OutcomeBack}, nil
	}
	cfg := s.g.Settings()
	mode := cfg.DownloadedGames
	items := make([]gaba.MenuItem, len(games))
	for i, g := range games {
		items[i] = gaba.MenuItem{Text: entryText(g, mode), Metadata: g}
	}
	options := gaba.DefaultListOptions(listTitle(in.Title, in.Query, hideByDefault(cfg)), items)
	options.UseSmallTitle = true
	options.ActionButton = icons.VirtualButtonX
	options.SecondaryActionButton = icons.VirtualButtonY
	options.OnL1 = func(from int) int { return previousLetter(items, from) }
	options.OnR1 = func(from int) int { return nextLetter(items, from) }
	options.EmptyMessage = emptyGamesMessage(in)
	options.FooterHelpItems = []gaba.FooterHelpItem{
		footerBack(),
		{ButtonName: "Y", HelpText: localize("button_filters", "Filters"), Group: gaba.FooterGroupRight},
		{ButtonName: "X", HelpText: localize("button_search", "Search"), Group: gaba.FooterGroupRight},
	}
	options.StatusBar = s.statusBar()
	cursor := listCursor{}
	if in.GameID != 0 {
		cursor = listCursor{index: cursorIndex(games, in.GameID), position: s.gamesPosition}
	}
	cursor.apply(&options)

	sel, err := gaba.List(options)
	if errors.Is(err, gaba.ErrCancelled) {
		if q, ok := clearLast(in.Query, hideByDefault(cfg)); ok {
			return Outcome{Kind: OutcomeRetry, Query: q, Title: in.Title}, nil
		}
		return Outcome{Kind: OutcomeBack}, nil
	}
	if err != nil {
		return nil, err
	}
	s.gamesPosition = sel.VisiblePosition
	switch sel.Action {
	case gaba.ListActionTriggered:
		return Outcome{Kind: OutcomeSearch, Query: in.Query, Title: in.Title, GameID: highlighted(sel)}, nil
	case gaba.ListActionSecondaryTriggered:
		return Outcome{Kind: OutcomeFilters, Query: in.Query, Title: in.Title, GameID: highlighted(sel)}, nil
	case gaba.ListActionSelected:
		if len(sel.Selected) == 0 {
			return Outcome{Kind: OutcomeBack}, nil
		}
		g, _ := sel.Items[sel.Selected[0]].Metadata.(library.Game)
		return Outcome{Kind: OutcomeOpenGame, Query: in.Query, Title: in.Title, GameID: g.ID}, nil
	}
	return Outcome{Kind: OutcomeBack}, nil
}

func emptyGamesMessage(in Outcome) string {
	if in.Query.Search != "" {
		return localizeWith("games_list_no_results", `No results found for "{{.Query}}"`,
			map[string]any{"Query": in.Query.Search})
	}
	if in.Query.HideDownloaded && len(in.Query.Filters) == 0 {
		return localizeWith("games_list_all_downloaded", "Every game in {{.Name}} is downloaded",
			map[string]any{"Name": in.Title})
	}
	return localizeWith("games_list_no_games", "No games found for {{.Name}}", map[string]any{"Name": in.Title})
}

func highlighted(sel *gaba.ListResult) int {
	if len(sel.Selected) == 0 {
		return 0
	}
	g, _ := sel.Items[sel.Selected[0]].Metadata.(library.Game)
	return g.ID
}

func startQuery(cfg config.Config, platformID int, collection *library.CollectionKey) library.Query {
	return library.Query{
		PlatformID:     platformID,
		Collection:     collection,
		HideDownloaded: hideByDefault(cfg),
	}
}

func hideByDefault(cfg config.Config) bool {
	return cfg.DownloadedGames == config.DownloadedGamesModeFilter
}

func clearLast(q library.Query, hideDefault bool) (library.Query, bool) {
	if q.Search != "" {
		q.Search = ""
		return q, true
	}
	if len(q.Filters) > 0 || q.HideDownloaded != hideDefault {
		q.Filters = nil
		q.HideDownloaded = hideDefault
		return q, true
	}
	return q, false
}

func entryText(g library.Game, mode config.DownloadedGamesMode) string {
	nested := g.Kind == library.KindNested
	state := g.State
	if mode != config.DownloadedGamesModeMark {
		state = library.NotDownloaded
	}
	prefix := ""
	switch state {
	case library.Downloaded:
		if nested {
			prefix = multipleDownloadedIcon + " "
		} else {
			prefix = icons.Download + " "
		}
	case library.Partial:
		prefix = icons.Download + " "
	}
	if nested {
		prefix += multipleFilesIcon + " "
	}
	return prefix + g.Name
}

func letterOf(item gaba.MenuItem) rune {
	g, ok := item.Metadata.(library.Game)
	if !ok {
		return '?'
	}
	name := strings.TrimSpace(g.Name)
	if name == "" {
		return '?'
	}
	return []rune(strings.ToUpper(name))[0]
}

func previousLetter(items []gaba.MenuItem, from int) int {
	if len(items) == 0 {
		return from
	}
	start := startOfLetter(items, from)
	if from > start || start == 0 {
		return start
	}
	return startOfLetter(items, start-1)
}

func nextLetter(items []gaba.MenuItem, from int) int {
	if len(items) == 0 {
		return from
	}
	letter := letterOf(items[from])
	for i := from + 1; i < len(items); i++ {
		if letterOf(items[i]) != letter {
			return i
		}
	}
	return from
}

func startOfLetter(items []gaba.MenuItem, index int) int {
	letter := letterOf(items[index])
	for index > 0 && letterOf(items[index-1]) == letter {
		index--
	}
	return index
}
