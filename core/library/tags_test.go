package library

import (
	"reflect"
	"testing"

	"github.com/rommapp/grout/core/romm"
)

func TestFileTags(t *testing.T) {
	cases := []struct {
		name string
		file string
		want []string
	}{
		{"no tags", "Sonic.md", nil},
		{"empty", "", nil},
		{"region only", "Sonic (USA).md", nil},
		{"region combination", "Sonic (USA, Europe).md", nil},
		{"world", "Tetris (World).gb", nil},
		{"japan", "Mother 3 (Japan).gba", nil},
		{"goodtools region codes", "Sonic (U) (JUE) [!].md", []string{"[!]"}},
		{"region case insensitive", "Sonic (usa).md", nil},
		{"square translation", "Chrono Trigger (USA) [T+Por].sfc", []string{"[T+Por]"}},
		{"round translation", "Mother 3 (Japan) (Translated En).gba", []string{"(Translated En)"}},
		{"revision and version", "Zelda (USA) (Rev 1) (v1.1).sfc", []string{"(Rev 1)", "(v1.1)"}},
		{"hack", "Super Mario World (USA) [Hack by Someone].sfc", []string{"[Hack by Someone]"}},
		{"file order kept", "Sonic [!] (USA, Europe) (Rev 1).md", []string{"[!]", "(Rev 1)"}},
		{"region mixed with other words", "Game (USA Beta).nes", []string{"(USA Beta)"}},
		{"language tag kept", "Game (Europe) (En,Fr,De).nes", []string{"(En,Fr,De)"}},
		{"empty group skipped", "Game () [].nes", nil},
		{"no extension", "Chrono Trigger (USA) [T+Por]", []string{"[T+Por]"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FileTags(c.file); !reflect.DeepEqual(got, c.want) {
				t.Errorf("FileTags(%q) = %q, want %q", c.file, got, c.want)
			}
		})
	}
}

func TestGamesFileName(t *testing.T) {
	single := gameRom(1, 1, "Chrono Trigger", "", nil, []string{"USA"})
	single.FSName = "Chrono Trigger (USA) [T+Por].sfc"
	single.FSNameNoExt = "Chrono Trigger (USA) [T+Por]"
	single.Files = []romm.RomFile{{ID: 10, FileName: "Chrono Trigger (USA) [T+Por].sfc"}}

	nested := gameRom(2, 1, "Earthbound", "", nil, []string{"USA"})
	nested.FSName = "Earthbound"
	nested.FSNameNoExt = "Earthbound"
	nested.HasNestedSingleFile = true
	nested.Files = []romm.RomFile{
		{ID: 20, FileName: "Earthbound (USA) (Rev 1).sfc"},
		{ID: 21, FileName: "Earthbound (Manual).pdf", Category: "manual"},
	}

	versions := gameRom(3, 1, "Final Fight", "", nil, []string{"USA"})
	versions.FSName = "Final Fight (Hack)"
	versions.FSNameNoExt = "Final Fight (Hack)"
	versions.HasNestedSingleFile = true
	versions.Files = []romm.RomFile{
		{ID: 30, FileName: "Final Fight (USA).sfc"},
		{ID: 31, FileName: "Final Fight (USA) [T+Por].sfc"},
	}

	multi := gameRom(4, 1, "Golden Sun", "", nil, []string{"USA"})
	multi.FSName = "Golden Sun (USA) (Disc Set)"
	multi.FSNameNoExt = ""
	multi.HasMultipleFiles = true
	multi.Files = []romm.RomFile{{ID: 40, FileName: "Golden Sun (USA) (Disc 1).cue"}}

	l := newGamesLibrary(t, single, nested, versions, multi)
	got := map[int]string{}
	for _, g := range mustGames(t, l, Query{}) {
		got[g.ID] = g.FileName
	}
	want := map[int]string{
		1: "Chrono Trigger (USA) [T+Por].sfc",
		2: "Earthbound (USA) (Rev 1).sfc",
		3: "Final Fight (Hack)",
		4: "Golden Sun (USA) (Disc Set)",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("file names = %v, want %v", got, want)
	}
}
