package ui

import (
	"slices"
	"testing"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

func TestShowCollectionsRow(t *testing.T) {
	cases := []struct {
		name   string
		cfg    config.Config
		stored int
		want   bool
	}{
		{"all off with stored", config.Config{}, 3, false},
		{"one on with none stored", config.Config{ShowRegularCollections: true}, 0, false},
		{"one on with stored", config.Config{ShowSmartCollections: true}, 2, true},
	}
	for _, c := range cases {
		if got := showCollectionsRow(c.cfg, c.stored); got != c.want {
			t.Errorf("%s: showCollectionsRow = %v, want %v", c.name, got, c.want)
		}
	}
}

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
