package ui

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

var timelineNow = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func timelineSnap(id, parent int, channel, device string, own bool, ago time.Duration) grout.TimelineSnapshot {
	return grout.TimelineSnapshot{ID: id, ParentID: parent, ChannelID: channel, Device: device, IsOwn: own, CreatedAt: timelineNow.Add(-ago)}
}

func twoChannelTimeline() grout.Timeline {
	return grout.Timeline{
		Channels: []grout.TimelineChannel{
			{ID: "main", Label: "Main", IsOwn: true, CurrentID: 5},
			{ID: "alt", Label: "Handheld", CurrentID: 4},
		},
		Snapshots: []grout.TimelineSnapshot{
			timelineSnap(5, 3, "main", "Brick", true, 5*time.Minute),
			timelineSnap(4, 3, "alt", "Anbernic", false, 3*time.Hour),
			timelineSnap(3, 0, "main", "Brick", true, 2*24*time.Hour),
		},
	}
}

func rowTexts(rows []gaba.GraphRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.Text
	}
	return out
}

func TestTimelineRowsText(t *testing.T) {
	stubClock(t)
	rows, _ := timelineRows(twoChannelTimeline(), true)
	want := []string{
		"5 minutes ago · This device · Main · current",
		"3 hours ago · Anbernic · Handheld · current",
		"2 days ago · This device · Main",
	}
	if got := rowTexts(rows); !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}

	single := grout.Timeline{
		Channels: []grout.TimelineChannel{{ID: "main", Label: "Main", CurrentID: 2}},
		Snapshots: []grout.TimelineSnapshot{
			timelineSnap(2, 1, "main", "Anbernic", false, 30*time.Second),
			timelineSnap(1, 0, "main", "", false, time.Hour),
		},
	}
	rows, _ = timelineRows(single, false)
	want = []string{"30 seconds ago · Anbernic · current", "1 hour ago · Unknown device"}
	if got := rowTexts(rows); !slices.Equal(got, want) {
		t.Errorf("single rows = %q, want %q", got, want)
	}
	if !rows[0].Current || rows[1].Current {
		t.Errorf("current = %v, %v", rows[0].Current, rows[1].Current)
	}
}

func TestTimelineRowsLanes(t *testing.T) {
	stubClock(t)
	rows, lanes := timelineRows(twoChannelTimeline(), true)
	if lanes != 2 {
		t.Errorf("lanes = %d, want 2", lanes)
	}
	for i, want := range []struct{ id, parent, lane int }{{5, 3, 0}, {4, 3, 1}, {3, 0, 0}} {
		r := rows[i]
		if r.ID != want.id || r.ParentID != want.parent || r.Lane != want.lane {
			t.Errorf("row %d = id %d parent %d lane %d, want %+v", i, r.ID, r.ParentID, r.Lane, want)
		}
		sn, ok := r.Metadata.(grout.TimelineSnapshot)
		if !ok || sn.ID != want.id {
			t.Errorf("row %d metadata = %+v", i, r.Metadata)
		}
	}
}

func stubClock(t *testing.T) {
	t.Helper()
	previous := clock
	t.Cleanup(func() { clock = previous })
	clock = func() time.Time { return timelineNow }
}

type timelineStubs struct {
	cursors  []string
	graphs   []gaba.GraphListOptions
	waits    []string
	waitOpts []gaba.ProcessMessageOptions
	messages []string
	footers  [][]gaba.FooterHelpItem
}

func stubTimeline(t *testing.T, pages map[string]grout.Timeline, fail error, pick func(gaba.GraphListOptions) (*gaba.GraphListResult, error)) *timelineStubs {
	t.Helper()
	stubClock(t)
	st := &timelineStubs{}
	previousTimeline, previousGraph, previousWait, previousMessage := saveTimeline, showGraphList, waitForSync, showTimelineMessage
	t.Cleanup(func() {
		saveTimeline, showGraphList, waitForSync, showTimelineMessage = previousTimeline, previousGraph, previousWait, previousMessage
	})
	saveTimeline = func(_ *grout.Grout, _ context.Context, ref grout.GameRef, cursor string) (grout.Timeline, error) {
		if ref.ID != 7 {
			t.Errorf("game ref = %+v", ref)
		}
		st.cursors = append(st.cursors, cursor)
		if fail != nil {
			return grout.Timeline{}, fail
		}
		return pages[cursor], nil
	}
	showGraphList = func(o gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		st.graphs = append(st.graphs, o)
		return pick(o)
	}
	waitForSync = func(message string, opts gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		st.waitOpts = append(st.waitOpts, opts)
		<-finished
		return false
	}
	showTimelineMessage = func(message string, footer []gaba.FooterHelpItem) {
		st.messages = append(st.messages, message)
		st.footers = append(st.footers, footer)
	}
	return st
}

