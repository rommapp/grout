package ui

import (
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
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
		{library.Game{Name: "FF7", Kind: library.KindNested, Versions: true}, multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindNested, Versions: true, State: library.Partial}, icons.Download + " " + multipleFilesIcon + " FF7"},
		{library.Game{Name: "FF7", Kind: library.KindNested, Versions: true, State: library.Downloaded}, multipleDownloadedIcon + " " + multipleFilesIcon + " FF7"},
		{library.Game{Name: "Tecmo", Kind: library.KindNested}, "Tecmo"},
		{library.Game{Name: "Tecmo", Kind: library.KindNested, State: library.Downloaded}, icons.Download + " Tecmo"},
	}
	for _, c := range cases {
		if got := entryText(c.game, mark, false); got != c.want {
			t.Errorf("entryText(%+v) = %q, want %q", c.game, got, c.want)
		}
	}
}

func TestEntryTextFileTags(t *testing.T) {
	mark := config.DownloadedGamesModeMark
	translated := library.Game{Name: "Chrono Trigger", Kind: library.KindSingle, FileName: "Chrono Trigger (USA) [T+Por].sfc"}
	original := library.Game{Name: "Chrono Trigger", Kind: library.KindSingle, FileName: "Chrono Trigger (USA).sfc"}
	cases := []struct {
		name string
		game library.Game
		show bool
		want string
	}{
		{"hidden by default", translated, false, "Chrono Trigger"},
		{"shown without regions", translated, true, "Chrono Trigger [T+Por]"},
		{"region only file", original, true, "Chrono Trigger"},
		{"several tags", library.Game{Name: "Zelda", FileName: "Zelda (USA) (Rev 1) [!].sfc"}, true, "Zelda (Rev 1) [!]"},
		{"tags already in the name", library.Game{Name: "Zelda (Rev 1)", FileName: "Zelda (USA) (Rev 1) [!].sfc"}, true, "Zelda (Rev 1) [!]"},
		{"with download marker", library.Game{Name: "Doom", State: library.Downloaded, FileName: "Doom (Beta).wad"}, true, icons.Download + " Doom (Beta)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := entryText(c.game, mark, c.show); got != c.want {
				t.Errorf("entryText = %q, want %q", got, c.want)
			}
		})
	}
	slugs := map[int]string{3: "snes"}
	translated.PlatformID = 3
	if got := unifiedText(translated, slugs, mark, true); got != "[snes] Chrono Trigger [T+Por]" {
		t.Errorf("unifiedText = %q", got)
	}
}

func TestUnifiedText(t *testing.T) {
	slugs := map[int]string{3: "gba", 5: "snes"}
	mark := config.DownloadedGamesModeMark
	cases := []struct {
		game library.Game
		want string
	}{
		{library.Game{PlatformID: 3, Name: "Metroid", Kind: library.KindSingle}, "[gba] Metroid"},
		{library.Game{PlatformID: 3, Name: "Metroid", Kind: library.KindSingle, State: library.Downloaded}, "[gba] " + icons.Download + " Metroid"},
		{library.Game{PlatformID: 5, Name: "FF6", Kind: library.KindNested, Versions: true}, "[snes] " + multipleFilesIcon + " FF6"},
		{library.Game{PlatformID: 9, Name: "Lost", Kind: library.KindSingle}, "Lost"},
	}
	for _, c := range cases {
		if got := unifiedText(c.game, slugs, mark, false); got != c.want {
			t.Errorf("unifiedText(%+v) = %q, want %q", c.game, got, c.want)
		}
	}
}

func TestClearLastUnified(t *testing.T) {
	key := library.CollectionKey{RemoteID: "5"}
	genre := map[library.Dim][]string{library.DimGenre: {"RPG"}}
	q := library.Query{Collection: &key, PlatformID: 3, Search: "zel", Filters: genre, HideDownloaded: true}
	want := []library.Query{
		{Collection: &key, PlatformID: 3, Filters: genre, HideDownloaded: true},
		{Collection: &key},
	}
	for i, w := range want {
		var ok bool
		q, ok = clearLast(q, false, true)
		if !ok || !reflect.DeepEqual(q, w) {
			t.Fatalf("press %d: clearLast = %+v, %v, want %+v", i+1, q, ok, w)
		}
	}
	if _, ok := clearLast(q, false, true); ok {
		t.Error("third press cleared something, want leave")
	}
	if got, ok := clearLast(library.Query{Collection: &key, PlatformID: 3}, false, true); !ok || got.PlatformID != 0 {
		t.Errorf("platform only: clearLast = %+v, %v", got, ok)
	}
	plain := library.Query{Collection: &key, PlatformID: 3, Filters: genre}
	got, ok := clearLast(plain, false, false)
	if !ok || got.PlatformID != 3 {
		t.Errorf("non-unified filters: clearLast = %+v, %v", got, ok)
	}
	if got, ok = clearLast(got, false, false); ok || got.PlatformID != 3 {
		t.Errorf("non-unified leave: clearLast = %+v, %v", got, ok)
	}
}

