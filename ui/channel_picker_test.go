package ui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type pickerStubs struct {
	lists     []gaba.ListOptions
	channels  []grout.GameRef
	chooses   []grout.ChooseOptions
	summaries []engine.Report
	messages  []string
}

func stubPicker(t *testing.T, channels func(grout.GameRef) ([]engine.ChannelInfo, error), pick func(gaba.ListOptions) (*gaba.ListResult, error), choose func(grout.ChooseOptions) (engine.Report, error), openRun bool) *pickerStubs {
	t.Helper()
	st := &pickerStubs{}
	previousChannels, previousChoose, previousList, previousSummary, previousMessage, previousWait, previousClock := syncChannels, chooseChannel, showList, showSyncSummary, showSyncMessage, waitForSync, clock
	t.Cleanup(func() {
		syncChannels, chooseChannel, showList, showSyncSummary, showSyncMessage, waitForSync, clock = previousChannels, previousChoose, previousList, previousSummary, previousMessage, previousWait, previousClock
	})
	clock = func() time.Time { return time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC) }
	syncChannels = func(_ *grout.Grout, _ context.Context, ref grout.GameRef) ([]engine.ChannelInfo, error) {
		st.channels = append(st.channels, ref)
		return channels(ref)
	}
	chooseChannel = func(_ *grout.Grout, _ context.Context, o grout.ChooseOptions) (engine.Report, error) {
		st.chooses = append(st.chooses, o)
		return choose(o)
	}
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		st.lists = append(st.lists, o)
		return pick(o)
	}
	showSyncSummary = func(r engine.Report) (bool, error) {
		st.summaries = append(st.summaries, r)
		return openRun, nil
	}
	showSyncMessage = func(m string) { st.messages = append(st.messages, m) }
	waitForSync = func(_ string, _ gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		<-finished
		return false
	}
	return st
}

func strPtr(s string) *string { return &s }

func twoChannels(grout.GameRef) ([]engine.ChannelInfo, error) {
	at := time.Date(2026, 12, 11, 11, 55, 0, 0, time.UTC)
	return []engine.ChannelInfo{
		{ID: "c1", Label: "Main", IsOwn: true, Current: &romm.Snapshot{ID: 1, CreatedAt: at, Device: &romm.SnapshotDevice{Name: strPtr("Miyoo"), IsOwn: true}}},
		{ID: "c2", Label: "Couch", Current: &romm.Snapshot{ID: 2, CreatedAt: at.Add(-3 * time.Hour), Device: &romm.SnapshotDevice{Name: strPtr("Steam Deck")}}},
		{ID: "c3", Label: "Empty"},
	}, nil
}

func pickRow(i int) func(gaba.ListOptions) (*gaba.ListResult, error) {
	return func(o gaba.ListOptions) (*gaba.ListResult, error) {
		return &gaba.ListResult{Items: o.Items, Selected: []int{i}, Action: gaba.ListActionSelected}, nil
	}
}

func chooseLine(o grout.ChooseOptions) (engine.Report, error) {
	return engine.Report{RunID: "run-" + o.ChannelID, Lines: []engine.Line{{GameID: o.Ref.ID, ChannelID: o.ChannelID, Outcome: engine.OutcomeDone}}}, nil
}

func TestChannelPickerRows(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubPicker(t, twoChannels, pickRow(1), chooseLine, false)
	out, err := s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4}})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("outcome = %+v", out)
	}
	if len(st.lists) != 1 {
		t.Fatalf("lists = %d", len(st.lists))
	}
	var rows []string
	for _, item := range st.lists[0].Items {
		rows = append(rows, item.Text)
	}
	want := []string{"Main (This device, 5 minutes ago)", "Couch (Steam Deck, 3 hours ago)", "Empty"}
	if !slices.Equal(rows, want) {
		t.Errorf("rows = %v, want %v", rows, want)
	}
	if got, wantFooter := footerPairs(st.lists[0].FooterHelpItems), []string{"B Cancel", "A Select"}; !slices.Equal(got, wantFooter) {
		t.Errorf("footer = %v", got)
	}
	if len(st.chooses) != 1 || st.chooses[0].ChannelID != "c2" || st.chooses[0].Ref != (grout.GameRef{ID: 4}) || st.chooses[0].Source != history.SourceUI {
		t.Errorf("chooses = %+v", st.chooses)
	}
	if len(st.summaries) != 1 || st.summaries[0].RunID != "run-c2" {
		t.Errorf("summaries = %+v", st.summaries)
	}
}

func TestChannelPickerWalksGames(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubPicker(t, twoChannels, pickRow(0), chooseLine, false)
	out, err := s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4, 5}})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if want := []grout.GameRef{{ID: 4}, {ID: 5}}; !slices.Equal(st.channels, want) {
		t.Errorf("channels = %+v", st.channels)
	}
	if len(st.chooses) != 2 || st.chooses[0].Ref.ID != 4 || st.chooses[1].Ref.ID != 5 {
		t.Errorf("chooses = %+v", st.chooses)
	}
}

func TestChannelPickerCancel(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubPicker(t, twoChannels, func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled }, chooseLine, false)
	out, err := s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4, 5}})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(st.chooses) != 0 || len(st.lists) != 1 {
		t.Errorf("outcome = %+v err = %v chooses = %+v lists = %d", out, err, st.chooses, len(st.lists))
	}
}

func TestChannelPickerOpensRun(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubPicker(t, twoChannels, pickRow(1), chooseLine, true)
	out, err := s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4, 5}})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(out); got.Kind != OutcomeOpenRun || got.RunID != "run-c2" || len(st.chooses) != 1 {
		t.Errorf("outcome = %+v chooses = %+v", got, st.chooses)
	}
}

func TestChannelPickerErrors(t *testing.T) {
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
		failing := func(grout.ChooseOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}
		}
		st := stubPicker(t, twoChannels, pickRow(0), failing, false)
		out, err := s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4}})
		if err != nil {
			t.Fatalf("%s: %v", c.code, err)
		}
		if outcomeOf(out).Kind != c.want || (len(st.messages) == 1) != c.message {
			t.Errorf("%s: outcome = %+v messages = %v", c.code, out, st.messages)
		}
		st = stubPicker(t, func(grout.GameRef) ([]engine.ChannelInfo, error) {
			return nil, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}
		}, pickRow(0), chooseLine, false)
		out, err = s.channelPicker(Outcome{Kind: OutcomePickChannel, GameIDs: []int{4}})
		if err != nil || outcomeOf(out).Kind != c.want || len(st.lists) != 0 {
			t.Errorf("%s list: outcome = %+v err = %v lists = %d", c.code, out, err, len(st.lists))
		}
	}
}