func TestTimelineLoadsMore(t *testing.T) {
	first := twoChannelTimeline()
	first.Next = "page-2"
	second := grout.Timeline{
		Channels:  first.Channels,
		Snapshots: []grout.TimelineSnapshot{timelineSnap(2, 1, "main", "Brick", true, 3*24*time.Hour)},
		Next:      "page-3",
	}
	third := grout.Timeline{Channels: first.Channels}
	s := syncScreens(t, "dev-1")
	actions := []gaba.GraphListResult{
		{Action: gaba.GraphListLoadMore, Selected: 2, VisibleStartIndex: 1},
		{Action: gaba.GraphListLoadMore, Selected: 3, VisibleStartIndex: 2},
		{Action: gaba.GraphListSelected, Selected: 3, VisibleStartIndex: 2},
	}
	st := stubTimeline(t, map[string]grout.Timeline{"": first, "page-2": second, "page-3": third}, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		r := actions[0]
		actions = actions[1:]
		return &r, nil
	})
	out, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"", "page-2", "page-3"}; !slices.Equal(st.cursors, want) {
		t.Errorf("cursors = %q, want %q", st.cursors, want)
	}
	if len(st.graphs) != 3 {
		t.Fatalf("graphs = %d", len(st.graphs))
	}
	if g := st.graphs[0]; len(g.Rows) != 3 || !g.MoreAvailable || g.Lanes != 2 || !g.UseSmallTitle {
		t.Errorf("first graph = %+v", g)
	}
	if g := st.graphs[1]; len(g.Rows) != 4 || g.Rows[3].ID != 2 || !g.MoreAvailable || g.SelectedIndex != 2 || g.VisibleStartIndex != 1 {
		t.Errorf("second graph rows %d more %v index %d start %d", len(g.Rows), g.MoreAvailable, g.SelectedIndex, g.VisibleStartIndex)
	}
	if g := st.graphs[2]; len(g.Rows) != 4 || g.MoreAvailable || g.SelectedIndex != 3 || g.VisibleStartIndex != 2 {
		t.Errorf("third graph rows %d more %v index %d start %d", len(g.Rows), g.MoreAvailable, g.SelectedIndex, g.VisibleStartIndex)
	}
	if got := footerPairs(st.graphs[0].FooterHelpItems); !slices.Equal(got, []string{"B Back", "A Select"}) {
		t.Errorf("footer = %v", got)
	}
	if len(st.waits) == 0 || st.waits[0] != "Loading timeline..." || st.waitOpts[0].CancelButton != icons.VirtualButtonB {
		t.Errorf("waits = %q opts = %+v", st.waits, st.waitOpts)
	}
	got := outcomeOf(out)
	if got.Kind != OutcomeOpenSnapshot || got.Snapshot == nil || got.Snapshot.ID != 2 {
		t.Errorf("outcome = %+v", got)
	}
}

func TestTimelineTitle(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubTimeline(t, map[string]grout.Timeline{"": twoChannelTimeline()}, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		return nil, gaba.ErrCancelled
	})
	out, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := st.graphs[0].Title; got != "Save Timeline" {
		t.Errorf("title = %q", got)
	}
	if got := timelineTitle("Zelda"); got != "Zelda - Save Timeline" {
		t.Errorf("game title = %q", got)
	}
}

func TestTimelineUnavailable(t *testing.T) {
	s := syncScreens(t, "dev-1")
	never := func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		t.Error("graph list shown")
		return nil, gaba.ErrCancelled
	}
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("dial tcp: refused")}
	st := stubTimeline(t, nil, unreachable, never)
	out, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if !slices.Equal(st.messages, []string{"Save timeline is not available right now."}) {
		t.Errorf("messages = %q", st.messages)
	}
	if got := footerPairs(st.footers[0]); !slices.Equal(got, []string{"B Back"}) {
		t.Errorf("footer = %v", got)
	}

	st = stubTimeline(t, nil, &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}, never)
	out, err = s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7})
	if err != nil || outcomeOf(out).Kind != OutcomeSignedOut {
		t.Fatalf("401 outcome = %+v err = %v", out, err)
	}
	if len(st.messages) != 0 {
		t.Errorf("401 messages = %q", st.messages)
	}
}

func TestTimelineLoadCancelled(t *testing.T) {
	s := syncScreens(t, "dev-1")
	st := stubTimeline(t, map[string]grout.Timeline{"": twoChannelTimeline()}, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		t.Error("graph list shown")
		return nil, gaba.ErrCancelled
	})
	waitForSync = func(message string, _ gaba.ProcessMessageOptions, _ <-chan struct{}) bool {
		st.waits = append(st.waits, message)
		return true
	}
	out, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
}

