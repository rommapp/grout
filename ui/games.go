package ui

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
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
	cfg := s.g.Settings()
	if len(games) == 0 {
		flash(emptyGamesMessage(in))
		return afterEmpty(in, hideByDefault(cfg)), nil
	}
	mode := cfg.DownloadedGames
	var slugs map[int]string
	if in.Unified {
		slugs = s.platformSlugs()
	}
	items := make([]gaba.MenuItem, len(games))
	for i, g := range games {
		text := entryText(g, mode, cfg.ShowFileTags)
		if in.Unified {
			text = unifiedText(g, slugs, mode, cfg.ShowFileTags)
		}
		items[i] = gaba.MenuItem{Text: text, Metadata: g}
	}
	kid := s.kidMode.Load()
	bios := !kid && s.menu.reachable && s.biosShown(in.Query)
	options := gamesListOptions(kid, listTitle(in.Title, in.Query, hideByDefault(cfg), in.Unified), items, bios, s.menu.name)
	options.StatusBar = s.statusBar()
	s.prepareBoxArt(cfg, games, items, &options)
	defer s.covers.stop()
	cursor := listCursor{}
	if in.GameID != 0 {
		cursor = listCursor{index: cursorIndex(games, in.GameID), position: s.gamesPosition}
	}
	cursor.apply(&options)

	sel, err := showList(options)
	s.covers.stop()
	if errors.Is(err, gaba.ErrCancelled) {
		if q, ok := clearLast(in.Query, hideByDefault(cfg), in.Unified); ok {
			return Outcome{Kind: OutcomeRetry, Query: q, Title: in.Title, Unified: in.Unified}, nil
		}
		return Outcome{Kind: OutcomeBack}, nil
	}
	if err != nil {
		return nil, err
	}
	s.gamesPosition = sel.VisiblePosition
	next := func(kind OutcomeKind, gameID int) Outcome {
		return Outcome{Kind: kind, Query: in.Query, Title: in.Title, GameID: gameID, Unified: in.Unified}
	}
	switch sel.Action {
	case gaba.ListActionTriggered:
		return next(OutcomeSearch, highlighted(sel)), nil
	case gaba.ListActionSecondaryTriggered:
		return next(OutcomeFilters, highlighted(sel)), nil
	case gaba.ListActionTertiaryTriggered:
		return next(OutcomeBios, highlighted(sel)), nil
	case gaba.ListActionSelected:
		picked := selectedGames(sel)
		switch len(picked) {
		case 0:
			return Outcome{Kind: OutcomeBack}, nil
		case 1:
			return next(OutcomeOpenGame, picked[0].ID), nil
		}
		s.gamesPosition = firstTickedPosition(sel)
		return s.downloadGames(picked, next(OutcomeRetry, picked[0].ID)), nil
	}
	return Outcome{Kind: OutcomeBack}, nil
}

func (s *screens) platformSlugs() map[int]string {
	platforms, err := s.g.Platforms(s.ctx, false)
	if err != nil {
		gaba.GetLogger().Error("unable to load the platform slugs", "error", err)
		return nil
	}
	slugs := make(map[int]string, len(platforms))
	for _, p := range platforms {
		slugs[p.ID] = p.FSSlug
	}
	return slugs
}

func unifiedText(g library.Game, slugs map[int]string, mode config.DownloadedGamesMode, showTags bool) string {
	text := entryText(g, mode, showTags)
	if slug, ok := slugs[g.PlatformID]; ok && slug != "" {
		return "[" + slug + "] " + text
	}
	return text
}

func gamesListOptions(kid bool, title string, items []gaba.MenuItem, bios bool, menuName string) gaba.ListOptions {
	options := gaba.DefaultListOptions(title, items)
	options.UseSmallTitle = true
	options.ActionButton = icons.VirtualButtonX
	options.SecondaryActionButton = icons.VirtualButtonY
	options.OnL1 = func(from int) int { return previousLetter(items, from) }
	options.OnR1 = func(from int) int { return nextLetter(items, from) }
	bios = bios && !kid
	if !kid {
		options.MultiSelectButton = icons.VirtualButtonSelect
		options.SelectAllButton = icons.VirtualButtonR1
		options.DeselectAllButton = icons.VirtualButtonL1
	}
	if bios {
		options.TertiaryActionButton = icons.VirtualButtonMenu
	}
	options.FooterHelpItems = gamesFooter(bios, menuName)
	return options
}

func (s *screens) downloadGames(games []library.Game, redraw Outcome) Outcome {
	jobs := make([]downloadJob, len(games))
	for i, g := range games {
		jobs[i] = gameJob(s.g, g.ID, 0, g.Name)
	}
	report, err := s.runDownloads(jobs)
	if err != nil {
		gaba.GetLogger().Error("the download window closed", "games", len(games), "error", err)
		return redraw
	}
	if s.afterDownloads(report) == OutcomeSignedOut {
		return Outcome{Kind: OutcomeSignedOut}
	}
	return redraw
}

