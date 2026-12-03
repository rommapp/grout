package ui

import (
	"testing"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout/core/library"
)

func TestGameOptionsFooter(t *testing.T) {
	got := gameOptionsFooter()
	if len(got) != 2 {
		t.Fatalf("footer = %+v", got)
	}
	if got[0].ButtonName != "B" || got[0].HelpText != "Back" {
		t.Errorf("first = %+v", got[0])
	}
	if got[1].ButtonName != "A" || got[1].HelpText != "Select" {
		t.Errorf("second = %+v", got[1])
	}
}

func TestGameOptionsRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	q := library.Query{PlatformID: 3}
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: q}, stack)
	tbl.transition(ScreenGames, Outcome{Kind: OutcomeOpenGame, GameID: 42, Query: q, Title: "Zelda"}, stack)
	tbl.transition(ScreenDetails, Outcome{Kind: OutcomeOptions, GameID: 42, Query: q, Title: "Zelda"}, stack)
	carry := Outcome{Query: q, Title: "Zelda", GameID: 42}
	check := func(from Screen, kind OutcomeKind, want Screen) {
		t.Helper()
		out := carry
		out.Kind = kind
		next, in := tbl.transition(from, out, stack)
		got := outcomeOf(in)
		if next != want || got.GameID != 42 || got.Title != "Zelda" || got.Query.PlatformID != 3 {
			t.Errorf("%d %s next = %d input = %+v", from, kind, next, got)
		}
	}
	check(ScreenGameOptions, OutcomeShowQR, ScreenGameQR)
	check(ScreenGameQR, OutcomeBack, ScreenGameOptions)
	check(ScreenGameOptions, OutcomeBack, ScreenDetails)
}
