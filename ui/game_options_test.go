package ui

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type gameOptionsStubs struct {
	channels []grout.GameRef
	chooses  []grout.ChooseOptions
	messages []string
	draws    [][]gaba.ItemWithOptions
	waits    []string
	latest   []int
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

func chooseLine(o grout.ChooseOptions) (engine.Report, error) {
	return engine.Report{RunID: "run-" + o.ChannelID, Lines: []engine.Line{
		{GameID: o.Ref.ID + 100, ChannelID: "other", Outcome: engine.OutcomeDone},
		{GameID: o.Ref.ID, ChannelID: o.ChannelID, Outcome: engine.OutcomeDone},
	}}, nil
}

func stubGameOptions(t *testing.T, onCard bool, channels func(grout.GameRef) ([]engine.ChannelInfo, error), latest func(int) (engine.Line, bool, error), picks ...func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error)) *gameOptionsStubs {
	t.Helper()
	st := &gameOptionsStubs{}
	previousChannels, previousChoose, previousMessage, previousWait := syncChannels, chooseChannel, showSyncMessage, waitForSync
	previousDraw, previousOnCard, previousLatest := drawGameOptions, gameOnCard, latestSyncLine
	t.Cleanup(func() {
		syncChannels, chooseChannel, showSyncMessage, waitForSync = previousChannels, previousChoose, previousMessage, previousWait
		drawGameOptions, gameOnCard, latestSyncLine = previousDraw, previousOnCard, previousLatest
	})
	syncChannels = func(_ *grout.Grout, _ context.Context, ref grout.GameRef) ([]engine.ChannelInfo, error) {
		st.channels = append(st.channels, ref)
		return channels(ref)
	}
	chooseChannel = func(_ *grout.Grout, _ context.Context, o grout.ChooseOptions) (engine.Report, error) {
		st.chooses = append(st.chooses, o)
		return chooseLine(o)
	}
	showSyncMessage = func(m string) { st.messages = append(st.messages, m) }
	gameOnCard = func(*screens, int) bool { return onCard }
	latestSyncLine = func(_ *grout.Grout, _ context.Context, id int) (engine.Line, history.Run, bool, error) {
		st.latest = append(st.latest, id)
		l, ok, err := latest(id)
		return l, history.Run{}, ok, err
	}
	drawGameOptions = func(_ string, _ gaba.OptionListSettings, items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		st.draws = append(st.draws, slices.Clone(items))
		n := len(st.draws) - 1
		if n >= len(picks) {
			return nil, gaba.ErrCancelled
		}
		return picks[n](items)
	}
	waitForSync = func(message string, _ gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		<-finished
		return false
	}
	return st
}

func noLatest(int) (engine.Line, bool, error) { return engine.Line{}, false, nil }

func optionTexts(items []gaba.ItemWithOptions) []string {
	texts := make([]string, len(items))
	for i, item := range items {
		texts[i] = item.Item.Text
	}
	return texts
}

func selectOption(i int) func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Selected: i, Action: gaba.ListActionSelected}, nil
	}
}

func startOn(option int) func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
	return func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		out := slices.Clone(items)
		out[0].SelectedOption = option
		return &gaba.OptionsListResult{Items: out, Action: gaba.ListActionConfirmed}, nil
	}
}

func optionNames(item gaba.ItemWithOptions) []string {
	names := make([]string, len(item.Options))
	for i, o := range item.Options {
		names[i] = o.DisplayName
	}
	return names
}

func TestGameOptionsRowsOnCard(t *testing.T) {
	all := []string{"Save Channel", "Sync Status", "Save Timeline", "Show QR Code"}
	qr := []string{"Show QR Code"}
	cases := []struct {
		name   string
		device string
		onCard bool
		kid    bool
		want   []string
	}{
		{"on card", "dev-1", true, false, all},
		{"not on card", "dev-1", false, false, qr},
		{"kid mode", "dev-1", true, true, qr},
		{"no device", "", true, false, qr},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := syncScreens(t, c.device)
			s.kidMode.Store(c.kid)
			st := stubGameOptions(t, c.onCard, twoChannels, noLatest)
			out, err := s.gameOptions(Outcome{GameID: 42, Title: "Zelda"})
			if err != nil || outcomeOf(out).Kind != OutcomeBack {
				t.Fatalf("outcome = %+v err = %v", out, err)
			}
			if len(st.draws) != 1 || !slices.Equal(optionTexts(st.draws[0]), c.want) {
				t.Errorf("rows = %v, want %v", optionTexts(st.draws[len(st.draws)-1]), c.want)
			}
			if wantLoads := slices.Equal(c.want, all); (len(st.channels) == 1) != wantLoads {
				t.Errorf("channel loads = %+v", st.channels)
			}
		})
	}
}

