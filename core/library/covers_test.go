package library

import (
	"context"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func TestCoverRefsForOnlyGivenGames(t *testing.T) {
	f := fakeromm.New(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Platforms = []romm.Platform{{ID: 1, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance", RomCount: 3, UpdatedAt: base}}
	f.Roms = fakeromm.Roms(1, 1, 3, base)
	l := newRefreshLibrary(t, f, "gba")
	refresh(t, l, RefreshOptions{})

	refs, err := l.CoverRefsFor(context.Background(), []int{3, 1, 99})
	if err != nil {
		t.Fatal(err)
	}
	if len(refs) != 2 || refs[0].GameID != 1 || refs[1].GameID != 3 {
		t.Fatalf("refs = %+v", refs)
	}
	none, err := l.CoverRefsFor(context.Background(), nil)
	if err != nil || len(none) != 0 {
		t.Fatalf("none = %+v, %v", none, err)
	}
}