func TestUnifiedNoBios(t *testing.T) {
	key := library.CollectionKey{RemoteID: "5"}
	q := library.Query{Collection: &key}
	if showBios(q, library.Platform{ID: 0, FirmwareCount: 3}) {
		t.Error("showBios = true for a unified query")
	}
	s := testScreens(t)
	if s.biosShown(q) {
		t.Error("biosShown = true for a unified query")
	}
}

func TestUnifiedListKeepsFlag(t *testing.T) {
	s := testScreens(t)
	key := library.CollectionKey{RemoteID: "5"}
	in := Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{Collection: &key, PlatformID: 3}, Title: "Favourites", Unified: true}
	games := []library.Game{{ID: 1, PlatformID: 3, Name: "Metroid"}}
	actions := []struct {
		action gaba.ListAction
		want   OutcomeKind
	}{
		{gaba.ListActionTriggered, OutcomeSearch},
		{gaba.ListActionSecondaryTriggered, OutcomeFilters},
		{gaba.ListActionSelected, OutcomeOpenGame},
	}
	for _, a := range actions {
		stubShowList(t, func(o gaba.ListOptions) (*gaba.ListResult, error) {
			return &gaba.ListResult{Items: o.Items, Selected: []int{0}, Action: a.action}, nil
		})
		out, err := s.drawGames(in, games)
		if err != nil {
			t.Fatal(err)
		}
		if got := outcomeOf(out); got.Kind != a.want || !got.Unified || got.Title != "Favourites" {
			t.Errorf("%v: outcome = %+v", a.action, got)
		}
	}
	stubShowList(t, func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled })
	out, err := s.drawGames(in, games)
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(out); got.Kind != OutcomeRetry || !got.Unified || got.Query.PlatformID != 0 {
		t.Errorf("back: outcome = %+v", got)
	}
}

