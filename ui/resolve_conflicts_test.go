package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type resolveStubs struct {
	draws    []gaba.OptionListSettings
	drawn    [][]gaba.ItemWithOptions
	resolves []grout.ResolveOptions
	messages []string
	waits    []string
}

func stubResolve(t *testing.T, conflicts []grout.PendingConflict, pick func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error), resolve func(grout.ResolveOptions) (engine.Report, error)) *resolveStubs {
	t.Helper()
	st := &resolveStubs{}
	previousConflicts, previousDraw, previousResolve, previousMessage, previousWait := pendingConflicts, drawConflicts, runResolve, showSyncMessage, waitForSync
	t.Cleanup(func() {
		pendingConflicts, drawConflicts, runResolve, showSyncMessage, waitForSync = previousConflicts, previousDraw, previousResolve, previousMessage, previousWait
	})
	pendingConflicts = func(*grout.Grout, context.Context) ([]grout.PendingConflict, error) { return conflicts, nil }
	drawConflicts = func(_ string, o gaba.OptionListSettings, items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		st.draws = append(st.draws, o)
		st.drawn = append(st.drawn, items)
		return pick(items)
	}
	runResolve = func(_ *grout.Grout, _ context.Context, o grout.ResolveOptions, _ func(library.Progress)) (engine.Report, error) {
		st.resolves = append(st.resolves, o)
		return resolve(o)
	}
	showSyncMessage = func(m string) { st.messages = append(st.messages, m) }
	waitForSync = func(message string, _ gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		<-finished
		return false
	}
	return st
}

func threeConflicts() []grout.PendingConflict {
	return []grout.PendingConflict{
		{GameID: 1, Game: "Zelda", Reason: savesync.ReasonConflictBothChanged},
		{GameID: 2, Game: "Metroid", Reason: savesync.ReasonConflictBothChanged},
		{GameID: 3, Game: "Kirby", Reason: savesync.ReasonConflictHardcoreDowngrade},
	}
}

func pickOptions(selected ...int) func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		out := slices.Clone(items)
		for i := range out {
			out[i].SelectedOption = selected[i]
		}
		return &gaba.OptionsListResult{Items: out, Action: gaba.ListActionConfirmed}, nil
	}
}

func TestConflictRows(t *testing.T) {
	items := conflictRows(threeConflicts())
	if len(items) != 3 {
		t.Fatalf("items = %+v", items)
	}
	for i, name := range []string{"Zelda", "Metroid", "Kirby"} {
		item := items[i]
		if !strings.HasPrefix(item.Item.Text, name) {
			t.Errorf("row %d = %q, want %q", i, item.Item.Text, name)
		}
		var labels []string
		for _, o := range item.Options {
			labels = append(labels, o.DisplayName)
		}
		if want := []string{"Skip", "Keep Local", "Keep Remote"}; !slices.Equal(labels, want) {
			t.Errorf("row %d options = %v", i, labels)
		}
		if item.SelectedOption != 0 {
			t.Errorf("row %d selected = %d", i, item.SelectedOption)
		}
	}
	if items[0].Item.Text != "Zelda" {
		t.Errorf("plain row = %q", items[0].Item.Text)
	}
	if !strings.Contains(items[2].Item.Text, "Hardcore Downgrade") {
		t.Errorf("hardcore row = %q", items[2].Item.Text)
	}
}

