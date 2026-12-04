package ui

import (
	"testing"
	"time"

	"github.com/rommapp/grout/core/library"
)

func TestCursorKeptByGameID(t *testing.T) {
	games := []library.Game{{ID: 1}, {ID: 42}, {ID: 3}, {ID: 4}}
	if got := cursorIndex(games, 42); got != 1 {
		t.Errorf("index = %d, want 1", got)
	}
	if got := cursorIndex(games, 99); got != 0 {
		t.Errorf("absent index = %d, want 0", got)
	}
}

func TestFormatters(t *testing.T) {
	if got := releaseDate(time.Date(2001, 2, 3, 0, 0, 0, 0, time.UTC)); got != "February 3, 2001" {
		t.Errorf("releaseDate = %q", got)
	}
	if got := releaseDate(time.Time{}); got != "" {
		t.Errorf("zero releaseDate = %q", got)
	}
	if got := rating(81.5); got != "81.5/100" {
		t.Errorf("rating = %q", got)
	}
	if got := rating(0); got != "" {
		t.Errorf("zero rating = %q", got)
	}
	if got := fileSize(1048576); got != "1.0 MB" {
		t.Errorf("fileSize = %q", got)
	}
	if got := fileSize(512); got != "512 B" {
		t.Errorf("small fileSize = %q", got)
	}
	if got := listTitle("SNES", library.Query{Search: "x", Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}}, false, false); got != `[Search: "x"] SNES` {
		t.Errorf("search title = %q", got)
	}
	filtered := library.Query{Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}}
	if got := listTitle("SNES", filtered, false, false); got != "[Filtered] SNES" {
		t.Errorf("filter title = %q", got)
	}
	if got := listTitle("SNES", library.Query{}, false, false); got != "SNES" {
		t.Errorf("plain title = %q", got)
	}
	if got := listTitle("SNES", library.Query{HideDownloaded: true}, false, false); got != "[Filtered] SNES" {
		t.Errorf("hidden over a shown default title = %q", got)
	}
	if got := listTitle("SNES", library.Query{HideDownloaded: true}, true, false); got != "SNES" {
		t.Errorf("hidden default title = %q", got)
	}
	if got := listTitle("SNES", library.Query{}, true, false); got != "[Filtered] SNES" {
		t.Errorf("shown over a hidden default title = %q", got)
	}
	if got := listTitle("Favourites", library.Query{PlatformID: 3}, false, true); got != "[Filtered] Favourites" {
		t.Errorf("unified platform title = %q", got)
	}
	if got := listTitle("SNES", library.Query{PlatformID: 3}, false, false); got != "SNES" {
		t.Errorf("platform list title = %q", got)
	}
}
