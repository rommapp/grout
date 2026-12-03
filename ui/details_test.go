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

func TestPickerOnlyForNestedWithSeveralFiles(t *testing.T) {
	two := []library.GameFile{{ID: 1, FileName: "a.gb"}, {ID: 2, FileName: "b.gb"}}
	if _, ok := pickerFor(library.KindNested, two); !ok {
		t.Error("nested with two files has no picker")
	}
	cases := []struct {
		kind  library.GameKind
		files []library.GameFile
	}{
		{library.KindNested, two[:1]},
		{library.KindSingle, two},
		{library.KindMulti, two},
	}
	for _, c := range cases {
		if _, ok := pickerFor(c.kind, c.files); ok {
			t.Errorf("%s with %d files has a picker", c.kind, len(c.files))
		}
	}
}

func TestVersionPickerDefaults(t *testing.T) {
	files := []library.GameFile{{ID: 1, FileName: "a.gb"}, {ID: 2, FileName: "b.gb", OnCard: true}, {ID: 3, FileName: "c.gb", OnCard: true}}
	p, _ := pickerFor(library.KindNested, files)
	if p.index != 1 || !reflect.DeepEqual(p.files, files) {
		t.Errorf("picker = %+v, want index 1", p)
	}
	p, _ = pickerFor(library.KindNested, []library.GameFile{{ID: 1}, {ID: 2}})
	if p.index != 0 {
		t.Errorf("index = %d, want 0", p.index)
	}
}

func TestDownloadLegend(t *testing.T) {
	if got := downloadLegend(true); got != "Redownload" {
		t.Errorf("on card legend = %q", got)
	}
	if got := downloadLegend(false); got != "Download" {
		t.Errorf("missing legend = %q", got)
	}
}