func TestTimelineKeepsPlaceAfterDetail(t *testing.T) {
	s := syncScreens(t, "dev-1")
	picks := []*gaba.GraphListResult{{Action: gaba.GraphListSelected, Selected: 1, VisibleStartIndex: 1}, nil}
	st := stubTimeline(t, map[string]grout.Timeline{"": twoChannelTimeline()}, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		p := picks[0]
		picks = picks[1:]
		if p == nil {
			return nil, gaba.ErrCancelled
		}
		return p, nil
	})
	in := Outcome{Kind: OutcomeOpenTimeline, GameID: 7}
	if out, err := s.saveTimelineList(in); err != nil || outcomeOf(out).Kind != OutcomeOpenSnapshot {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if _, err := s.saveTimelineList(in); err != nil {
		t.Fatal(err)
	}
	if len(st.cursors) != 1 {
		t.Errorf("cursors = %q, want the timeline kept", st.cursors)
	}
	if g := st.graphs[1]; g.SelectedIndex != 1 || g.VisibleStartIndex != 1 {
		t.Errorf("reopened at %d start %d", g.SelectedIndex, g.VisibleStartIndex)
	}
	if s.timeline != nil {
		t.Errorf("timeline kept after back")
	}
}

func TestSnapshotDetailSections(t *testing.T) {
	s := syncScreens(t, "dev-1")
	stubClock(t)
	sn := grout.TimelineSnapshot{
		ID:              9,
		ChannelID:       "alt",
		Device:          "Anbernic",
		Client:          "grout",
		CreatedAt:       time.Date(2026, 12, 10, 18, 30, 0, 0, time.UTC),
		IsHardcore:      true,
		FileName:        "zelda.srm",
		FileSize:        2048,
		Emulator:        "RetroArch",
		EmulatorVersion: "1.19",
		Core:            "gambatte",
		CoreVersion:     "0.5",
		HeldBy: []grout.TimelineHolder{
			{Device: "Brick", IsOwn: true, SyncedAt: timelineNow.Add(-5 * time.Minute)},
			{Device: "Anbernic", SyncedAt: timelineNow.Add(-2 * time.Hour)},
		},
		Screenshot: &romm.ScreenshotRef{ID: 3, DownloadPath: "/shots/3.png"},
	}
	s.timeline = &timelineView{gameID: 7, tl: twoChannelTimeline()}

	var shown [][]gaba.Section
	var titles []string
	fetched := make(chan romm.ScreenshotRef, 1)
	previousShow, previousShot := showSnapshotDetail, snapshotScreenshot
	t.Cleanup(func() { showSnapshotDetail, snapshotScreenshot = previousShow, previousShot })
	showSnapshotDetail = func(title string, sections []gaba.Section) error {
		titles = append(titles, title)
		shown = append(shown, sections)
		return nil
	}
	snapshotScreenshot = func(_ *grout.Grout, ctx context.Context, shot romm.ScreenshotRef, progress func(library.Progress)) (string, error) {
		fetched <- shot
		progress(library.Progress{BytesDone: 1, BytesTotal: 2})
		<-ctx.Done()
		return "", ctx.Err()
	}
	out, err := s.snapshotDetail(Outcome{Kind: OutcomeOpenSnapshot, Snapshot: &sn})
	if err != nil || outcomeOf(out).Kind != OutcomeBack {
		t.Fatalf("outcome = %+v err = %v", out, err)
	}
	if got := <-fetched; got.ID != 3 {
		t.Errorf("screenshot = %+v", got)
	}
	sections := shown[0]
	if len(sections) != 3 {
		t.Fatalf("sections = %+v", sections)
	}
	if sections[0].Type != gaba.SectionTypeImage || sections[0].ImageLoad == nil {
		t.Errorf("screenshot section = %+v", sections[0])
	}
	if state, _, _ := sections[0].ImageLoad.Snapshot(); state != gaba.ImageFailed {
		t.Errorf("load state = %v, want failed after the screen closed", state)
	}
	var rows []string
	for _, m := range sections[1].Metadata {
		rows = append(rows, m.Label+": "+m.Value)
	}
	want := []string{
		"Time: Dec 10, 2026 18:30",
		"Device: Anbernic (grout)",
		"Channel: Handheld",
		"Hardcore: Yes",
		"Emulator: RetroArch 1.19",
		"Core: gambatte 0.5",
		"File: zelda.srm",
		"Size: 2.0 KB",
	}
	if !slices.Equal(rows, want) {
		t.Errorf("rows = %q, want %q", rows, want)
	}
	if sections[2].Title != "Held by" {
		t.Errorf("held by title = %q", sections[2].Title)
	}
	var held []string
	for _, m := range sections[2].Metadata {
		held = append(held, m.Label+": "+m.Value)
	}
	if want := []string{"This device: 5 minutes ago", "Anbernic: 2 hours ago"}; !slices.Equal(held, want) {
		t.Errorf("held by = %q, want %q", held, want)
	}

	bare := grout.TimelineSnapshot{ID: 10, ChannelID: "main", IsOwn: true, Device: "Brick", CreatedAt: sn.CreatedAt}
	snapshotScreenshot = func(*grout.Grout, context.Context, romm.ScreenshotRef, func(library.Progress)) (string, error) {
		t.Error("screenshot fetched without one")
		return "", nil
	}
	if _, err := s.snapshotDetail(Outcome{Kind: OutcomeOpenSnapshot, Snapshot: &bare}); err != nil {
		t.Fatal(err)
	}
	sections = shown[1]
	for _, sec := range sections {
		if sec.Type == gaba.SectionTypeImage {
			t.Errorf("image section without a screenshot: %+v", sec)
		}
	}
	rows = nil
	for _, m := range sections[0].Metadata {
		rows = append(rows, m.Label+": "+m.Value)
	}
	if want := []string{"Time: Dec 10, 2026 18:30", "Device: This device", "Channel: Main", "Hardcore: No"}; !slices.Equal(rows, want) {
		t.Errorf("bare rows = %q, want %q", rows, want)
	}
}

func TestTimelineRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenPlatform, ScreenGames)
	step(t, tbl, stack, ScreenGames, OutcomeOpenGame, ScreenDetails)
	step(t, tbl, stack, ScreenDetails, OutcomeOptions, ScreenGameOptions)
	step(t, tbl, stack, ScreenGameOptions, OutcomeOpenTimeline, ScreenSaveTimeline)
	step(t, tbl, stack, ScreenSaveTimeline, OutcomeOpenSnapshot, ScreenSnapshotDetail)
	step(t, tbl, stack, ScreenSnapshotDetail, OutcomeBack, ScreenSaveTimeline)
	step(t, tbl, stack, ScreenSaveTimeline, OutcomeBack, ScreenGameOptions)
	step(t, tbl, stack, ScreenGameOptions, OutcomeOpenTimeline, ScreenSaveTimeline)
	step(t, tbl, stack, ScreenSaveTimeline, OutcomeSignedOut, ScreenSplash)
}

func TestSnapshotDetailErrorDropsTimeline(t *testing.T) {
	s := syncScreens(t, "dev-1")
	s.timeline = &timelineView{gameID: 7, tl: twoChannelTimeline()}
	previous := showSnapshotDetail
	t.Cleanup(func() { showSnapshotDetail = previous })
	boom := errors.New("draw failed")
	showSnapshotDetail = func(string, []gaba.Section) error { return boom }
	sn := timelineSnap(5, 3, "main", "Brick", true, time.Minute)
	if _, err := s.snapshotDetail(Outcome{Kind: OutcomeOpenSnapshot, Snapshot: &sn}); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if s.timeline != nil {
		t.Errorf("timeline kept after a detail error")
	}
}

func TestTimelinePausesRefresh(t *testing.T) {
	s := syncScreens(t, "dev-1")
	finished := runningRefresh(t, s)
	stubTimeline(t, nil, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		return nil, gaba.ErrCancelled
	})
	var after bool
	saveTimeline = func(_ *grout.Grout, _ context.Context, _ grout.GameRef, _ string) (grout.Timeline, error) {
		after = finished.Load()
		return twoChannelTimeline(), nil
	}
	if _, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7}); err != nil {
		t.Fatal(err)
	}
	if !after {
		t.Error("timeline loaded before the background refresh finished")
	}
}

func TestTimelineKeepsFinishedRefresh(t *testing.T) {
	s := syncScreens(t, "dev-1")
	finishedRefresh(t, &s.background)
	stubTimeline(t, nil, nil, func(gaba.GraphListOptions) (*gaba.GraphListResult, error) {
		return nil, gaba.ErrCancelled
	})
	saveTimeline = func(_ *grout.Grout, _ context.Context, _ grout.GameRef, _ string) (grout.Timeline, error) {
		return twoChannelTimeline(), nil
	}
	if _, err := s.saveTimelineList(Outcome{Kind: OutcomeOpenTimeline, GameID: 7}); err != nil {
		t.Fatal(err)
	}
	if !s.background.started {
		t.Error("opening the timeline reset a finished background refresh")
	}
}
