package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
)

func footerItem(button, msgID, fallback string) gaba.FooterHelpItem {
	return gaba.FooterHelpItem{
		ButtonName: button,
		HelpText:   localize(msgID, fallback),
	}
}

func FooterContinue() gaba.FooterHelpItem { return footerItem("A", "button_continue", "Continue") }
func FooterDownload() gaba.FooterHelpItem { return footerItem("A", "button_download", "Download") }
func FooterSelect() gaba.FooterHelpItem   { return footerItem("A", "button_select", "Select") }
func FooterBack() gaba.FooterHelpItem     { return footerItem("B", "button_back", "Back") }
func FooterCancel() gaba.FooterHelpItem   { return footerItem("B", "button_cancel", "Cancel") }
func FooterQuit() gaba.FooterHelpItem     { return footerItem("B", "button_quit", "Quit") }

func FooterSave() gaba.FooterHelpItem {
	return footerItem(icons.Start, "button_save", "Save")
}

// FooterApply is Start on a filters screen, which applies rather than saves.
func FooterApply() gaba.FooterHelpItem {
	return footerItem(icons.Start, "button_apply", "Apply")
}

func FooterCycle() gaba.FooterHelpItem {
	return footerItem(icons.LeftRight, "button_cycle", "Cycle")
}

func ContinueFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{FooterContinue()}
}

func OptionsListFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{FooterCancel(), FooterCycle(), FooterSave()}
}
