package ui

import (
	"errors"
	"grout/catalog"
	"grout/romm"
	"grout/settings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	buttons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
)

type PlatformSelectionInput struct {
	Platforms            *[]romm.Platform // Pointer to allow dynamic updates from state
	QuitOnBack           bool
	ShowCollections      bool
	ShowSaveSync         bool
	LastSelectedIndex    int
	LastSelectedPosition int
}

type PlatformSelectionOutput struct {
	Action               PlatformSelectionAction
	SelectedPlatform     romm.Platform
	LastSelectedIndex    int
	LastSelectedPosition int
	ReorderedPlatforms   []romm.Platform
}

type PlatformSelectionScreen struct{}

func NewPlatformSelectionScreen() *PlatformSelectionScreen {
	return &PlatformSelectionScreen{}
}

func (s *PlatformSelectionScreen) Draw(input PlatformSelectionInput) (PlatformSelectionOutput, error) {
	output := PlatformSelectionOutput{
		Action:               PlatformSelectionActionQuit,
		LastSelectedIndex:    input.LastSelectedIndex,
		LastSelectedPosition: input.LastSelectedPosition,
	}

	// With collections there is still something to list.
	if (input.Platforms == nil || len(*input.Platforms) == 0) && !input.ShowCollections {
		output.Action = s.explainNoPlatforms(input)
		return output, nil
	}
	var platforms []romm.Platform
	if input.Platforms != nil {
		platforms = *input.Platforms
	}

	var menuItems []gaba.MenuItem

	// Collections sit above the platforms and stay there, so the row is not
	// draggable and carries a marker of its own rather than a platform with a
	// reserved slug that a real one could take.
	if input.ShowCollections {
		menuItems = append(menuItems, gaba.MenuItem{
			Text:           localize("platform_selection_collections", "Collections"),
			Metadata:       collectionsRow{},
			NotReorderable: true,
		})
	}

	for _, platform := range platforms {
		menuItems = append(menuItems, gaba.MenuItem{Text: platform.Name, Metadata: platform})
	}

	var footerItems []gaba.FooterHelpItem
	if input.QuitOnBack {
		footerItems = []gaba.FooterHelpItem{}
		if !settings.IsKidModeEnabled() {
			footerItems = append(footerItems, gaba.FooterHelpItem{
				ButtonName: "X",
				HelpText:   localize("button_settings", "Settings"),
			})

			if input.ShowSaveSync {
				footerItems = append(footerItems, gaba.FooterHelpItem{
					ButtonName: "Y",
					HelpText:   localize("button_sync", "Sync"),
				})
			}
		} else {
			footerItems = append(footerItems, gaba.FooterHelpItem{
				ButtonName: "B",
				HelpText:   localize("button_quit", "Quit"),
			})
		}
		footerItems = append(footerItems, gaba.FooterHelpItem{ButtonName: "A", HelpText: localize("button_select", "Select")})
	} else {
		footerItems = []gaba.FooterHelpItem{
			{ButtonName: "B", HelpText: localize("button_back", "Back")},
			{ButtonName: "A", HelpText: localize("button_select", "Select")},
		}
	}

	options := gaba.DefaultListOptions("Grout", menuItems)
	if !settings.IsKidModeEnabled() {
		options.ActionButton = buttons.VirtualButtonX
		if input.ShowSaveSync {
			options.SecondaryActionButton = buttons.VirtualButtonY
		}
	}
	options.ReorderButton = buttons.VirtualButtonSelect
	options.FooterHelpItems = footerItems
	options.SelectedIndex = input.LastSelectedIndex
	options.VisibleStartIndex = max(0, input.LastSelectedIndex-input.LastSelectedPosition)

	options.StatusBar = StatusBar()

	sel, err := gaba.List(options)

	// Read the order back before handling the error, so dragging the list and
	// then pressing B still saves what was dragged.
	if sel != nil {
		output.ReorderedPlatforms = catalog.Reordered(platforms, shownPlatforms(sel.Items))
	}

	if err != nil {
		if errors.Is(err, gaba.ErrCancelled) {
			output.Action = PlatformSelectionActionQuit
			return output, nil
		}
		return output, err
	}

	switch sel.Action {
	case gaba.ListActionSelected:
		output.LastSelectedIndex = sel.Selected[0]
		output.LastSelectedPosition = sel.VisiblePosition

		platform, isPlatform := sel.Items[sel.Selected[0]].Metadata.(romm.Platform)
		if !isPlatform {
			output.Action = PlatformSelectionActionCollections
			return output, nil
		}

		output.SelectedPlatform = platform
		output.Action = PlatformSelectionActionSelected
		return output, nil

	case gaba.ListActionTriggered:
		if input.QuitOnBack {
			output.Action = PlatformSelectionActionSettings
			return output, nil
		}

	case gaba.ListActionSecondaryTriggered:
		output.LastSelectedIndex = sel.Selected[0]
		output.LastSelectedPosition = sel.VisiblePosition
		output.Action = PlatformSelectionActionSaveSync
		return output, nil
	}

	output.Action = PlatformSelectionActionQuit
	return output, nil
}

// collectionsRow marks the Collections entry, which is not a platform.
type collectionsRow struct{}

// shownPlatforms is the platforms in the order the list now holds them,
// skipping anything that is not one.
func shownPlatforms(items []gaba.MenuItem) []romm.Platform {
	platforms := make([]romm.Platform, 0, len(items))
	for _, item := range items {
		if platform, ok := item.Metadata.(romm.Platform); ok {
			platforms = append(platforms, platform)
		}
	}
	return platforms
}

// explainNoPlatforms says why the list is empty rather than quitting on an
// empty screen, and offers Settings, where the mappings are.
func (s *PlatformSelectionScreen) explainNoPlatforms(input PlatformSelectionInput) PlatformSelectionAction {
	logger := gaba.GetLogger()
	logger.Debug("No platforms to list")

	message := localize("platform_selection_none", "None of your mapped platforms have games in RomM.")
	offerSettings := input.QuitOnBack && !settings.IsKidModeEnabled()
	if !offerSettings {
		gaba.ConfirmationMessage(message, []gaba.FooterHelpItem{FooterQuit()}, gaba.MessageOptions{})
		return PlatformSelectionActionQuit
	}

	_, err := gaba.ConfirmationMessage(
		message+"\n"+localize("platform_selection_none_hint", "Check your directory mappings in Settings."),
		[]gaba.FooterHelpItem{FooterQuit(), {ButtonName: "X", HelpText: localize("button_settings", "Settings")}},
		gaba.MessageOptions{ConfirmButton: buttons.VirtualButtonX},
	)
	if err != nil {
		return PlatformSelectionActionQuit
	}

	logger.Debug("No platforms, opening settings")
	return PlatformSelectionActionSettings
}
