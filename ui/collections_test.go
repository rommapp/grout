package ui

import (
	"slices"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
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

func stubShowList(t *testing.T, pick func(gaba.ListOptions) (*gaba.ListResult, error)) {
	t.Helper()
	previous := showList
	showList = pick
	t.Cleanup(func() { showList = previous })
}

func pickFirst(o gaba.ListOptions) (*gaba.ListResult, error) {
	return &gaba.ListResult{Items: o.Items, Selected: []int{0}, Action: gaba.ListActionSelected}, nil
}

func TestCollectionOpensUnified(t *testing.T) {
	s := testScreens(t)
	unified, filter := config.CollectionViewUnified, config.DownloadedGamesModeFilter
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{CollectionView: &unified, DownloadedGames: &filter}); err != nil {
		t.Fatal(err)
	}
	stubShowList(t, pickFirst)
	key := library.CollectionKey{RemoteID: "9"}
	rows := []library.CollectionRow{{Key: key, Name: "Favourites", Games: 4}}
	out, again, err := s.drawCollections(rows)
	if err != nil || again {
		t.Fatalf("again = %v err = %v", again, err)
	}
	got := outcomeOf(out)
	if got.Kind != OutcomeOpenPlatform || !got.Unified || got.Title != "Favourites" {
		t.Errorf("unified outcome = %+v", got)
	}
	if got.Query.PlatformID != 0 || got.Query.Collection == nil || *got.Query.Collection != key || !got.Query.HideDownloaded {
		t.Errorf("unified query = %+v", got.Query)
	}

	platform := config.CollectionViewPlatform
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{CollectionView: &platform}); err != nil {
		t.Fatal(err)
	}
	out, _, err = s.drawCollections(rows)
	if err != nil {
		t.Fatal(err)
	}
	got = outcomeOf(out)
	if got.Kind != OutcomeOpenCollection || got.Unified || got.Title != "Favourites" || got.Query.Collection == nil || *got.Query.Collection != key {
		t.Errorf("platform outcome = %+v", got)
	}
}