func TestGameOptionsChannelsFail(t *testing.T) {
	cases := []struct {
		code grout.Code
		want OutcomeKind
	}{
		{grout.CodeServerUnreachable, OutcomeBack},
		{grout.CodeForbidden, OutcomeBack},
		{grout.CodeUnauthorized, OutcomeSignedOut},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		st := stubGameOptions(t, true, func(grout.GameRef) ([]engine.ChannelInfo, error) {
			return nil, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}
		}, noLatest)
		out, err := s.gameOptions(Outcome{GameID: 42})
		if err != nil || outcomeOf(out).Kind != c.want {
			t.Errorf("%s outcome = %+v err = %v", c.code, out, err)
			continue
		}
		if c.want == OutcomeSignedOut {
			if len(st.draws) != 0 || len(st.messages) != 0 {
				t.Errorf("%s draws = %d messages = %v", c.code, len(st.draws), st.messages)
			}
			continue
		}
		if len(st.messages) != 1 || len(st.draws) != 1 || !slices.Equal(optionTexts(st.draws[0]), []string{"Show QR Code"}) {
			t.Errorf("%s messages = %v draws = %+v", c.code, st.messages, st.draws)
		}
	}
}

func TestSaveChannelOptions(t *testing.T) {
	marked := func(mark func([]engine.ChannelInfo)) func(grout.GameRef) ([]engine.ChannelInfo, error) {
		return func(ref grout.GameRef) ([]engine.ChannelInfo, error) {
			chs, _ := twoChannels(ref)
			mark(chs)
			return chs, nil
		}
	}
	cases := []struct {
		name     string
		channels func(grout.GameRef) ([]engine.ChannelInfo, error)
		want     int
	}{
		{"stored choice", marked(func(chs []engine.ChannelInfo) { chs[1].Chosen, chs[1].InUse = true, true }), 2},
		{"in use without a choice", marked(func(chs []engine.ChannelInfo) { chs[1].InUse = true }), 0},
		{"nothing", twoChannels, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := syncScreens(t, "dev-1")
			st := stubGameOptions(t, true, c.channels, noLatest)
			if _, err := s.gameOptions(Outcome{GameID: 42}); err != nil {
				t.Fatal(err)
			}
			row := st.draws[0][0]
			if want := []string{"Automatic", "Main", "Couch", "Empty"}; !slices.Equal(optionNames(row), want) {
				t.Errorf("options = %v, want %v", optionNames(row), want)
			}
			if row.Options[0].Value != "" || row.Options[2].Value != "c2" {
				t.Errorf("options = %+v", row.Options)
			}
			if row.SelectedOption != c.want {
				t.Errorf("selected = %d, want %d", row.SelectedOption, c.want)
			}
		})
	}
}

func TestSaveChannelStartSyncs(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, startOn(2))
	out, err := s.gameOptions(Outcome{GameID: 42, Title: "Zelda"})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.chooses) != 1 || !reflect.DeepEqual(st.chooses[0], grout.ChooseOptions{Ref: grout.GameRef{ID: 42}, ChannelID: "c2", Source: history.SourceUI}) {
		t.Errorf("chooses = %+v", st.chooses)
	}
	if !slices.Equal(st.waits, []string{"Loading save channels...", "Syncing saves..."}) {
		t.Errorf("waits = %v", st.waits)
	}
	if len(st.draws) != 2 || st.draws[1][0].SelectedOption != 2 {
		t.Errorf("redraw = %+v", st.draws)
	}
	if len(st.channels) != 1 {
		t.Errorf("channel loads = %d", len(st.channels))
	}
}

func TestGameOptionsChannelSwitchStaysOnOptions(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, startOn(2))
	out, err := s.gameOptions(Outcome{GameID: 42})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if len(st.chooses) != 1 || len(st.messages) != 0 || len(st.draws) != 2 {
		t.Errorf("chooses = %+v messages = %v draws = %d", st.chooses, st.messages, len(st.draws))
	}
}

func switchReturning(t *testing.T, line engine.Line) (failed, messages []string) {
	t.Helper()
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, startOn(2))
	chooseChannel = func(*grout.Grout, context.Context, grout.ChooseOptions) (engine.Report, error) {
		other := engine.Line{GameID: 7, Game: "Other", Action: savesync.ActionConflict, Outcome: engine.OutcomeFailed}
		return engine.Report{Lines: []engine.Line{other, line}}, nil
	}
	previous := showRowMessage
	showRowMessage = func(m string) { failed = append(failed, m) }
	t.Cleanup(func() { showRowMessage = previous })
	out, err := s.gameOptions(Outcome{GameID: 42})
	if err != nil || outcomeOf(out).Kind != OutcomeBack || len(st.draws) != 2 {
		t.Fatalf("outcome = %+v err = %v draws = %d", out, err, len(st.draws))
	}
	return failed, st.messages
}

