package ui

import (
	"reflect"
	"slices"
	"testing"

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
