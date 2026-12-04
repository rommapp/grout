package ui

import (
	"errors"
	"slices"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

type downloadedRow struct{}

type platformRow struct{}

var filterPlatforms = (*grout.Grout).CollectionPlatforms

func filterDims() []library.Dim {
	return []library.Dim{
		library.DimGenre,
		library.DimFranchise,
		library.DimCompany,
		library.DimGameMode,
		library.DimRegion,
		library.DimLanguage,
		library.DimAgeRating,
		library.DimTag,
	}
}

func filterLabel(d library.Dim) string {
	switch d {
	case library.DimGenre:
		return localize("filter_genre", "Genre")
	case library.DimFranchise:
		return localize("filter_franchise", "Franchise")
	case library.DimCompany:
		return localize("filter_company", "Company")
	case library.DimGameMode:
		return localize("filter_game_mode", "Game Mode")
	case library.DimRegion:
		return localize("filter_region", "Region")
	case library.DimLanguage:
		return localize("filter_language", "Language")
	case library.DimAgeRating:
		return localize("filter_age_rating", "Age Rating")
	case library.DimTag:
		return localize("filter_tag", "Tag")
	}
	return string(d)
}

func (s *screens) filters(input any) (any, error) {
	in := outcomeOf(input)
	cancelled := cancelFilters(in, hideByDefault(s.g.Settings()))
	var items []gaba.ItemWithOptions
	for {
		var err error
		items, err = s.filterItems(in.Query, in.Unified)
		if err == nil {
			break
		}
		if s.stopped() {
			return nil, err
		}
		kind, err := s.loadFailed(err, choice{label: localize("button_back", "Back"), kind: OutcomeCancelled})
		if err != nil {
			return nil, err
		}
		if kind != OutcomeRetry {
			return leaveFilters(in), nil
		}
	}
	s.wireNarrowing(in.Query, items)

	result, err := gaba.OptionsList(localize("game_filters_title", "Filters"), gaba.OptionListSettings{
		FooterHelpItems: []gaba.FooterHelpItem{
			footerCancel(),
			footerCycle(),
			footerItem(icons.Start, "button_apply", "Apply"),
		},
		StatusBar:        s.statusBar(),
		UseSmallTitle:    true,
		ListPickerButton: icons.VirtualButtonA,
	}, items)
	if errors.Is(err, gaba.ErrCancelled) {
		return cancelled, nil
	}
	if err != nil {
		return nil, err
	}
	if result.Action != gaba.ListActionConfirmed {
		return cancelled, nil
	}
	q := appliedQuery(in.Query, result.Items, hideChosen(result.Items))
	return Outcome{Kind: OutcomeApplied, Query: q, Title: in.Title, Unified: in.Unified}, nil
}

func leaveFilters(in Outcome) Outcome {
	return Outcome{Kind: OutcomeCancelled, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
}

func cancelFilters(in Outcome, hideDefault bool) Outcome {
	q := resetFilters(in.Query, hideDefault, in.Unified)
	return Outcome{Kind: OutcomeCancelled, Query: q, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
}

func (s *screens) filterItems(q library.Query, unified bool) ([]gaba.ItemWithOptions, error) {
	items := []gaba.ItemWithOptions{downloadedItem(q.HideDownloaded)}
	if unified && q.Collection != nil {
		platforms, err := filterPlatforms(s.g, s.ctx, *q.Collection)
		if err != nil {
			return nil, err
		}
		if len(platforms) > 0 {
			items = append(items, platformItem(platforms, q.PlatformID))
		}
	}
	for _, d := range filterDims() {
		options, err := s.filterOptions(q, d)
		if err != nil {
			return nil, err
		}
		if len(options) <= 1 {
			continue
		}
		items = append(items, gaba.ItemWithOptions{
			Item:           gaba.MenuItem{Text: filterLabel(d), Metadata: d},
			Options:        options,
			SelectedOption: optionIndex(options, chosenValue(q.Filters[d])),
		})
	}
	return items, nil
}

func (s *screens) filterOptions(q library.Query, d library.Dim) ([]gaba.Option, error) {
	values, err := s.g.FilterValues(s.ctx, q, d)
	if err != nil {
		return nil, err
	}
	options := make([]gaba.Option, 0, len(values)+1)
	options = append(options, gaba.Option{DisplayName: localize("filter_all", "All"), Value: ""})
	for _, v := range values {
		options = append(options, gaba.Option{DisplayName: v, Value: v})
	}
	return options, nil
}

func platformItem(platforms []library.Platform, chosen int) gaba.ItemWithOptions {
	options := make([]gaba.Option, 0, len(platforms)+1)
	options = append(options, gaba.Option{DisplayName: localize("filter_all", "All"), Value: 0})
	for _, p := range platforms {
		options = append(options, gaba.Option{DisplayName: p.Name, Value: p.ID})
	}
	return gaba.ItemWithOptions{
		Item:           gaba.MenuItem{Text: localize("filter_platform", "Platform"), Metadata: platformRow{}},
		Options:        options,
		SelectedOption: optionIndex(options, chosen),
	}
}

func (s *screens) wireNarrowing(base library.Query, items []gaba.ItemWithOptions) {
	var rows []int
	platform := -1
	for i, item := range items {
		switch item.Item.Metadata.(type) {
		case library.Dim:
			rows = append(rows, i)
		case platformRow:
			platform = i
		}
	}
	if len(rows) == 0 || (len(rows) == 1 && platform < 0) {
		return
	}
	var callbackFor func(int) func(any)
	callbackFor = func(changed int) func(any) {
		return func(any) {
			q := appliedQuery(base, items, false)
			for _, i := range rows {
				if i == changed {
					continue
				}
				d, _ := items[i].Item.Metadata.(library.Dim)
				options, err := s.filterOptions(q, d)
				if err != nil {
					gaba.GetLogger().Error("unable to narrow a filter", "dim", string(d), "error", err)
					continue
				}
				for j := range options {
					options[j].OnUpdate = callbackFor(i)
				}
				keepSelection(&items[i], options)
				q = appliedQuery(base, items, false)
			}
		}
	}
	triggers := slices.Clone(rows)
	if platform >= 0 {
		triggers = append(triggers, platform)
	}
	for _, i := range triggers {
		callback := callbackFor(i)
		for j := range items[i].Options {
			items[i].Options[j].OnUpdate = callback
		}
	}
}

func keepSelection(item *gaba.ItemWithOptions, options []gaba.Option) {
	current := selectedValue(*item)
	item.Options = options
	item.SelectedOption = 0
	if current != "" {
		item.SelectedOption = optionIndex(options, current)
	}
}

func downloadedItem(hide bool) gaba.ItemWithOptions {
	options := []gaba.Option{
		{DisplayName: localize("common_show", "Show"), Value: true},
		{DisplayName: localize("common_hide", "Hide"), Value: false},
	}
	return gaba.ItemWithOptions{
		Item:           gaba.MenuItem{Text: localize("filter_downloaded", "Downloaded Games"), Metadata: downloadedRow{}},
		Options:        options,
		SelectedOption: optionIndex(options, !hide),
	}
}

func chosenValue(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	return ""
}

func selectedValue(item gaba.ItemWithOptions) string {
	if item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
		return ""
	}
	v, _ := item.Options[item.SelectedOption].Value.(string)
	return v
}

func chosenValues(items []gaba.ItemWithOptions) map[library.Dim]string {
	values := map[library.Dim]string{}
	for _, item := range items {
		if d, ok := item.Item.Metadata.(library.Dim); ok {
			values[d] = selectedValue(item)
		}
	}
	return values
}

func hideChosen(items []gaba.ItemWithOptions) bool {
	for _, item := range items {
		if _, ok := item.Item.Metadata.(downloadedRow); !ok {
			continue
		}
		if item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			return false
		}
		show, ok := item.Options[item.SelectedOption].Value.(bool)
		return ok && !show
	}
	return false
}

func appliedQuery(base library.Query, items []gaba.ItemWithOptions, hide bool) library.Query {
	q := chosenQuery(base, chosenValues(items), hide)
	for _, item := range items {
		if _, ok := item.Item.Metadata.(platformRow); !ok {
			continue
		}
		q.PlatformID = 0
		if item.SelectedOption >= 0 && item.SelectedOption < len(item.Options) {
			q.PlatformID, _ = item.Options[item.SelectedOption].Value.(int)
		}
	}
	return q
}

func chosenQuery(base library.Query, values map[library.Dim]string, hide bool) library.Query {
	q := base
	q.HideDownloaded = hide
	q.Filters = nil
	for d, v := range values {
		if v == "" {
			continue
		}
		if q.Filters == nil {
			q.Filters = map[library.Dim][]string{}
		}
		q.Filters[d] = []string{v}
	}
	return q
}

func optionIndex(options []gaba.Option, value any) int {
	for i, o := range options {
		if o.Value == value {
			return i
		}
	}
	return 0
}