func TestGameOptionsChannelSwitchFailedLine(t *testing.T) {
	failed, messages := switchReturning(t, engine.Line{GameID: 42, Game: "Zelda", Action: savesync.ActionDownload, Outcome: engine.OutcomeFailed, Error: "boom"})
	if want := []string{"Zelda\nSomething went wrong reading, sending or placing this save."}; !slices.Equal(failed, want) || len(messages) != 0 {
		t.Errorf("failed = %q messages = %q", failed, messages)
	}
}

func TestGameOptionsChannelSwitchConflictShowsNothing(t *testing.T) {
	failed, messages := switchReturning(t, engine.Line{GameID: 42, Game: "Zelda", Action: savesync.ActionConflict, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeRecorded})
	if len(messages) != 0 || len(failed) != 0 {
		t.Errorf("failed = %q messages = %q", failed, messages)
	}
}

func TestGameOptionsChannelSwitchSuccessShowsNothing(t *testing.T) {
	failed, messages := switchReturning(t, engine.Line{GameID: 42, Game: "Zelda", Action: savesync.ActionDownload, Outcome: engine.OutcomeDone})
	if len(failed) != 0 || len(messages) != 0 {
		t.Errorf("failed = %q messages = %q", failed, messages)
	}
}

func TestSaveChannelAutomatic(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, startOn(0))
	if _, err := s.gameOptions(Outcome{GameID: 42}); err != nil {
		t.Fatal(err)
	}
	if len(st.chooses) != 1 || st.chooses[0].ChannelID != "" || st.chooses[0].Ref.ID != 42 || st.chooses[0].Source != history.SourceUI {
		t.Errorf("chooses = %+v", st.chooses)
	}
}

func TestSaveChannelStartFails(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, startOn(1))
	chooseChannel = func(*grout.Grout, context.Context, grout.ChooseOptions) (engine.Report, error) {
		return engine.Report{}, &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}
	}
	out, err := s.gameOptions(Outcome{GameID: 42})
	if err != nil || outcomeOf(out).Kind != OutcomeSignedOut || len(st.messages) != 0 {
		t.Errorf("outcome = %+v err = %v messages = %v", out, err, st.messages)
	}
}

func TestGameOptionsFooter(t *testing.T) {
	if got, want := footerPairs(gameOptionsFooter(true)), []string{"B Cancel", icons.LeftRight + " Cycle", icons.Start + " Save", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("save channel footer = %v, want %v", got, want)
	}
	if got, want := footerPairs(gameOptionsFooter(false)), []string{"B Back", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
}

func syncStatusValue(items []gaba.ItemWithOptions) (string, gaba.OptionType) {
	for _, item := range items {
		if item.Item.Metadata == gameOptionSyncStatus {
			return item.Options[0].DisplayName, item.Options[0].Type
		}
	}
	return "", -1
}

func TestSyncStatusShowsOnTheRow(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, func(id int) (engine.Line, bool, error) {
		return engine.Line{GameID: id, Action: savesync.ActionConflict, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeRecorded}, true, nil
	}, selectOption(1))
	out, err := s.gameOptions(Outcome{GameID: 42})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	value, kind := syncStatusValue(st.draws[0])
	if value != "Conflict" || kind != gaba.OptionTypeStandard {
		t.Errorf("value = %q type = %v", value, kind)
	}
	if !slices.Equal(st.latest, []int{42}) || len(st.messages) != 0 || len(st.draws) != 2 {
		t.Errorf("latest = %v messages = %v draws = %d", st.latest, st.messages, len(st.draws))
	}
}

func TestSyncStatusNotSynced(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubGameOptions(t, true, twoChannels, noLatest, selectOption(1))
	if _, err := s.gameOptions(Outcome{GameID: 42}); err != nil {
		t.Fatal(err)
	}
	if value, _ := syncStatusValue(st.draws[0]); value != "Not Synced" || len(st.messages) != 0 {
		t.Errorf("value = %q messages = %v", value, st.messages)
	}
}