func (s *screens) biosShown(q library.Query) bool {
	if q.Collection != nil {
		return false
	}
	platforms, err := s.g.Platforms(s.ctx, false)
	if err != nil {
		gaba.GetLogger().Error("unable to load the platforms", "platform", q.PlatformID, "error", err)
		return false
	}
	for _, p := range platforms {
		if p.ID == q.PlatformID {
			return showBios(q, p)
		}
	}
	return false
}

func showBios(q library.Query, p library.Platform) bool {
	return q.Collection == nil && p.FirmwareCount > 0
}

func gamesFooter(showBios bool, menuName string) []gaba.FooterHelpItem {
	items := []gaba.FooterHelpItem{footerBack()}
	if showBios {
		items = append(items, footerItem(menuName, "button_bios", "BIOS"))
	}
	return append(items,
		gaba.FooterHelpItem{ButtonName: "Y", HelpText: localize("button_filters", "Filters"), Group: gaba.FooterGroupRight},
		gaba.FooterHelpItem{ButtonName: "X", HelpText: localize("button_search", "Search"), Group: gaba.FooterGroupRight},
	)
}

const miyooL2Keycode = "9"

type menuKey struct {
	name      string
	reachable bool
}

type inputMap struct {
	Keyboard         map[string]int `json:"keyboard_map"`
	ControllerButton map[string]int `json:"controller_button_map"`
	ControllerHat    map[string]int `json:"controller_hat_map"`
	JoystickButton   map[string]int `json:"joystick_button_map"`
	JoystickHat      map[string]int `json:"joystick_hat_map"`
	JoystickAxis     map[string]struct {
		Positive int `json:"positive_button"`
		Negative int `json:"negative_button"`
	} `json:"joystick_axis_map"`
}

func menuButtonFor(fw *firmware.Firmware, customMapping bool) firmware.MenuButton {
	if customMapping {
		return ""
	}
	return fw.Quirks().MenuButton
}

func menuKeyFor(mapping []byte, label firmware.MenuButton) menuKey {
	if label != "" {
		return menuKey{name: string(label), reachable: true}
	}
	named := menuKey{name: localize("button_menu", "Menu"), reachable: true}
	if mapping == nil {
		return named
	}
	var m inputMap
	if err := json.Unmarshal(mapping, &m); err != nil {
		return named
	}
	menu := int(icons.VirtualButtonMenu)
	if m.Keyboard[miyooL2Keycode] == menu {
		return menuKey{name: "L2", reachable: true}
	}
	for _, buttons := range []map[string]int{m.Keyboard, m.ControllerButton, m.ControllerHat, m.JoystickButton, m.JoystickHat} {
		for _, b := range buttons {
			if b == menu {
				return named
			}
		}
	}
	for _, axis := range m.JoystickAxis {
		if axis.Positive == menu || axis.Negative == menu {
			return named
		}
	}
	return menuKey{}
}

func firstTickedPosition(sel *gaba.ListResult) int {
	if len(sel.Selected) == 0 {
		return sel.VisiblePosition
	}
	first := slices.Min(sel.Selected)
	return max(0, first-(sel.Selected[0]-sel.VisiblePosition))
}

func selectedGames(sel *gaba.ListResult) []library.Game {
	indices := slices.Clone(sel.Selected)
	slices.Sort(indices)
	games := make([]library.Game, 0, len(indices))
	for _, i := range indices {
		if g, ok := sel.Items[i].Metadata.(library.Game); ok {
			games = append(games, g)
		}
	}
	return games
}

func afterEmpty(in Outcome, hideDefault bool) Outcome {
	if q, ok := clearLast(in.Query, hideDefault, in.Unified); ok {
		return Outcome{Kind: OutcomeRetry, Query: q, Title: in.Title, Unified: in.Unified}
	}
	return Outcome{Kind: OutcomeBack}
}

func emptyGamesMessage(in Outcome) string {
	if in.Query.Search != "" {
		return localizeWith("games_list_no_results", `No results found for "{{.Query}}"`,
			map[string]any{"Query": in.Query.Search})
	}
	if in.Query.HideDownloaded && len(in.Query.Filters) == 0 && !(in.Unified && in.Query.PlatformID != 0) {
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

func clearLast(q library.Query, hideDefault, unified bool) (library.Query, bool) {
	if q.Search != "" {
		q.Search = ""
		return q, true
	}
	if narrowed(q, hideDefault, unified) {
		return resetFilters(q, hideDefault, unified), true
	}
	return q, false
}

func narrowed(q library.Query, hideDefault, unified bool) bool {
	return len(q.Filters) > 0 || q.HideDownloaded != hideDefault || (unified && q.PlatformID != 0)
}

func resetFilters(q library.Query, hideDefault, unified bool) library.Query {
	q.Filters = nil
	q.HideDownloaded = hideDefault
	if unified {
		q.PlatformID = 0
	}
	return q
}

func entryText(g library.Game, mode config.DownloadedGamesMode, showTags bool) string {
	nested := g.Versions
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
	if showTags {
		return prefix + taggedName(g)
	}
	return prefix + g.Name
}

func taggedName(g library.Game) string {
	name := g.Name
	for _, tag := range library.FileTags(g.FileName) {
		if !strings.Contains(g.Name, tag) {
			name += " " + tag
		}
	}
	return name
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
