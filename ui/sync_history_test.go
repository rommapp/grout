package ui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

func itemTexts(items []gaba.MenuItem) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.Text
	}
	return out
}

type movesStub struct {
	limits   []int
	lists    []gaba.ListOptions
	messages []string
}

func stubMoves(t *testing.T, moves []history.Move, pick func(gaba.ListOptions) (*gaba.ListResult, error)) *movesStub {
	t.Helper()
	st := &movesStub{}
	previousMoves, previousList, previousMessage, previousClock := syncMoves, showList, showSyncMessage, clock
	t.Cleanup(func() {
		syncMoves, showList, showSyncMessage, clock = previousMoves, previousList, previousMessage, previousClock
	})
	clock = func() time.Time { return time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local) }
	syncMoves = func(_ *grout.Grout, _ context.Context, limit int) ([]history.Move, error) {
		st.limits = append(st.limits, limit)
		return moves, nil
	}
	showSyncMessage = func(m string) { st.messages = append(st.messages, m) }
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		st.lists = append(st.lists, o)
		return pick(o)
	}
	return st
}

func cancelList(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled }

func someMoves() []history.Move {
	return []history.Move{
		{At: time.Date(2026, 12, 21, 19, 12, 0, 0, time.Local).UTC(), GameID: 1, Game: "Tecmo Super Bowl", Direction: history.DirectionDownload},
		{At: time.Date(2026, 12, 20, 23, 56, 0, 0, time.Local), GameID: 2, Game: "Pokemon", Direction: history.DirectionMigrate},
		{At: time.Date(2025, 11, 2, 10, 0, 0, 0, time.Local), GameID: 1, Game: "Tecmo Super Bowl", Direction: history.DirectionUpload},
	}
}

func TestHistoryItemsGroupsByDay(t *testing.T) {
	items := historyItems(someMoves(), time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))
	want := []string{
		"Today", "\U000F0B7D Tecmo Super Bowl",
		"Yesterday", "\U000F063F Pokemon",
		"Nov 2, 2025", "\U000F0B7E Tecmo Super Bowl",
	}
	if got := itemTexts(items); !slices.Equal(got, want) {
		t.Fatalf("items = %q, want %q", got, want)
	}
	for i, item := range items {
		if header := i%2 == 0; item.Header != header || item.NotMultiSelectable != header {
			t.Errorf("item %d header = %v", i, item.Header)
		}
	}
}

func TestHistoryItemsDateOmitsThisYear(t *testing.T) {
	moves := []history.Move{
		{At: time.Date(2026, 3, 4, 8, 5, 0, 0, time.Local), Game: "A", Direction: history.DirectionUpload},
		{At: time.Date(2026, 3, 4, 7, 0, 0, 0, time.Local), Game: "B", Direction: history.DirectionUpload},
	}
	items := historyItems(moves, time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))
	want := []string{"Mar 4", "\U000F0B7E A", "\U000F0B7E B"}
	if got := itemTexts(items); !slices.Equal(got, want) {
		t.Fatalf("items = %q, want %q", got, want)
	}
}

func TestHistoryItemsRowShowsIconNameAndTime(t *testing.T) {
	row := historyItems(someMoves(), time.Date(2026, 12, 21, 19, 20, 0, 0, time.Local))[1]
	if !strings.HasPrefix(row.Text, "\U000F0B7D") || !strings.HasSuffix(row.Text, "Tecmo Super Bowl") {
		t.Errorf("text = %q", row.Text)
	}
	if row.Value != "19:12" {
		t.Errorf("value = %q", row.Value)
	}
}

func TestHistoryShowsNewestHundred(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, someMoves(), cancelList)
	if _, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(st.limits, []int{100}) {
		t.Errorf("limits = %v", st.limits)
	}
}

func TestHistoryEmptyShowsMessage(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, nil, cancelList)
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(st.messages, []string{"No sync history yet."}) || len(st.lists) != 0 {
		t.Errorf("messages = %v lists = %d", st.messages, len(st.lists))
	}
}

func TestHistoryBackReturns(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubMoves(t, someMoves(), cancelList)
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := footerPairs(st.lists[0].FooterHelpItems); !slices.Equal(got, []string{"B Back"}) {
		t.Errorf("footer = %v", got)
	}
}

func TestHistoryRowsAreReadOnly(t *testing.T) {
	s := syncScreens(t, "dev-1")
	calls := 0
	st := stubMoves(t, someMoves(), func(o gaba.ListOptions) (*gaba.ListResult, error) {
		calls++
		if calls > 1 {
			return nil, gaba.ErrCancelled
		}
		return &gaba.ListResult{Items: o.Items, Selected: []int{3}, VisiblePosition: 3, Action: gaba.ListActionSelected}, nil
	})
	out, err := s.syncHistoryList(Outcome{Kind: OutcomeOpenHistory})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.lists) != 2 || st.lists[1].SelectedIndex != 3 || len(st.limits) != 1 {
		t.Errorf("lists = %d limits = %v", len(st.lists), st.limits)
	}
}

func TestHistoryRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeOpenHistory, ScreenSyncHistory)
	step(t, tbl, stack, ScreenSyncHistory, OutcomeBack, ScreenSyncMenu)

	for _, from := range []Screen{ScreenSyncHistory} {
		if next, _ := newTable().transition(from, Outcome{Kind: OutcomeSignedOut}, router.NewStack()); next != ScreenSplash {
			t.Errorf("%d signed out = %d", from, next)
		}
	}
}

func legacyLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionSkip, Reason: savesync.ReasonSkipLegacySaves, Outcome: engine.OutcomeSkipped}
}