func TestEntryTextMarksOnlyInMarkMode(t *testing.T) {
	done := library.Game{Name: "Doom", Kind: library.KindSingle, State: library.Downloaded}
	nested := library.Game{Name: "FF7", Kind: library.KindNested, Versions: true, State: library.Downloaded}
	for _, mode := range []config.DownloadedGamesMode{config.DownloadedGamesModeDoNothing, config.DownloadedGamesModeFilter} {
		if got := entryText(done, mode, false); got != "Doom" {
			t.Errorf("%s: entryText = %q, want no marker", mode, got)
		}
		if got := entryText(nested, mode, false); got != multipleFilesIcon+" FF7" {
			t.Errorf("%s: nested entryText = %q", mode, got)
		}
	}
	if got := entryText(done, config.DownloadedGamesModeMark, false); got != icons.Download+" Doom" {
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
		got, ok := clearLast(c.in, c.hideDefault, false)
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

func TestShowBios(t *testing.T) {
	key := library.CollectionKey{RemoteID: "5"}
	cases := []struct {
		q     library.Query
		count int
		want  bool
	}{
		{library.Query{PlatformID: 4}, 2, true},
		{library.Query{PlatformID: 4}, 0, false},
		{library.Query{PlatformID: 4, Collection: &key}, 2, false},
		{library.Query{PlatformID: 4, Collection: &key}, 0, false},
	}
	for _, c := range cases {
		p := library.Platform{ID: 4, FirmwareCount: c.count}
		if got := showBios(c.q, p); got != c.want {
			t.Errorf("showBios(%+v, %d) = %v, want %v", c.q, c.count, got, c.want)
		}
	}
}

func TestGamesFooter(t *testing.T) {
	right := gaba.FooterGroupRight
	with := gamesFooter(true, "Menu")
	want := []gaba.FooterHelpItem{
		{ButtonName: "B", HelpText: "Back"},
		{ButtonName: "Menu", HelpText: "BIOS"},
		{ButtonName: "Y", HelpText: "Filters", Group: right},
		{ButtonName: "X", HelpText: "Search", Group: right},
	}
	if !reflect.DeepEqual(with, want) {
		t.Errorf("gamesFooter(true) = %+v, want %+v", with, want)
	}
	without := gamesFooter(false, "Menu")
	if !reflect.DeepEqual(without, []gaba.FooterHelpItem{want[0], want[2], want[3]}) {
		t.Errorf("gamesFooter(false) = %+v", without)
	}
	if got := gamesFooter(true, "L2"); got[1].ButtonName != "L2" {
		t.Errorf("gamesFooter(L2) menu = %q", got[1].ButtonName)
	}
}

func TestMenuKeyFor(t *testing.T) {
	cases := []struct {
		id, file  string
		label     firmware.MenuButton
		want      string
		reachable bool
	}{
		{"onion", "miyoo.json", "", "L2", true},
		{"allium", "miyoo.json", "", "L2", true},
		{"spruce", "miyoo.json", "", "", false},
		{"spruce", "a30.json", "", "Menu", true},
		{"muos", "anbernic.json", "", "Menu", true},
		{"spruce", "rgb30.json", "", "Menu", true},
		{"spruce", "rgb30.json", firmware.MenuButtonL2, "L2", true},
	}
	for _, c := range cases {
		data, err := firmware.InputFile(c.id, c.file)
		if err != nil {
			t.Fatalf("%s/%s: %v", c.id, c.file, err)
		}
		got := menuKeyFor(data, c.label)
		if got.name != c.want || got.reachable != c.reachable {
			t.Errorf("menuKeyFor(%s/%s) = %+v, want %q reachable %v", c.id, c.file, got, c.want, c.reachable)
		}
	}
	if got := menuKeyFor(nil, ""); got.name != "Menu" || !got.reachable {
		t.Errorf("menuKeyFor(nil) = %+v, want the default Menu", got)
	}
}

func TestSpruceRGB30MenuOnL2(t *testing.T) {
	def, err := firmware.Load("spruce")
	if err != nil {
		t.Fatal(err)
	}
	if in := def.Devices.Inputs["rgb30"]; in.File != "rgb30.json" {
		t.Fatalf("spruce rgb30 input = %+v", in)
	}
	if q := def.Devices.Quirks["rgb30"]; q.MenuButton != firmware.MenuButtonL2 {
		t.Fatalf("spruce rgb30 quirks = %+v", q)
	}
}

func TestSpruceMiyooMiniUsesMiyooMap(t *testing.T) {
	def, err := firmware.Load("spruce")
	if err != nil {
		t.Fatal(err)
	}
	if in := def.Devices.Inputs["miyoomini"]; in.File != "miyoo.json" {
		t.Fatalf("spruce miyoomini input = %+v", in)
	}
}

func TestFirstTickedPosition(t *testing.T) {
	cases := []struct {
		selected []int
		position int
		want     int
	}{
		{[]int{12, 10, 14}, 4, 2},
		{[]int{10, 12}, 2, 2},
		{[]int{3, 15}, 0, 0},
	}
	for _, c := range cases {
		sel := &gaba.ListResult{Selected: c.selected, VisiblePosition: c.position}
		if got := firstTickedPosition(sel); got != c.want {
			t.Errorf("firstTickedPosition(%v, %d) = %d, want %d", c.selected, c.position, got, c.want)
		}
	}
}

func TestSelectedGamesKeepsListOrder(t *testing.T) {
	var items []gaba.MenuItem
	for i, name := range []string{"Alpha", "Bravo", "Charlie", "Delta"} {
		items = append(items, gaba.MenuItem{Text: name, Metadata: library.Game{ID: i + 1, Name: name}})
	}
	sel := &gaba.ListResult{Items: items, Selected: []int{3, 0, 2}}
	var ids []int
	for _, g := range selectedGames(sel) {
		ids = append(ids, g.ID)
	}
	if !reflect.DeepEqual(ids, []int{1, 3, 4}) {
		t.Errorf("selectedGames ids = %v, want [1 3 4]", ids)
	}
	if sel.Selected[0] != 3 {
		t.Errorf("selectedGames reordered the result: %v", sel.Selected)
	}
}

func TestMenuButtonFor(t *testing.T) {
	fw := loadFirmware(t, "spruce")
	fw.Device = "rgb30"
	if got := menuButtonFor(fw, false); got != firmware.MenuButtonL2 {
		t.Errorf("menuButtonFor(rgb30) = %q, want L2", got)
	}
	if got := menuButtonFor(fw, true); got != "" {
		t.Errorf("menuButtonFor(rgb30, custom mapping) = %q, want none", got)
	}
	fw.Device = "a30"
	if got := menuButtonFor(fw, false); got != "" {
		t.Errorf("menuButtonFor(a30) = %q, want none", got)
	}
}