func TestApplyOnlyChangedRows(t *testing.T) {
	items := conflictRows(threeConflicts())
	items[0].SelectedOption = 1
	items[2].SelectedOption = 2
	want := []grout.ConflictChoice{
		{Ref: grout.GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal},
		{Ref: grout.GameRef{ID: 3}, Choice: engine.ChoiceKeepServer},
	}
	if got := conflictChoices(items); !slices.Equal(got, want) {
		t.Errorf("choices = %+v, want %+v", got, want)
	}

	s := syncScreens(t, "dev-1")
	report := engine.Report{RunID: "r9", Lines: []engine.Line{pushLine(1)}}
	st := stubResolve(t, threeConflicts(), pickOptions(1, 0, 2), func(grout.ResolveOptions) (engine.Report, error) { return report, nil })
	out, err := s.resolveConflicts(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeOpenRun {
		t.Errorf("outcome = %+v", out)
	}
	if len(st.resolves) != 1 || !slices.Equal(st.resolves[0].Choices, want) || st.resolves[0].Source != history.SourceUI || st.resolves[0].DryRun {
		t.Fatalf("resolves = %+v", st.resolves)
	}
	if len(st.waits) != 1 {
		t.Errorf("waits = %v", st.waits)
	}
}

func TestApplyAllSkipRunsNothing(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubResolve(t, threeConflicts(), pickOptions(0, 0, 0), func(grout.ResolveOptions) (engine.Report, error) {
		return engine.Report{}, nil
	})
	out, err := s.resolveConflicts(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeBack || len(st.resolves) != 0 {
		t.Errorf("outcome = %+v resolves = %+v", out, st.resolves)
	}
}

func TestResolveFooter(t *testing.T) {
	want := []string{"B Cancel", icons.LeftRight + " Cycle", icons.Start + " Apply"}
	if got := footerPairs(resolveFooter()); !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
	s := syncScreens(t, "dev-1")
	st := stubResolve(t, threeConflicts(), func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return nil, gaba.ErrCancelled
	}, func(grout.ResolveOptions) (engine.Report, error) { return engine.Report{}, nil })
	out, err := s.resolveConflicts(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(st.resolves) != 0 {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := footerPairs(st.draws[0].FooterHelpItems); !slices.Equal(got, want) {
		t.Errorf("drawn footer = %v", got)
	}
	if !st.draws[0].UseSmallTitle {
		t.Errorf("title is not small")
	}
}

func TestResolveNoConflictsGoesBack(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubResolve(t, nil, pickOptions(), func(grout.ResolveOptions) (engine.Report, error) { return engine.Report{}, nil })
	out, err := s.resolveConflicts(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(st.draws) != 0 {
		t.Errorf("outcome = %+v err = %v draws = %d", out, err, len(st.draws))
	}
}

func TestResolveOpensRun(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubResolve(t, threeConflicts(), pickOptions(2, 0, 0), func(grout.ResolveOptions) (engine.Report, error) {
		return engine.Report{RunID: "r3", Lines: []engine.Line{pushLine(1)}}, nil
	})
	out, err := s.resolveConflicts(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(out); got.Kind != OutcomeOpenRun || got.RunID != "r3" || got.FromSync {
		t.Errorf("outcome = %+v", got)
	}
	if len(st.messages) != 0 {
		t.Errorf("messages = %v", st.messages)
	}
}

func TestResolveNoRowsShowsMessage(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubResolve(t, threeConflicts(), pickOptions(2, 0, 0), func(grout.ResolveOptions) (engine.Report, error) {
		return engine.Report{RunID: "r3", Lines: []engine.Line{upToDateLine(1)}}, nil
	})
	out, err := s.resolveConflicts(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("outcome = %+v", out)
	}
	if want := []string{"Everything is up to date."}; !slices.Equal(st.messages, want) {
		t.Errorf("messages = %v", st.messages)
	}
}

func TestResolveErrors(t *testing.T) {
	cases := []struct {
		code    grout.Code
		want    OutcomeKind
		message bool
	}{
		{grout.CodeUnauthorized, OutcomeSignedOut, false},
		{grout.CodeForbidden, OutcomeBack, true},
		{grout.CodeServerUnreachable, OutcomeBack, true},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		st := stubResolve(t, threeConflicts(), pickOptions(1, 0, 0), func(grout.ResolveOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}
		})
		out, err := s.resolveConflicts(Outcome{})
		if err != nil {
			t.Fatalf("%s: %v", c.code, err)
		}
		if outcomeOf(out).Kind != c.want || (len(st.messages) == 1) != c.message {
			t.Errorf("%s: outcome = %+v messages = %v", c.code, out, st.messages)
		}
	}
}
