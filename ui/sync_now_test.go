package ui

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

func syncScreens(t *testing.T, deviceID string) *screens {
	t.Helper()
	dir := t.TempDir()
	cfg := &config.Config{Hosts: []config.Host{{RootURI: "http://romm.test", Token: "tok", DeviceID: deviceID}}}
	if err := config.Save(dir, cfg); err != nil {
		t.Fatal(err)
	}
	g, err := grout.Open(context.Background(), grout.Options{
		DataDir:    dir,
		FirmwareID: "testfw",
		Env:        map[string]string{"GROUT_ROOT": t.TempDir()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	return &screens{ctx: context.Background(), g: g, refreshIcon: gaba.NewDynamicStatusBarIcon("")}
}

func pushLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionPush, Outcome: engine.OutcomeDone}
}

func upToDateLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionNothing, Reason: savesync.ReasonNothingUpToDate, Outcome: engine.OutcomeDone}
}

func conflictLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionConflict, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeRecorded}
}

func channelChoiceLine(id int) engine.Line {
	return engine.Line{GameID: id, Action: savesync.ActionSkip, Reason: savesync.ReasonNeedsChannelChoice, Outcome: engine.OutcomeSkipped}
}

func untrackedLine(path string) engine.Line {
	return engine.Line{RomPath: path, Action: savesync.ActionSkip, Reason: savesync.ReasonUntracked, Outcome: engine.OutcomeSkipped}
}

type syncStubs struct {
	mu       sync.Mutex
	options  []grout.SyncOptions
	waits    []string
	waitOpts []gaba.ProcessMessageOptions
	messages []string
}

func stubSyncNow(t *testing.T, run func(grout.SyncOptions) (engine.Report, error), cancel bool, conflicts []grout.PendingConflict) *syncStubs {
	t.Helper()
	st := &syncStubs{}
	previousRun, previousWait, previousConflicts, previousMessage := runSync, waitForSync, pendingConflicts, showSyncMessage
	t.Cleanup(func() {
		runSync, waitForSync, pendingConflicts, showSyncMessage = previousRun, previousWait, previousConflicts, previousMessage
	})
	runSync = func(_ *grout.Grout, _ context.Context, o grout.SyncOptions, _ func(library.Progress)) (engine.Report, error) {
		st.mu.Lock()
		st.options = append(st.options, o)
		st.mu.Unlock()
		return run(o)
	}
	waitForSync = func(message string, opts gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		st.waitOpts = append(st.waitOpts, opts)
		if cancel && len(st.waits) == 1 {
			return true
		}
		<-finished
		return false
	}
	pendingConflicts = func(*grout.Grout, context.Context) ([]grout.PendingConflict, error) {
		return conflicts, nil
	}
	showSyncMessage = func(message string) { st.messages = append(st.messages, message) }
	return st
}

