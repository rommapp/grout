package ui

import (
	"slices"
	"testing"
)

func TestSettingsRows(t *testing.T) {
	got := settingsEntries(false)
	want := []struct {
		key     settingsEntryKey
		label   string
		outcome OutcomeKind
	}{
		{"general", "General", OutcomeOpenGeneral},
		{"collections", "Collections Settings", OutcomeOpenCollectionsSettings},
		{"directory_mappings", "Directory Mappings", OutcomeOpenMappings},
		{"tools", "Tools", OutcomeOpenTools},
		{"advanced", "Advanced", OutcomeOpenAdvanced},
		{"info", "Grout Info", OutcomeOpenInfo},
	}
	if len(got) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].key != w.key || got[i].label != w.label || got[i].outcome != w.outcome {
			t.Errorf("row %d = %+v, want %+v", i, got[i], w)
		}
	}
}

func TestSettingsEntriesSaveSync(t *testing.T) {
	keys := func(entries []settingsEntry) []settingsEntryKey {
		var out []settingsEntryKey
		for _, e := range entries {
			out = append(out, e.key)
		}
		return out
	}
	got := settingsEntries(true)
	want := []settingsEntryKey{"general", "collections", "save_sync", "directory_mappings", "tools", "advanced", "info"}
	if !slices.Equal(keys(got), want) {
		t.Fatalf("keys = %v, want %v", keys(got), want)
	}
	if got[2].label != "Save Sync" || got[2].outcome != OutcomeOpenSaveSync {
		t.Errorf("save sync entry = %+v", got[2])
	}
	if slices.Contains(keys(settingsEntries(false)), settingsEntrySaveSync) {
		t.Error("save sync shown without sync")
	}
}

func TestSettingsFooter(t *testing.T) {
	got := settingsRootFooter()
	if len(got) != 2 || got[0].ButtonName != "B" || got[0].HelpText != "Back" || got[1].ButtonName != "A" || got[1].HelpText != "Select" {
		t.Fatalf("got %+v", got)
	}
}

func TestNoPlatformsFooter(t *testing.T) {
	got := noPlatformsFooter(false)
	if len(got) != 2 || got[0].ButtonName != "B" || got[0].HelpText != "Quit" || got[1].ButtonName != "X" || got[1].HelpText != "Settings" {
		t.Fatalf("got %+v", got)
	}
}
