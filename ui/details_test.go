package ui

import (
	"reflect"
	"testing"
	"time"

	"github.com/rommapp/grout/core/library"
)

func TestDetailRows(t *testing.T) {
	d := library.GameDetail{
		Name:          "Chrono Trigger",
		ReleaseDate:   time.Date(1995, 3, 11, 0, 0, 0, 0, time.UTC),
		AverageRating: 92.5,
		Genres:        []string{"RPG", "Adventure"},
		Companies:     []string{"Square"},
		GameModes:     []string{"Single player"},
		Regions:       []string{"USA"},
		Languages:     []string{"English"},
		SizeBytes:     4194304,
		Kind:          library.KindMulti,
	}
	want := []row{
		{label: "Release Date", value: "March 11, 1995"},
		{label: "Average Rating", value: "92.5/100"},
		{label: "Genres", value: "RPG, Adventure"},
		{label: "Companies", value: "Square"},
		{label: "Game Modes", value: "Single player"},
		{label: "Regions", value: "USA"},
		{label: "Languages", value: "English"},
		{label: "File Size", value: "4.0 MB"},
		{label: "Type", value: "Multi-file ROM"},
	}
	if got := detailRows(d); !reflect.DeepEqual(got, want) {
		t.Errorf("detailRows =\n%v\nwant\n%v", got, want)
	}
}

func TestDetailRowsSkipEmpty(t *testing.T) {
	d := library.GameDetail{
		Name:      "Tetris",
		Genres:    []string{},
		Regions:   []string{"World"},
		SizeBytes: 0,
		Kind:      library.KindSingle,
	}
	want := []row{{label: "Regions", value: "World"}}
	if got := detailRows(d); !reflect.DeepEqual(got, want) {
		t.Errorf("detailRows = %v, want %v", got, want)
	}
	if got := detailRows(library.GameDetail{Kind: library.KindNested}); len(got) != 0 {
		t.Errorf("empty detail rows = %v, want none", got)
	}
}