func TestPlatformsFooterSync(t *testing.T) {
	cases := []struct {
		name   string
		device string
		kid    bool
		want   bool
	}{
		{"registered", "dev-1", false, true},
		{"kid mode", "dev-1", true, false},
		{"no device", "", false, false},
	}
	for _, c := range cases {
		s := syncScreens(t, c.device)
		s.kidMode.Store(c.kid)
		if got := s.syncAvailable(); got != c.want {
			t.Errorf("%s: syncAvailable = %v, want %v", c.name, got, c.want)
		}
		options := platformsListOptions(c.kid, s.syncAvailable(), nil)
		hasY := slices.Contains(footerPairs(options.FooterHelpItems), "Y Sync")
		if hasY != c.want {
			t.Errorf("%s: footer = %v", c.name, footerPairs(options.FooterHelpItems))
		}
		if bound := options.SecondaryActionButton == icons.VirtualButtonY; bound != c.want {
			t.Errorf("%s: secondary button = %v", c.name, options.SecondaryActionButton)
		}
	}
	if got, want := footerPairs(platformsFooter(false, true)), []string{"X Settings", "Y Sync", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
}

func TestSyncMenuRows(t *testing.T) {
	s := syncScreens(t, "dev-1")
	var seen []gaba.ListOptions
	previous := showList
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		seen = append(seen, o)
		return &gaba.ListResult{Items: o.Items, Selected: []int{1}, VisiblePosition: 1, Action: gaba.ListActionSelected}, nil
	}
	t.Cleanup(func() { showList = previous })
	out, err := s.syncMenu(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeOpenHistory {
		t.Errorf("outcome = %+v", out)
	}
	var labels []string
	for _, item := range seen[0].Items {
		labels = append(labels, item.Text)
	}
	if want := []string{"Sync Now", "History"}; !slices.Equal(labels, want) {
		t.Errorf("rows = %v, want %v", labels, want)
	}
	if seen[0].Title != "Sync" || !seen[0].UseSmallTitle {
		t.Errorf("title = %q small = %v", seen[0].Title, seen[0].UseSmallTitle)
	}
	if got, want := footerPairs(seen[0].FooterHelpItems), []string{"B Back", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v", got)
	}
	if seen[0].SelectedIndex != 0 {
		t.Errorf("first open index = %d", seen[0].SelectedIndex)
	}
	if _, err := s.syncMenu(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if seen[1].SelectedIndex != 1 {
		t.Errorf("reopened index = %d, want 1", seen[1].SelectedIndex)
	}
}

func TestSyncMenuFirstRowSyncsNow(t *testing.T) {
	s := syncScreens(t, "dev-1")
	previous := showList
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		return &gaba.ListResult{Items: o.Items, Selected: []int{0}, Action: gaba.ListActionSelected}, nil
	}
	t.Cleanup(func() { showList = previous })
	out, err := s.syncMenu(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeSyncNow {
		t.Errorf("outcome = %+v err = %v", out, err)
	}
	showList = func(gaba.ListOptions) (*gaba.ListResult, error) { return nil, gaba.ErrCancelled }
	out, err = s.syncMenu(Outcome{})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("cancel outcome = %+v err = %v", out, err)
	}
}

func TestSyncNowStopClosesStop(t *testing.T) {
	s := syncScreens(t, "dev-1")
	partial := engine.Report{Stopped: true, Lines: []engine.Line{pushLine(1)}}
	st := stubSyncNow(t, func(o grout.SyncOptions) (engine.Report, error) {
		deadline := time.After(2 * time.Second)
		for !o.Stop() {
			select {
			case <-deadline:
				return engine.Report{}, errors.New("stop never turned true")
			case <-time.After(time.Millisecond):
			}
		}
		return partial, nil
	}, true, nil)
	out, err := s.syncNow(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeBack {
		t.Errorf("outcome = %+v", out)
	}
	if len(st.options) != 1 || st.options[0].Source != history.SourceUI || st.options[0].Stop == nil {
		t.Fatalf("options = %+v", st.options)
	}
	if want := []string{"Syncing saves...", "Stopping..."}; !slices.Equal(st.waits, want) {
		t.Errorf("waits = %v, want %v", st.waits, want)
	}
	first := st.waitOpts[0]
	if first.CancelButton != icons.VirtualButtonB || !first.ShowProgressBar || first.Progress == nil {
		t.Errorf("sync wait options = %+v", first)
	}
	if st.waitOpts[1].CancelButton != icons.VirtualButtonUnassigned {
		t.Errorf("stopping wait can be cancelled")
	}
	if want := []string{"Stopped before every game was checked."}; !slices.Equal(st.messages, want) {
		t.Errorf("messages = %v", st.messages)
	}
}

func TestSyncNowNextStep(t *testing.T) {
	conflict := []grout.PendingConflict{{GameID: 9, Game: "Zelda"}}
	cases := []struct {
		name      string
		report    engine.Report
		conflicts []grout.PendingConflict
		want      OutcomeKind
		runID     string
		fromSync  bool
		gameIDs   []int
		messages  []string
	}{
		{"pushed line", engine.Report{RunID: "r1", Lines: []engine.Line{pushLine(1)}}, nil, OutcomeOpenRun, "r1", true, nil, nil},
		{"conflicts open the run", engine.Report{RunID: "r1", Lines: []engine.Line{conflictLine(9)}}, conflict, OutcomeOpenRun, "r1", true, nil, nil},
		{"no run id", engine.Report{Lines: []engine.Line{pushLine(1)}}, nil, OutcomeBack, "", false, nil, []string{"Everything is up to date."}},
		{"no run id conflicts", engine.Report{Lines: []engine.Line{pushLine(1)}}, conflict, OutcomeResolve, "", false, nil, []string{"Everything is up to date."}},
		{"up to date only", engine.Report{RunID: "r1", Lines: []engine.Line{upToDateLine(1), upToDateLine(2)}}, nil, OutcomeBack, "", false, nil, []string{"Everything is up to date."}},
		{"stopped with no rows", engine.Report{RunID: "r1", Stopped: true, Lines: []engine.Line{upToDateLine(1)}}, nil, OutcomeBack, "", false, nil, []string{"Stopped before every game was checked."}},
	}
	for _, c := range cases {
		s := syncScreens(t, "dev-1")
		st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) { return c.report, nil }, false, c.conflicts)
		out, err := s.syncNow(Outcome{})
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := outcomeOf(out)
		if got.Kind != c.want || got.RunID != c.runID || got.FromSync != c.fromSync || !slices.Equal(got.GameIDs, c.gameIDs) {
			t.Errorf("%s: outcome = %+v, want %s run %q fromSync %v games %v", c.name, got, c.want, c.runID, c.fromSync, c.gameIDs)
		}
		if !slices.Equal(st.messages, c.messages) {
			t.Errorf("%s: messages = %v, want %v", c.name, st.messages, c.messages)
		}
	}
}

func TestSyncNowNoRowsStillResolves(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{RunID: "r1", Lines: []engine.Line{upToDateLine(1)}}, nil
	}, false, []grout.PendingConflict{{GameID: 9, Game: "Zelda"}})
	out, err := s.syncNow(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if outcomeOf(out).Kind != OutcomeResolve {
		t.Errorf("outcome = %+v", out)
	}
	if want := []string{"Everything is up to date."}; !slices.Equal(st.messages, want) {
		t.Errorf("messages = %v", st.messages)
	}
}

func TestSyncNowNoRowsPicksChannel(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
		return engine.Report{Lines: []engine.Line{channelChoiceLine(4)}}, nil
	}, false, nil)
	out, err := s.syncNow(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if got := outcomeOf(out); got.Kind != OutcomePickChannel || !slices.Equal(got.GameIDs, []int{4}) {
		t.Errorf("outcome = %+v", got)
	}
}

func TestSyncNowUnauthorizedSignsOut(t *testing.T) {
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
		st := stubSyncNow(t, func(grout.SyncOptions) (engine.Report, error) {
			return engine.Report{}, &grout.Error{Code: c.code, Err: errors.New(string(c.code))}
		}, false, nil)
		out, err := s.syncNow(Outcome{})
		if err != nil {
			t.Fatalf("%s: %v", c.code, err)
		}
		if outcomeOf(out).Kind != c.want {
			t.Errorf("%s: outcome = %+v, want %s", c.code, out, c.want)
		}
		if (len(st.messages) == 1) != c.message {
			t.Errorf("%s: messages = %v", c.code, st.messages)
		}
	}
}
