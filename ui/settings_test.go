package ui

import "testing"

func TestSettingsRows(t *testing.T) {
	got := settingsEntries()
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
