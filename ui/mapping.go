package ui

import (
	"context"
	"errors"
	"path"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
)

type mappingStatus string

const (
	mappingStatusAll      mappingStatus = "all"
	mappingStatusMapped   mappingStatus = "mapped"
	mappingStatusUnmapped mappingStatus = "unmapped"
)

type mappingFilter struct {
	Status    mappingStatus
	WithGames bool
}

type mappingFilterRow string

const (
	mappingFilterRowStatus    mappingFilterRow = "status"
	mappingFilterRowWithGames mappingFilterRow = "with_games"
)

type noMappingRow struct{}

func isMapped(c grout.MappingChoice) bool {
	if c.Selected < 0 || c.Selected >= len(c.Options) {
		return false
	}
	o := c.Options[c.Selected]
	return o.Kind != grout.MappingSkip && !(o.Kind == grout.MappingCustom && o.RelativePath == "")
}

func visibleMappings(all []grout.MappingChoice, f mappingFilter) []grout.MappingChoice {
	var out []grout.MappingChoice
	for _, c := range all {
		if f.WithGames && c.RomCount <= 0 {
			continue
		}
		switch f.Status {
		case mappingStatusMapped:
			if !isMapped(c) {
				continue
			}
		case mappingStatusUnmapped:
			if isMapped(c) {
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func mappingOptionLabel(o grout.MappingOption) string {
	switch o.Kind {
	case grout.MappingFolder:
		return localizeWith("platform_mapping_path_prefix", "/{{.Name}}", map[string]any{"Name": path.Base(o.RelativePath)})
	case grout.MappingCreate:
		return localizeWith("platform_mapping_create", "Create '{{.Name}}'", map[string]any{"Name": path.Base(o.RelativePath)})
	case grout.MappingCustom:
		if o.RelativePath == "" {
			return localize("platform_mapping_custom", "Custom...")
		}
		return o.RelativePath
	}
	return localize("common_skip", "Skip")
}

func mappingPicks(all []grout.MappingChoice) []grout.MappingPick {
	var picks []grout.MappingPick
	for _, c := range all {
		if !isMapped(c) {
			continue
		}
		picks = append(picks, grout.MappingPick{FSSlug: c.FSSlug, Slug: c.Slug, RelativePath: c.Options[c.Selected].RelativePath})
	}
	return picks
}

func mappingItems(visible []grout.MappingChoice) []gaba.ItemWithOptions {
	if len(visible) == 0 {
		return []gaba.ItemWithOptions{{
			Item:    gaba.MenuItem{Text: localize("platform_mapping_no_results", "No matching platforms found. Press Y to filter."), Metadata: noMappingRow{}},
			Options: []gaba.Option{{DisplayName: "", Value: ""}},
		}}
	}
	items := make([]gaba.ItemWithOptions, 0, len(visible))
	for _, c := range visible {
		options := make([]gaba.Option, len(c.Options))
		for i, o := range c.Options {
			options[i] = gaba.Option{DisplayName: mappingOptionLabel(o), Value: o.RelativePath}
			if o.Kind == grout.MappingCustom {
				options[i].Type = gaba.OptionTypeKeyboard
				options[i].KeyboardPrompt = o.RelativePath
			}
		}
		items = append(items, gaba.ItemWithOptions{
			Item:           gaba.MenuItem{Text: c.Name, Metadata: c.FSSlug},
			Options:        options,
			SelectedOption: c.Selected,
		})
	}
	return items
}

func applyMappingItems(all []grout.MappingChoice, items []gaba.ItemWithOptions) {
	for _, item := range items {
		slug, ok := item.Item.Metadata.(string)
		if !ok {
			continue
		}
		for i := range all {
			c := &all[i]
			if c.FSSlug != slug || item.SelectedOption < 0 || item.SelectedOption >= len(c.Options) {
				continue
			}
			c.Selected = item.SelectedOption
			for j, o := range c.Options {
				if o.Kind != grout.MappingCustom || j >= len(item.Options) {
					continue
				}
				typed, _ := item.Options[j].Value.(string)
				c.Options[j].RelativePath = typed
			}
		}
	}
}

func mappingCursor(visible []grout.MappingChoice, fsSlug string) int {
	for i, c := range visible {
		if fsSlug != "" && c.FSSlug == fsSlug {
			return i
		}
	}
	return 0
}

func mappingFilterItems(f mappingFilter) []gaba.ItemWithOptions {
	status := []gaba.Option{
		{DisplayName: localize("settings_mapping_status_all", "All"), Value: mappingStatusAll},
		{DisplayName: localize("settings_mapping_status_mapped", "Mapped"), Value: mappingStatusMapped},
		{DisplayName: localize("settings_mapping_status_unmapped", "Unmapped"), Value: mappingStatusUnmapped},
	}
	games := []gaba.Option{
		{DisplayName: localize("common_false", "False"), Value: false},
		{DisplayName: localize("common_true", "True"), Value: true},
	}
	return []gaba.ItemWithOptions{
		{
			Item:           gaba.MenuItem{Text: localize("settings_mapping_status", "Mapping Status"), Metadata: mappingFilterRowStatus},
			Options:        status,
			SelectedOption: optionIndex(status, f.Status),
		},
		{
			Item:           gaba.MenuItem{Text: localize("settings_only_show_platforms_with_games", "Only Platforms with Games"), Metadata: mappingFilterRowWithGames},
			Options:        games,
			SelectedOption: optionIndex(games, f.WithGames),
		},
	}
}

func mappingFilterFrom(items []gaba.ItemWithOptions) mappingFilter {
	f := mappingFilter{Status: mappingStatusAll}
	for _, item := range items {
		if item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			continue
		}
		value := item.Options[item.SelectedOption].Value
		switch item.Item.Metadata {
		case mappingFilterRowStatus:
			if v, ok := value.(mappingStatus); ok {
				f.Status = v
			}
		case mappingFilterRowWithGames:
			f.WithGames, _ = value.(bool)
		}
	}
	return f
}

func (s *screens) mapping(any) (any, error) {
	var m grout.Mapping
	for {
		res := process(s.ctx, localizeWith("games_list_loading", "Loading {{.Name}}...", map[string]any{"Name": "RomM"}),
			gaba.ProcessMessageOptions{ShowThemeBackground: true}, s.g.MappingChoices)
		if !res.done {
			return Outcome{Kind: OutcomeQuit}, nil
		}
		if res.err == nil {
			m = res.value
			break
		}
		if s.stopped() {
			return nil, res.err
		}
		kind, err := s.loadFailed(res.err, choice{label: localize("common_skip", "Skip"), kind: OutcomeSkipped})
		if err != nil {
			return nil, err
		}
		if kind != OutcomeRetry {
			return Outcome{Kind: kind}, nil
		}
	}
	if !m.RomsFound {
		_, err := gaba.ConfirmationMessage(
			localize("platform_mapping_directory_not_found", "ROM Directory Could Not Be Found!"),
			[]gaba.FooterHelpItem{footerBack()}, gaba.MessageOptions{})
		if err != nil && !errors.Is(err, gaba.ErrCancelled) {
			return nil, err
		}
		return Outcome{Kind: OutcomeSkipped}, nil
	}
	return s.drawMapping(m.Platforms)
}

func (s *screens) drawMapping(all []grout.MappingChoice) (any, error) {
	filter := mappingFilter{Status: mappingStatusAll}
	selected, start := 0, 0
	for {
		visible := visibleMappings(all, filter)
		items := mappingItems(visible)
		result, err := gaba.OptionsList(localize("platform_mapping_title", "Rom Directory Mapping"), gaba.OptionListSettings{
			InitialSelectedIndex:  selected,
			VisibleStartIndex:     start,
			FooterHelpItems:       mappingFooter(),
			DisableBackButton:     true,
			StatusBar:             s.statusBar(),
			ListPickerButton:      icons.VirtualButtonA,
			SecondaryActionButton: icons.VirtualButtonY,
		}, items)
		if err != nil {
			return nil, err
		}
		applyMappingItems(all, result.Items)
		switch result.Action {
		case gaba.ListActionSecondaryTriggered:
			focused := ""
			if result.Selected >= 0 && result.Selected < len(visible) {
				focused = visible[result.Selected].FSSlug
			}
			filter = s.mappingFilterMenu(filter)
			selected = mappingCursor(visibleMappings(all, filter), focused)
			start = max(0, selected-(result.Selected-result.VisibleStartIndex))
		case gaba.ListActionConfirmed:
			kind, leave, err := s.saveMappings(all)
			if err != nil {
				return nil, err
			}
			if leave {
				return Outcome{Kind: kind}, nil
			}
			selected, start = max(result.Selected, 0), result.VisibleStartIndex
		default:
			selected, start = max(result.Selected, 0), result.VisibleStartIndex
		}
	}
}

func (s *screens) saveMappings(all []grout.MappingChoice) (OutcomeKind, bool, error) {
	picks := mappingPicks(all)
	for {
		res := process(s.ctx, "", gaba.ProcessMessageOptions{ShowThemeBackground: true}, func(ctx context.Context) (struct{}, error) {
			return struct{}{}, s.g.SaveMappings(ctx, picks)
		})
		switch {
		case !res.done:
			return OutcomeQuit, true, nil
		case res.err == nil:
			return OutcomeSaved, true, nil
		case s.stopped():
			return "", false, res.err
		case grout.CodeOf(res.err) == grout.CodeBadRequest:
			gaba.GetLogger().Error("rejected a ROM folder mapping", "error", res.err)
			showMessage(unexpectedMessage())
			return "", false, nil
		}
		kind, err := s.loadFailed(res.err, choice{label: localize("common_skip", "Skip"), kind: OutcomeSkipped})
		if err != nil {
			return "", false, err
		}
		if kind != OutcomeRetry {
			return kind, true, nil
		}
	}
}

func mappingFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{
		footerCycle(),
		footerSelect(),
		footerItem("Y", "button_filters", "Filters"),
		footerItem(icons.Start, "button_save", "Save"),
	}
}

func (s *screens) mappingFilterMenu(current mappingFilter) mappingFilter {
	draft := current
	for {
		result, err := gaba.OptionsList(localize("game_filters_title", "Filters"), gaba.OptionListSettings{
			FooterHelpItems: []gaba.FooterHelpItem{
				footerCancel(),
				footerCycle(),
				footerItem("X", "button_reset", "Reset"),
				footerItem(icons.Start, "button_apply", "Apply"),
			},
			StatusBar:        s.statusBar(),
			ListPickerButton: icons.VirtualButtonA,
			ActionButton:     icons.VirtualButtonX,
			UseSmallTitle:    true,
		}, mappingFilterItems(draft))
		if err != nil {
			return current
		}
		if result.Action == gaba.ListActionTriggered {
			draft = mappingFilter{Status: mappingStatusAll}
			continue
		}
		if result.Action != gaba.ListActionConfirmed {
			return current
		}
		return mappingFilterFrom(result.Items)
	}
}
