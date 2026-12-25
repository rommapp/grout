package library

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"testing/fstest"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func gbaPlatform() romm.Platform {
	return romm.Platform{ID: 1, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance", RomCount: 1}
}

func TestEnsureGameStoresPlatformAndGame(t *testing.T) {
	f := fakeromm.New(t)
	f.Platforms = []romm.Platform{gbaPlatform(), {ID: 2, Slug: "n64", FSSlug: "n64", Name: "N64", RomCount: 1}}
	l := newRefreshLibrary(t, f)
	l.Firmware = nextUIFirmware(t)
	ctx := context.Background()

	if err := l.EnsureGame(ctx, fileGame(1, "Tetris", "Tetris.gba")); err != nil {
		t.Fatal(err)
	}

	info, err := l.FetchInfo(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if info.Name != "Tetris" || info.Platform.FSSlug != "gba" || len(info.Files) != 1 || info.Files[0].FileName != "Tetris.gba" {
		t.Fatalf("info = %+v", info)
	}
	if want := l.Firmware.RomDirs("gba"); len(want) == 0 || !reflect.DeepEqual(info.Platform.RomDirs, want) {
		t.Fatalf("rom dirs = %v, want %v", info.Platform.RomDirs, want)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM platforms`); n != 1 {
		t.Fatalf("platforms = %d", n)
	}
}

func TestEnsureGameUnknownPlatform(t *testing.T) {
	f := fakeromm.New(t)
	l := newRefreshLibrary(t, f)
	if err := l.EnsureGame(context.Background(), fileGame(1, "Tetris", "Tetris.gba")); err == nil {
		t.Fatal("no error")
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM games`); n != 0 {
		t.Fatalf("games = %d", n)
	}
}

func TestEnsureGameKeepsCursors(t *testing.T) {
	f := fakeromm.New(t)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	f.Platforms = []romm.Platform{
		{ID: 1, Slug: "gb", FSSlug: "gb", Name: "Game Boy", RomCount: 2, UpdatedAt: base},
		{ID: 2, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance", RomCount: 1, UpdatedAt: base},
	}
	f.Roms = fakeromm.Roms(1, 1, 2, base)
	f.Collections[romm.CollectionRegular] = []fakeromm.Collection{{ID: "10", Name: "favs", RomIDs: []int{1}, UpdatedAt: base}}
	l := newRefreshLibrary(t, f, "gb")
	l.Config.ShowRegularCollections = true
	refresh(t, l, RefreshOptions{})
	romCursor, _ := platformCursor(t, l.Store, 1)
	colCursor, _ := streamCursor(t, l.Store, "collections:regular")
	before := len(f.Calls())

	if err := l.EnsureGame(context.Background(), romm.Rom{ID: 9, PlatformID: 2, Name: "new", UpdatedAt: base.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if err := l.EnsureGame(context.Background(), romm.Rom{ID: 10, PlatformID: 1, Name: "newer", UpdatedAt: base.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}

	if got, _ := platformCursor(t, l.Store, 1); got != romCursor || got == "" {
		t.Fatalf("platform cursor = %q, want %q", got, romCursor)
	}
	if got, _ := streamCursor(t, l.Store, "collections:regular"); got != colCursor || got == "" {
		t.Fatalf("collections cursor = %q, want %q", got, colCursor)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM platform_sync WHERE platform_id = 2`); n != 0 {
		t.Fatalf("new sync rows = %d", n)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM games`); n != 4 {
		t.Fatalf("games = %d", n)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM platforms`); n != 2 {
		t.Fatalf("platforms = %d", n)
	}
	if calls := f.Calls()[before:]; len(calls) != 0 {
		t.Fatalf("calls for stored platforms = %+v", calls)
	}
}

func TestEnsureGameAddsPlatformToPopulatedLibrary(t *testing.T) {
	f := fakeromm.New(t)
	f.Platforms = []romm.Platform{gbaPlatform()}
	l := newPlatformsLibrary(t, newRefreshLibrary(t, f).Config, nil,
		romm.Platform{ID: 2, Slug: "n64", FSSlug: "n64", Name: "N64", RomCount: 1},
		romm.Platform{ID: 3, Slug: "gb", FSSlug: "gb", Name: "Game Boy", RomCount: 1},
	)
	l.Client = f.Client
	inTx(t, l.Store, func(tx *sql.Tx) error {
		return saveGames(tx, []romm.Rom{gameRom(5, 2, "Mario", "", nil, nil), gameRom(6, 3, "Tetris", "", nil, nil)})
	})

	if err := l.EnsureGame(context.Background(), fileGame(1, "Emerald", "Emerald.gba")); err != nil {
		t.Fatal(err)
	}

	if n := count(t, l.Store, `SELECT COUNT(*) FROM platforms WHERE id IN (1, 2, 3)`); n != 3 {
		t.Fatalf("platforms = %d", n)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM games WHERE id IN (1, 5, 6)`); n != 3 {
		t.Fatalf("games = %d", n)
	}
}

func TestOnCardByName(t *testing.T) {
	const gba = romRoot + "Game Boy Advance (GBA)/"
	l, _ := scanLibrary(t, fstest.MapFS{
		gba + "Game.gba":       {Data: []byte("x")},
		gba + "Loose.sav":      {Data: []byte("x")},
		gba + "Battery.SRM":    {Data: []byte("x")},
		gba + "Auto.state":     {Data: []byte("x")},
		gba + "Slot.state1":    {Data: []byte("x")},
		gba + "Imgs/Art.png":   {Data: []byte("x")},
		gba + "Folder.gba/a":   {Data: []byte("x")},
		gba + ".Hidden.gba":    {Data: []byte("x")},
		gba + "Disc v1.1.gba":  {Data: []byte("x")},
		gba + "Upper Case.GBA": {Data: []byte("x")},
		gba + "Side.png":       {Data: []byte("x")},
		gba + "Side.JPG":       {Data: []byte("x")},
		gba + "Side.txt":       {Data: []byte("x")},
		gba + "Side.cfg":       {Data: []byte("x")},
		gba + "Side.rtc":       {Data: []byte("x")},
		gba + "Side.ips":       {Data: []byte("x")},
		gba + "Side.cht":       {Data: []byte("x")},
		gba + "Side.xml":       {Data: []byte("x")},
	}, fileGame(1, "Game", "Game.zip"))
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		want string
	}{
		{"Game.gba", "Game.gba"},
		{"game.GBA", "Game.gba"},
		{"Game.zip", "Game.gba"},
		{"Game.7z", "Game.gba"},
		{"Disc v1.1.zip", "Disc v1.1.gba"},
		{"upper case.gba", "Upper Case.GBA"},
		{"Other.gba", ""},
		{"Other.zip", ""},
		{"Loose.gba", ""},
		{"Loose.zip", ""},
		{"Loose.sav", "Loose.sav"},
		{"Battery.zip", ""},
		{"Auto.7z", ""},
		{"Slot.zip", ""},
		{"Art.zip", ""},
		{"Folder.gba", ""},
		{".Hidden.zip", ""},
		{"Side.zip", ""},
		{"Side.png", "Side.png"},
		{"Disc v1.zip", ""},
	} {
		got, err := l.OnCardByName(ctx, 1, tc.name)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		want := tc.want
		if want != "" {
			want = "/" + gba + want
		}
		if got != want {
			t.Errorf("%s = %q, want %q", tc.name, got, want)
		}
	}
	if _, err := l.OnCardByName(ctx, 99, "Game.gba"); !errors.Is(err, ErrUnknownGame) {
		t.Fatalf("unknown game err = %v", err)
	}
}
