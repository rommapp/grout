package ui

import (
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

type settingsEntryKey string

const (
	settingsEntryGeneral     settingsEntryKey = "general"
	settingsEntryCollections settingsEntryKey = "collections"
	settingsEntrySaveSync    settingsEntryKey = "save_sync"
	settingsEntryMappings    settingsEntryKey = "directory_mappings"
	settingsEntryTools       settingsEntryKey = "tools"
	settingsEntryAdvanced    settingsEntryKey = "advanced"
	settingsEntryInfo        settingsEntryKey = "info"
)

type settingsEntry struct {
	key     settingsEntryKey
	label   string
	outcome OutcomeKind
}

func settingsEntries(syncAvailable bool) []settingsEntry {
	entries := []settingsEntry{
		{settingsEntryGeneral, localize("settings_general", "General"), OutcomeOpenGeneral},
		{settingsEntryCollections, localize("settings_collections", "Collections Settings"), OutcomeOpenCollectionsSettings},
	}
	if syncAvailable {
		entries = append(entries, settingsEntry{settingsEntrySaveSync, localize("settings_save_sync", "Save Sync"), OutcomeOpenSaveSync})
	}
	return append(entries, []settingsEntry{
		{settingsEntryMappings, localize("settings_edit_mappings", "Directory Mappings"), OutcomeOpenMappings},
		{settingsEntryTools, localize("settings_tools", "Tools"), OutcomeOpenTools},
		{settingsEntryAdvanced, localize("settings_advanced", "Advanced"), OutcomeOpenAdvanced},
		{settingsEntryInfo, localize("settings_info", "Grout Info"), OutcomeOpenInfo},
	}...)
}

func settingsRootFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerBack(), footerSelect()}
}

func (s *screens) settings(any) (any, error) {
	entries := settingsEntries(s.syncAvailable())
	items := make([]gaba.MenuItem, len(entries))
	for i, e := range entries {
		items[i] = gaba.MenuItem{Text: e.label, Metadata: e}
	}
	options := gaba.DefaultListOptions(localize("settings_title", "Settings"), items)
	options.UseSmallTitle = true
	options.FooterHelpItems = settingsRootFooter()
	options.StatusBar = s.statusBar()
	s.settingsCursor.apply(&options)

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
	s.settingsCursor = cursorOf(sel)
	if e, ok := sel.Items[sel.Selected[0]].Metadata.(settingsEntry); ok {
		return Outcome{Kind: e.outcome}, nil
	}
	return Outcome{Kind: OutcomeBack}, nil
}
