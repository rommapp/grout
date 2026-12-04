package ui

import (
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/library"
)

type pickedPlatform struct {
	platform library.Platform
	games    []library.Game
}

func pickerOptions(found []pickedPlatform, confirm string) gaba.ListOptions {
	items := make([]gaba.MenuItem, 0, len(found))
	for _, entry := range found {
		items = append(items, gaba.MenuItem{
			Text: localizeWith("platform_picker_row", "{{.Name}} ({{.Count}})",
				map[string]any{"Name": entry.platform.Name, "Count": len(entry.games)}),
			Selected: true,
			Metadata: entry,
		})
	}
	options := gaba.DefaultListOptions(localize("artwork_sync_select_platforms", "Select Platforms"), items)
	options.UseSmallTitle = true
	options.InitialMultiSelectMode = true
	options.FooterHelpItems = []gaba.FooterHelpItem{
		footerBack(),
		{ButtonName: icons.Start, HelpText: confirm, IsConfirmButton: true},
	}
	return options
}

func pickedFrom(items []gaba.MenuItem, selected []int) []pickedPlatform {
	picked := make([]pickedPlatform, 0, len(selected))
	for _, i := range selected {
		if i < 0 || i >= len(items) {
			continue
		}
		if p, ok := items[i].Metadata.(pickedPlatform); ok {
			picked = append(picked, p)
		}
	}
	return picked
}

func pickPlatforms(found []pickedPlatform, confirm string) ([]pickedPlatform, bool, error) {
	result, err := gaba.List(pickerOptions(found, confirm))
	if errors.Is(err, gaba.ErrCancelled) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if result.Action != gaba.ListActionSelected {
		return nil, false, nil
	}
	picked := pickedFrom(result.Items, result.Selected)
	return picked, len(picked) > 0, nil
}
