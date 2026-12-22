package grout

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"testing"
	"time"

	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

func TestGroupOf(t *testing.T) {
	for _, c := range []struct {
		line engine.Line
		want SyncGroup
	}{
		{engine.Line{Action: savesync.ActionPush, Outcome: engine.OutcomeDone}, SyncGroupUploaded},
		{engine.Line{Action: savesync.ActionDownload, Outcome: engine.OutcomeDone}, SyncGroupDownloaded},
		{engine.Line{Action: savesync.ActionConflict, Reason: savesync.ReasonConflictBothChanged, Outcome: engine.OutcomeRecorded}, SyncGroupConflict},
		{engine.Line{Action: savesync.ActionSkip, Reason: savesync.ReasonNeedsChannelChoice, Outcome: engine.OutcomeSkipped}, SyncGroupSkipped},
		{engine.Line{Action: savesync.ActionPush, Outcome: engine.OutcomeFailed}, SyncGroupFailed},
		{engine.Line{Action: savesync.ActionNothing, Reason: savesync.ReasonNothingUpToDate, Outcome: engine.OutcomeSkipped}, SyncGroupUpToDate},
		{engine.Line{Action: savesync.ActionAdopt, Outcome: engine.OutcomeDone}, SyncGroupUpToDate},
		{engine.Line{Action: savesync.ActionPush, Outcome: engine.OutcomePlanned}, SyncGroupSkipped},
	} {
		if got := GroupOf(c.line); got != c.want {
			t.Errorf("%+v: got %q want %q", c.line, got, c.want)
		}
	}
	if len(SyncGroups()) != 6 {
		t.Fatalf("groups = %v", SyncGroups())
	}
}

func TestSyncHistoryCounts(t *testing.T) {
	g := openTest(t)
	start := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	_, err := g.history.Save(history.Run{
		Source:  history.SourceLaunch,
		Scope:   history.ScopeGame,
		Phase:   engine.PhasePost,
		Started: start,
		Ended:   start.Add(time.Second),
		Stopped: true,
		Lines: []engine.Line{
			{GameID: 1, Action: savesync.ActionPush, Outcome: engine.OutcomeDone},
			{GameID: 2, Action: savesync.ActionConflict, Outcome: engine.OutcomeRecorded},
			{GameID: 3, Action: savesync.ActionNothing, Outcome: engine.OutcomeSkipped},
			{GameID: 4, Action: savesync.ActionNothing, Outcome: engine.OutcomeSkipped},
			{GameID: 5, Action: savesync.ActionAdopt, Outcome: engine.OutcomeDone},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	sums, err := g.SyncHistory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(sums) != 1 {
		t.Fatalf("summaries = %+v", sums)
	}
	s := sums[0]
	if s.Source != history.SourceLaunch || s.Scope != history.ScopeGame || !s.Stopped || !s.Started.Equal(start) || !s.Ended.Equal(start.Add(time.Second)) {
		t.Fatalf("summary = %+v", s)
	}
	if s.Counts[SyncGroupUploaded] != 1 || s.Counts[SyncGroupConflict] != 1 || s.Counts[SyncGroupUpToDate] != 3 || s.Counts[SyncGroupFailed] != 0 {
		t.Fatalf("counts = %v", s.Counts)
	}
	run, err := g.SyncHistoryRun(context.Background(), s.ID)
	if err != nil || len(run.Lines) != 5 {
		t.Fatalf("run = %+v err = %v", run, err)
	}
	_, err = g.SyncHistoryRun(context.Background(), "nope")
	wantCode(t, err, CodeBadRequest)
	line, got, ok, err := g.LatestSyncLine(context.Background(), 2)
	if err != nil || !ok || line.GameID != 2 || got.ID != s.ID {
		t.Fatalf("line = %+v run = %+v ok = %v err = %v", line, got, ok, err)
	}
}

func TestPendingConflictsListsAll(t *testing.T) {
	e := newSyncEnv(t)
	e.writeSave(t, 1, "local save")
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	r, err := e.g.Sync(context.Background(), SyncOptions{Source: history.SourceCLI}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 1)
	if l.Outcome != engine.OutcomeRecorded || l.Game == "" {
		t.Fatalf("line = %+v", l)
	}
	calls := len(e.srv.Calls())
	got, err := e.g.PendingConflicts(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("conflicts = %+v", got)
	}
	c := got[0]
	if c.GameID != 1 || c.Game != l.Game || c.Reason != l.Reason || c.RomPath != l.RomPath || c.RecordedAt.IsZero() {
		t.Fatalf("conflict = %+v line = %+v", c, l)
	}
	if n := len(e.srv.Calls()); n != calls {
		t.Fatalf("http calls %d -> %d", calls, n)
	}
}

func TestPendingConflictsOnlyOnCard(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.writeSave(t, 1, "local save")
	seedChannel(e.srv, "c1", 101, []byte("server save"))
	if _, err := e.g.Sync(ctx, SyncOptions{Source: history.SourceCLI}, nil); err != nil {
		t.Fatal(err)
	}
	e.remove(t, path.Join(e.romDir(t), "game1.gba"))
	if _, err := e.g.Scan(ctx, nil); err != nil {
		t.Fatal(err)
	}
	got, err := e.g.PendingConflicts(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("conflicts = %+v", got)
	}
	if _, err := e.g.Sync(ctx, SyncOptions{Source: history.SourceCLI}, nil); err != nil {
		t.Fatal(err)
	}
	if got, err = e.g.PendingConflicts(ctx); err != nil || len(got) != 0 {
		t.Fatalf("after sync conflicts = %+v err = %v", got, err)
	}
	records, err := engine.Records{DB: e.g.saves.DB}.Conflicts(ctx, "dev-1")
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].GameID != 1 {
		t.Fatalf("records = %+v", records)
	}
}

func TestUnknownSourceRejected(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	_, err := e.g.Sync(ctx, SyncOptions{Source: "robot"}, nil)
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.ResolveConflicts(ctx, ResolveOptions{Source: "robot", Choices: []ConflictChoice{{Ref: GameRef{ID: 1}, Choice: engine.ChoiceKeepLocal}}}, nil)
	wantCode(t, err, CodeBadRequest)
	_, err = e.g.ChooseChannel(ctx, ChooseOptions{Ref: GameRef{ID: 1}, Source: "robot"})
	wantCode(t, err, CodeBadRequest)
	if files := runFiles(t, e); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
}

func TestSaveRunAppendsMoves(t *testing.T) {
	e := newSyncEnv(t)
	ctx := context.Background()
	e.writeSave(t, 1, "local save")
	if _, err := e.g.Sync(ctx, SyncOptions{Source: history.SourceCLI, DryRun: true}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := e.g.SyncMoves(ctx, 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("dry run moves = %+v err = %v", got, err)
	}
	r, err := e.g.Sync(ctx, SyncOptions{Source: history.SourceCLI}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 1)
	got, err = e.g.SyncMoves(ctx, 10)
	if err != nil || len(got) != 1 {
		t.Fatalf("moves = %+v err = %v", got, err)
	}
	m := got[0]
	if m.DeviceID != "dev-1" || m.GameID != 1 || m.Game != l.Game || m.Direction != history.DirectionUpload || !m.At.Equal(onlyRun(t, e).Ended) {
		t.Fatalf("move = %+v line = %+v", m, l)
	}
	if _, err := os.Stat(filepath.Join(e.dataDir, "logs", "sync-moves.jsonl")); err != nil {
		t.Fatal(err)
	}
}
