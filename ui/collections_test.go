package ui

import (
	"slices"
	"testing"

	"github.com/rommapp/grout/core/library"
)

func TestMatchCollections(t *testing.T) {
	rows := []library.CollectionRow{{Name: "Favourites"}, {Name: "RPG Classics"}, {Name: "Couch Co-op"}}
	names := func(rs []library.CollectionRow) []string {
		var out []string
		for _, r := range rs {
			out = append(out, r.Name)
		}
		return out
	}
	if got := names(matchCollections(rows, "")); !slices.Equal(got, names(rows)) {
		t.Errorf("empty search = %v, want every row", got)
	}
	if got := names(matchCollections(rows, "co")); !slices.Equal(got, []string{"Couch Co-op"}) {
		t.Errorf("search co = %v", got)
	}
	if got := names(matchCollections(rows, "rpg")); !slices.Equal(got, []string{"RPG Classics"}) {
		t.Errorf("search rpg = %v", got)
	}
}

func TestCollectionTitle(t *testing.T) {
	if got := collectionTitle("Favourites", "Game Boy"); got != "Favourites - Game Boy" {
		t.Errorf("collectionTitle = %q", got)
	}
}
