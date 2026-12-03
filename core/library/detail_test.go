package library

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func TestGameDetailFields(t *testing.T) {
	f := fakeromm.New(t)
	base := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	f.Platforms = []romm.Platform{{ID: 1, Slug: "gb", FSSlug: "gb", Name: "Game Boy", RomCount: 1, UpdatedAt: base}}
	release := time.Date(2001, 2, 3, 12, 0, 0, 0, time.UTC).UnixMilli()
	rating := 81.5
	f.Roms = []romm.Rom{{
		ID: 7, PlatformID: 1, Name: "Tetris", Summary: "A game", FSName: "tetris.gb", FSNameNoExt: "tetris", FSExtension: "gb",
		FSSizeBytes: 1048576, HasSimpleSingleFile: true, Regions: []string{"USA"}, Languages: []string{"En"},
		Metadatum: romm.RomMetadata{
			Genres: []string{"Action", "Puzzle"}, Companies: []string{"Nintendo"}, GameModes: []string{"Single player"},
			FirstReleaseDate: &release, AverageRating: &rating,
		},
		Files:     []romm.RomFile{{ID: 1, FileName: "tetris.gb", FileSizeBytes: 1048576}},
		UpdatedAt: base,
	}}
	l := newRefreshLibrary(t, f, "gb")
	refresh(t, l, RefreshOptions{})

	d, ok, err := l.GameDetail(context.Background(), 7)
	if err != nil || !ok {
		t.Fatalf("detail = %v, %v", ok, err)
	}
	if d.ID != 7 || d.PlatformID != 1 || d.PlatformName != "Game Boy" || d.Name != "Tetris" || d.Summary != "A game" {
		t.Fatalf("identity = %+v", d)
	}
	if got := d.ReleaseDate.Format("2006-01-02"); got != "2001-02-03" {
		t.Fatalf("release = %s", got)
	}
	if d.AverageRating != 81.5 || d.SizeBytes != 1048576 || d.Kind != KindSingle || d.FileCount != 1 {
		t.Fatalf("scalars = %+v", d)
	}
	for name, c := range map[string][2][]string{
		"genres":    {d.Genres, {"Action", "Puzzle"}},
		"companies": {d.Companies, {"Nintendo"}},
		"modes":     {d.GameModes, {"Single player"}},
		"regions":   {d.Regions, {"USA"}},
		"languages": {d.Languages, {"En"}},
	} {
		if !slices.Equal(c[0], c[1]) {
			t.Fatalf("%s = %v", name, c[0])
		}
	}
}

func TestReleaseTimeIsUTC(t *testing.T) {
	if got := releaseTime(981158400000); got.Location() != time.UTC {
		t.Fatalf("location = %v", got.Location())
	}
	if !releaseTime(0).IsZero() {
		t.Fatal("zero release not zero")
	}
}

func TestReleaseTimeEarlyDate(t *testing.T) {
	ms := time.Date(1972, 11, 29, 0, 0, 0, 0, time.UTC).UnixMilli()
	if got := releaseTime(ms).Format("2006-01-02"); got != "1972-11-29" {
		t.Fatalf("early = %s", got)
	}
}

func TestGameDetailMissing(t *testing.T) {
	l := newRefreshLibrary(t, fakeromm.New(t))
	_, ok, err := l.GameDetail(context.Background(), 99)
	if err != nil || ok {
		t.Fatalf("missing = %v, %v", ok, err)
	}
}

func TestReadyAfterRefreshOnly(t *testing.T) {
	f := fakeromm.New(t)
	l := newRefreshLibrary(t, f)
	ok, err := l.Ready(context.Background())
	if err != nil || ok {
		t.Fatalf("before = %v, %v", ok, err)
	}
	refresh(t, l, RefreshOptions{})
	ok, err = l.Ready(context.Background())
	if err != nil || !ok {
		t.Fatalf("after = %v, %v", ok, err)
	}
}

func TestReadyFalseAfterFailedRefresh(t *testing.T) {
	f := fakeromm.New(t)
	l := newRefreshLibrary(t, f)
	f.Close()
	if _, err := l.Refresh(context.Background(), RefreshOptions{}, nil); err == nil {
		t.Fatal("refresh against a closed server succeeded")
	}
	ok, err := l.Ready(context.Background())
	if err != nil || ok {
		t.Fatalf("ready = %v, %v", ok, err)
	}
}
