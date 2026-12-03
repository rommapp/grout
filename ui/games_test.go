package ui

import (
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/library"
)

func TestEntryText(t *testing.T) {
	cases := []struct {
		game library.Game
		want string
	}{
		{library.Game{Name: "Doom", Kind: library.KindSingle}, "Doom"},
		{library.Game{Name: "Doom", Kind: library.KindSingle, State: library.Downloaded}, icons.Download + " Doom"},
		{library.Game{Name: "Doom", Kind: library.KindNested, State: library.Partial}, icons.Download + " Doom"},
		{library.Game{Name: "FF7", Kind: library.KindMulti}, multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindMulti, State: library.Partial}, icons.Download + " " + multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindMulti, State: library.Downloaded}, multipleDownloadedIcon + " " + multipleFilesIcon + " FF7"},
	}
	for _, c := range cases {
		if got := entryText(c.game); got != c.want {
			t.Errorf("entryText(%+v) = %q, want %q", c.game, got, c.want)
		}
	}
}

func TestLetterJumps(t *testing.T) {
	var items []gaba.MenuItem
	for _, name := range []string{"Alpha", "Apex", "Bravo", "Bolt", "Buzz", "charlie"} {
		items = append(items, gaba.MenuItem{Text: name, Metadata: library.Game{Name: name}})
	}
	if got := nextLetter(items, 0); got != 2 {
		t.Errorf("nextLetter(0) = %d, want 2", got)
	}
	if got := nextLetter(items, 3); got != 5 {
		t.Errorf("nextLetter(3) = %d, want 5", got)
	}
	if got := nextLetter(items, 5); got != 5 {
		t.Errorf("nextLetter(last) = %d, want 5", got)
	}
	if got := previousLetter(items, 4); got != 2 {
		t.Errorf("previousLetter(4) = %d, want 2", got)
	}
	if got := previousLetter(items, 2); got != 0 {
		t.Errorf("previousLetter(2) = %d, want 0", got)
	}
	if got := previousLetter(items, 0); got != 0 {
		t.Errorf("previousLetter(0) = %d, want 0", got)
	}
	if got := nextLetter(nil, 0); got != 0 {
		t.Errorf("nextLetter on empty = %d, want 0", got)
	}
}

func TestClearedSearch(t *testing.T) {
	q := library.Query{
		PlatformID:     4,
		Search:         "zelda",
		Filters:        map[library.Dim][]string{library.DimGenre: {"RPG"}},
		HideDownloaded: true,
	}
	out, ok := clearedSearch(Outcome{Query: q, Title: "SNES", GameID: 9})
	if !ok {
		t.Fatal("a search should be cleared")
	}
	if out.Kind != OutcomeRetry || out.Title != "SNES" || out.Query.Search != "" {
		t.Errorf("cleared = %+v", out)
	}
	if out.Query.PlatformID != 4 || !out.Query.HideDownloaded || len(out.Query.Filters[library.DimGenre]) != 1 {
		t.Errorf("cleared lost the rest of the query: %+v", out.Query)
	}
	if _, ok := clearedSearch(Outcome{Query: library.Query{PlatformID: 4}}); ok {
		t.Error("no search should mean nothing to clear")
	}
}