func TestSyncStatusLabel(t *testing.T) {
	line := func(action savesync.Action, reason savesync.Reason, outcome engine.Outcome) engine.Line {
		return engine.Line{GameID: 1, Action: action, Reason: reason, Outcome: outcome}
	}
	cases := []struct {
		line engine.Line
		ok   bool
		want string
	}{
		{engine.Line{}, false, "Not Synced"},
		{line(savesync.ActionConflict, savesync.ReasonConflictBothChanged, engine.OutcomeRecorded), true, "Conflict"},
		{line(savesync.ActionSkip, savesync.ReasonSkipLegacySaves, engine.OutcomeSkipped), true, "Needs Migrating"},
		{line(savesync.ActionSkip, savesync.ReasonNeedsChannelChoice, engine.OutcomeSkipped), true, "Pick a Channel"},
		{line(savesync.ActionPush, savesync.ReasonPushLocalChanged, engine.OutcomeFailed), true, "Failed"},
		{line(savesync.ActionSkip, savesync.ReasonUntracked, engine.OutcomeSkipped), true, "Not in RomM"},
		{line(savesync.ActionPush, savesync.ReasonPushLocalChanged, engine.OutcomeDone), true, "Up to Date"},
		{line(savesync.ActionDownload, savesync.ReasonDownloadServerAhead, engine.OutcomeDone), true, "Up to Date"},
		{line(savesync.ActionNothing, savesync.ReasonNothingUpToDate, engine.OutcomeSkipped), true, "Up to Date"},
	}
	for _, c := range cases {
		if got := syncStatusLabel(c.line, c.ok); got != c.want {
			t.Errorf("%s/%s = %q want %q", c.line.Reason, c.line.Outcome, got, c.want)
		}
	}
}

func TestSaveTimelineOutcome(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubGameOptions(t, true, twoChannels, noLatest, selectOption(2))
	out, err := s.gameOptions(Outcome{GameID: 42, Title: "Zelda"})
	got := outcomeOf(out)
	if err != nil || got.Kind != OutcomeOpenTimeline || got.GameID != 42 || got.Title != "Zelda" {
		t.Errorf("outcome = %+v err = %v", out, err)
	}
}

func TestGameOptionKinds(t *testing.T) {
	want := []gameOption{gameOptionSaveChannel, gameOptionSyncStatus, gameOptionTimeline, gameOptionShowQR}
	if got := gameOptionKinds(); !slices.Equal(got, want) {
		t.Errorf("kinds = %v", got)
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
	if r, ok := routes()[ScreenGameOptions][OutcomeSignedOut]; !ok || r.next != ScreenSplash || !r.clear {
		t.Errorf("signed out route = %+v %v", r, ok)
	}
}

func runningRefresh(t *testing.T, s *screens) *atomic.Bool {
	t.Helper()
	var finished atomic.Bool
	running := make(chan struct{})
	if !s.background.start(context.Background(), func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		finished.Store(true)
		return ctx.Err()
	}) {
		t.Fatal("the background refresh was never paused")
	}
	t.Cleanup(s.background.stopAndWait)
	<-running
	return &finished
}

func TestGameOptionsPausesRefresh(t *testing.T) {
	s := syncScreens(t, "dev-1")
	finished := runningRefresh(t, s)
	var restarted *atomic.Bool
	st := stubGameOptions(t, true, twoChannels, noLatest, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		restarted = runningRefresh(t, s)
		return startOn(2)(items)
	})
	var channelsAfter bool
	syncChannels = func(_ *grout.Grout, _ context.Context, ref grout.GameRef) ([]engine.ChannelInfo, error) {
		channelsAfter = finished.Load()
		return twoChannels(ref)
	}
	var chooseAfter bool
	chooseChannel = func(_ *grout.Grout, _ context.Context, o grout.ChooseOptions) (engine.Report, error) {
		chooseAfter = restarted.Load()
		return chooseLine(o)
	}
	if _, err := s.gameOptions(Outcome{GameID: 42}); err != nil {
		t.Fatal(err)
	}
	if !channelsAfter {
		t.Error("channels loaded before the background refresh finished")
	}
	if !chooseAfter {
		t.Error("channel chosen before the background refresh finished")
	}
	if want := []string{"Loading save channels...", "Syncing saves..."}; !slices.Equal(st.waits, want) {
		t.Errorf("waits = %v, want %v", st.waits, want)
	}
}

func TestGameOptionsKeepsFinishedRefresh(t *testing.T) {
	s := syncScreens(t, "dev-1")
	finishedRefresh(t, &s.background)
	stubGameOptions(t, true, twoChannels, noLatest, startOn(2))
	if _, err := s.gameOptions(Outcome{GameID: 42}); err != nil {
		t.Fatal(err)
	}
	if !s.background.started {
		t.Error("opening Game Options reset a finished background refresh")
	}
}
