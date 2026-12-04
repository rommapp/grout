package ui

import (
	"context"
	"reflect"
	"slices"
	"testing"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

func TestFilterDims(t *testing.T) {
	want := []library.Dim{
		library.DimGenre,
		library.DimFranchise,
		library.DimCompany,
		library.DimGameMode,
		library.DimRegion,
		library.DimLanguage,
		library.DimAgeRating,
		library.DimTag,
	}
	got := filterDims()
	if !slices.Equal(got, want) {
		t.Errorf("filterDims = %v, want %v", got, want)
	}
	for _, d := range library.Dims() {
		if !slices.Contains(got, d) {
			t.Errorf("filterDims misses %s", d)
		}
	}
}

func TestChosenQuery(t *testing.T) {
	collection := library.CollectionKey{RemoteID: "7"}
	base := library.Query{
		PlatformID: 3,
		Collection: &collection,
		Search:     "mario",
		Filters:    map[library.Dim][]string{library.DimTag: {"old"}},
	}
	got := chosenQuery(base, map[library.Dim]string{
		library.DimGenre:  "Platform",
		library.DimRegion: "",
	}, true)
	if got.PlatformID != 3 || got.Collection != &collection || got.Search != "mario" || !got.HideDownloaded {
		t.Errorf("chosenQuery lost the base query: %+v", got)
	}
	if len(got.Filters) != 1 || !slices.Equal(got.Filters[library.DimGenre], []string{"Platform"}) {
		t.Errorf("filters = %v, want only genre Platform", got.Filters)
	}
	if !slices.Equal(base.Filters[library.DimTag], []string{"old"}) || len(base.Filters) != 1 {
		t.Errorf("base filters changed: %v", base.Filters)
	}
	if none := chosenQuery(base, map[library.Dim]string{library.DimGenre: ""}, false); none.Filters != nil {
		t.Errorf("no choice filters = %v, want nil", none.Filters)
	}
}

func TestCancelFiltersClearsAppliedFilters(t *testing.T) {
	in := Outcome{Kind: OutcomeFilters, Title: "GBA", GameID: 7, Query: library.Query{PlatformID: 1, Search: "zel", Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}, HideDownloaded: false}}
	got := cancelFilters(in, true)
	want := Outcome{Kind: OutcomeCancelled, Title: "GBA", GameID: 7, Query: library.Query{PlatformID: 1, Search: "zel", HideDownloaded: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func stubCollectionPlatforms(t *testing.T, rows []library.Platform, calls *int) {
	t.Helper()
	previous := filterPlatforms
	filterPlatforms = func(_ *grout.Grout, _ context.Context, _ library.CollectionKey) ([]library.Platform, error) {
		*calls++
		return rows, nil
	}
	t.Cleanup(func() { filterPlatforms = previous })
}

func TestUnifiedFilterPlatformRow(t *testing.T) {
	s := testScreens(t)
	calls := 0
	stubCollectionPlatforms(t, []library.Platform{{ID: 3, Name: "Game Boy Advance"}, {ID: 5, Name: "SNES"}}, &calls)
	key := library.CollectionKey{RemoteID: "9"}
	q := library.Query{Collection: &key, PlatformID: 5}

	items, err := s.filterItems(q, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) < 2 {
		t.Fatalf("items = %d, want the Downloaded and Platform rows", len(items))
	}
	if _, ok := items[0].Item.Metadata.(downloadedRow); !ok {
		t.Errorf("first row = %+v, want Downloaded Games", items[0].Item)
	}
	row := items[1]
	if _, ok := row.Item.Metadata.(platformRow); !ok || row.Item.Text != "Platform" {
		t.Fatalf("second row = %+v, want Platform", row.Item)
	}
	var names []string
	var values []any
	for _, o := range row.Options {
		names = append(names, o.DisplayName)
		values = append(values, o.Value)
	}
	if !slices.Equal(names, []string{"All", "Game Boy Advance", "SNES"}) || !reflect.DeepEqual(values, []any{0, 3, 5}) {
		t.Errorf("options = %v %v", names, values)
	}
	if row.SelectedOption != 2 {
		t.Errorf("selected = %d, want SNES", row.SelectedOption)
	}

	items[1].SelectedOption = 1
	if got := appliedQuery(q, items, false); got.PlatformID != 3 || got.Collection != &key {
		t.Errorf("chose GBA: query = %+v", got)
	}
	items[1].SelectedOption = 0
	if got := appliedQuery(q, items, false); got.PlatformID != 0 {
		t.Errorf("chose All: PlatformID = %d, want 0", got.PlatformID)
	}

	calls = 0
	plain := library.Query{Collection: &key, PlatformID: 5}
	items, err = s.filterItems(plain, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range items {
		if _, ok := item.Item.Metadata.(platformRow); ok {
			t.Error("non-unified list has a Platform row")
		}
	}
	if calls != 0 {
		t.Errorf("non-unified list asked for the collection's platforms %d times", calls)
	}
	if got := appliedQuery(plain, items, false); got.PlatformID != 5 {
		t.Errorf("non-unified PlatformID = %d, want 5", got.PlatformID)
	}
}

func TestUnifiedFiltersKeepFlag(t *testing.T) {
	key := library.CollectionKey{RemoteID: "9"}
	in := Outcome{Kind: OutcomeFilters, Title: "Favourites", Unified: true,
		Query: library.Query{Collection: &key, PlatformID: 3, Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}}}
	cancelled := cancelFilters(in, false)
	if !cancelled.Unified || cancelled.Query.PlatformID != 0 || cancelled.Query.Filters != nil {
		t.Errorf("cancelFilters = %+v", cancelled)
	}
	if left := leaveFilters(in); !left.Unified || left.Query.PlatformID != 3 {
		t.Errorf("leaveFilters = %+v", left)
	}
	in.Unified = false
	if plain := cancelFilters(in, false); plain.Unified || plain.Query.PlatformID != 3 {
		t.Errorf("non-unified cancelFilters = %+v", plain)
	}
}

func TestLoadFailedLeaveKeepsFilters(t *testing.T) {
	in := Outcome{
		Kind:   OutcomeFilters,
		Query:  library.Query{Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}, HideDownloaded: true},
		Title:  "t",
		GameID: 7,
	}
	got := leaveFilters(in)
	want := Outcome{Kind: OutcomeCancelled, Query: in.Query, Title: in.Title, GameID: in.GameID}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("leaveFilters = %+v, want %+v", got, want)
	}
}
