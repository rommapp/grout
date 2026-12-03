package ui

import (
	"slices"
	"testing"

	"github.com/rommapp/grout/core/library"
)

func TestPlatformOrderFromRows(t *testing.T) {
	rows := []library.Platform{
		{ID: 3, Slug: "snes", FSSlug: "sfc", Name: "Super Nintendo"},
		{ID: 1, Slug: "gb", FSSlug: "gb", Name: "Game Boy"},
		{ID: 2, Slug: "psx", FSSlug: "ps", Name: "PlayStation"},
	}
	want := []string{"sfc", "gb", "ps"}
	if got := platformOrder(rows); !slices.Equal(got, want) {
		t.Errorf("platformOrder = %v, want %v", got, want)
	}
}
