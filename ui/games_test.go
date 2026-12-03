package ui

import (
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

func TestEntryText(t *testing.T) {
	mark := config.DownloadedGamesModeMark
	cases := []struct {
		game library.Game
		want string
	}{
		{library.Game{Name: "Doom", Kind: library.KindSingle}, "Doom"},
		{library.Game{Name: "Doom", Kind: library.KindSingle, State: library.Downloaded}, icons.Download + " Doom"},
		{library.Game{Name: "Doom", Kind: library.KindMulti, State: library.Partial}, icons.Download + " Doom"},
		{library.Game{Name: "FF7", Kind: library.KindMulti}, "FF7"},
		{library.Game{Name: "FF7", Kind: library.KindNested}, multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindNested, State: library.Partial}, icons.Download + " " + multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindNested, State: library.Downloaded}, multipleDownloadedIcon + " " + multipleFilesIcon + " FF7"},
	}
	for _, c := range cases {
		if got := entryText(c.game, mark); got != c.want {
			t.Errorf("entryText(%+v) = %q, want %q", c.game, got, c.want)
		}
	}
}

func TestEntryTextMarksOnlyInMarkMode(t *testing.T) {
	done := library.Game{Name: "Doom", Kind: library.KindSingle, State: library.Downloaded}
	nested := library.Game{Name: "FF7", Kind: library.KindNested, State: library.Downloaded}
	for _, mode := range []config.DownloadedGamesMode{config.DownloadedGamesModeDoNothing, config.DownloadedGamesModeFilter} {
		if got := entryText(done, mode); got != "Doom" {
			t.Errorf("%s: entryText = %q, want no marker", mode, got)
		}
		if got := entryText(nested, mode); got != multipleFilesIcon+" FF7" {
			t.Errorf("%s: nested entryText = %q", mode, got)
		}
	}
	if got := entryText(done, config.DownloadedGamesModeMark); got != icons.Download+" Doom" {
		t.Errorf("mark: entryText = %q", got)
	}
}

func TestStartQueryFilterModeHidesDownloaded(t *testing.T) {
	key := library.CollectionKey{RemoteID: "5"}
	cases := []struct {
		mode config.DownloadedGamesMode
		hide bool
	}{
		{config.DownloadedGamesModeDoNothing, false},
		{config.DownloadedGamesModeMark, false},
		{config.DownloadedGamesModeFilter, true},
	}
	for _, c := range cases {
		q := startQuery(config.Config{DownloadedGames: c.mode}, 4, &key)
		want := library.Query{PlatformID: 4, Collection: &key, HideDownloaded: c.hide}
		if !reflect.DeepEqual(q, want) {
			t.Errorf("%s: startQuery = %+v, want %+v", c.mode, q, want)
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

func TestClearLast(t *testing.T) {
	genre := map[library.Dim][]string{library.DimGenre: {"RPG"}}
	cases := []struct {
		name        string
		in          library.Query
		hideDefault bool
		want        library.Query
		ok          bool
	}{
		{"search", library.Query{PlatformID: 4, Search: "zelda", Filters: genre, HideDownloaded: true}, false,
			library.Query{PlatformID: 4, Filters: genre, HideDownloaded: true}, true},
		{"filters", library.Query{PlatformID: 4, Filters: genre}, false, library.Query{PlatformID: 4}, true},
		{"hide downloaded", library.Query{PlatformID: 4, HideDownloaded: true}, false, library.Query{PlatformID: 4}, true},
		{"nothing", library.Query{PlatformID: 4}, false, library.Query{PlatformID: 4}, false},
		{"filter mode default", library.Query{PlatformID: 4, HideDownloaded: true}, true,
			library.Query{PlatformID: 4, HideDownloaded: true}, false},
		{"filter mode filters", library.Query{PlatformID: 4, Filters: genre, HideDownloaded: true}, true,
			library.Query{PlatformID: 4, HideDownloaded: true}, true},
		{"filter mode shown", library.Query{PlatformID: 4}, true,
			library.Query{PlatformID: 4, HideDownloaded: true}, true},
	}
	for _, c := range cases {
		got, ok := clearLast(c.in, c.hideDefault)
		if ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: clearLast = %+v, %v, want %+v, %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestAfterEmpty(t *testing.T) {
	genre := map[library.Dim][]string{library.DimGenre: {"RPG"}}
	cases := []struct {
		name string
		in   Outcome
		hide bool
		want Outcome
	}{
		{"search", Outcome{Title: "GBA", Query: library.Query{PlatformID: 1, Search: "zel", Filters: genre}}, false,
			Outcome{Kind: OutcomeRetry, Title: "GBA", Query: library.Query{PlatformID: 1, Filters: genre}}},
		{"filters", Outcome{Title: "GBA", Query: library.Query{PlatformID: 1, Filters: genre}}, false,
			Outcome{Kind: OutcomeRetry, Title: "GBA", Query: library.Query{PlatformID: 1}}},
		{"hide differs", Outcome{Title: "GBA", Query: library.Query{PlatformID: 1, HideDownloaded: true}}, false,
			Outcome{Kind: OutcomeRetry, Title: "GBA", Query: library.Query{PlatformID: 1}}},
		{"default only", Outcome{Title: "GBA", Query: library.Query{PlatformID: 1, HideDownloaded: true}}, true,
			Outcome{Kind: OutcomeBack}},
		{"nothing", Outcome{Title: "GBA", Query: library.Query{PlatformID: 1}}, false, Outcome{Kind: OutcomeBack}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := afterEmpty(c.in, c.hide); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
