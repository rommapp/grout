package ui

import (
	"slices"
	"testing"

	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout/core/library"
)

func TestPickPlatformsRows(t *testing.T) {
	found := []pickedPlatform{
		{platform: library.Platform{ID: 1, Name: "Game Boy"}, games: make([]library.Game, 3)},
		{platform: library.Platform{ID: 2, Name: "SNES"}, games: make([]library.Game, 12)},
	}
	opts := pickerOptions(found, "Download")
	if len(opts.Items) != 2 || opts.Items[0].Text != "Game Boy (3)" || opts.Items[1].Text != "SNES (12)" {
		t.Fatalf("items = %+v", opts.Items)
	}
	for i, item := range opts.Items {
		if !item.Selected {
			t.Errorf("item %d not ticked", i)
		}
		if p, ok := item.Metadata.(pickedPlatform); !ok || p.platform.ID != found[i].platform.ID {
			t.Errorf("item %d metadata = %+v", i, item.Metadata)
		}
	}
	if !opts.InitialMultiSelectMode || opts.Title != "Select Platforms" {
		t.Errorf("multi = %v title = %q", opts.InitialMultiSelectMode, opts.Title)
	}
	if got, want := footerPairs(opts.FooterHelpItems), []string{"B Back", icons.Start + " Download"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
	if !opts.FooterHelpItems[1].IsConfirmButton {
		t.Error("start should confirm")
	}
}

func TestPickPlatformsUpdateLabel(t *testing.T) {
	opts := pickerOptions([]pickedPlatform{{platform: library.Platform{ID: 1, Name: "SNES"}}}, "Update")
	if got := opts.FooterHelpItems[1].HelpText; got != "Update" {
		t.Errorf("label = %q", got)
	}
}

func TestPickedFrom(t *testing.T) {
	found := []pickedPlatform{
		{platform: library.Platform{ID: 1}},
		{platform: library.Platform{ID: 2}},
		{platform: library.Platform{ID: 3}},
	}
	opts := pickerOptions(found, "x")
	got := pickedFrom(opts.Items, []int{0, 2})
	if len(got) != 2 || got[0].platform.ID != 1 || got[1].platform.ID != 3 {
		t.Errorf("picked = %+v", got)
	}
}
