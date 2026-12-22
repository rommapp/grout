package grout

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type SyncGroup string

const (
	SyncGroupUploaded   SyncGroup = "uploaded"
	SyncGroupDownloaded SyncGroup = "downloaded"
	SyncGroupConflict   SyncGroup = "conflict"
	SyncGroupSkipped    SyncGroup = "skipped"
	SyncGroupFailed     SyncGroup = "failed"
	SyncGroupUpToDate   SyncGroup = "up_to_date"
)

func SyncGroups() []SyncGroup {
	return []SyncGroup{SyncGroupUploaded, SyncGroupDownloaded, SyncGroupConflict, SyncGroupSkipped, SyncGroupFailed, SyncGroupUpToDate}
}

func GroupOf(l engine.Line) SyncGroup {
	switch {
	case l.Outcome == engine.OutcomeFailed:
		return SyncGroupFailed
	case l.Action == savesync.ActionConflict:
		return SyncGroupConflict
	case l.Action == savesync.ActionPush && l.Outcome == engine.OutcomeDone:
		return SyncGroupUploaded
	case l.Action == savesync.ActionDownload && l.Outcome == engine.OutcomeDone:
		return SyncGroupDownloaded
	case l.Action == savesync.ActionNothing || l.Action == savesync.ActionAdopt:
		return SyncGroupUpToDate
	}
	return SyncGroupSkipped
}

type SyncRunSummary struct {
	ID      string
	Source  history.Source
	Scope   history.Scope
	Started time.Time
	Ended   time.Time
	Stopped bool
	Counts  map[SyncGroup]int
}

type PendingConflict struct {
	GameID     int
	Game       string
	RomPath    string
	Reason     savesync.Reason
	RecordedAt time.Time
}

func checkSource(s history.Source) (history.Source, error) {
	if s == "" {
		return history.SourceCLI, nil
	}
	if !slices.Contains(history.Sources(), s) {
		return "", newError(CodeBadRequest, fmt.Errorf("unknown sync source %q", s))
	}
	return s, nil
}

func (g *Grout) saveRun(rep *engine.Report, source history.Source, scope history.Scope, started time.Time) {
	if rep.DryRun || len(rep.Lines) == 0 {
		return
	}
	phase := rep.Phase
	if phase == "" {
		phase = engine.PhaseAll
	}
	ended := time.Now()
	id, err := g.history.Save(history.Run{
		Source:  source,
		Scope:   scope,
		Phase:   phase,
		Started: started,
		Ended:   ended,
		Stopped: rep.Stopped,
		Lines:   rep.Lines,
	})
	if err != nil {
		g.log.Warn("saving sync run", "err", err)
		return
	}
	rep.RunID = id
	if err := g.moves.Append(history.MovesOf(rep.Lines, g.deviceID(), ended)); err != nil {
		g.log.Warn("logging save moves", "err", err)
	}
}

func (g *Grout) deviceID() string {
	if cfg, _ := g.settings(); len(cfg.Hosts) > 0 {
		return cfg.Hosts[0].DeviceID
	}
	return ""
}

func summarize(r history.Run) SyncRunSummary {
	counts := make(map[SyncGroup]int, len(SyncGroups()))
	for _, grp := range SyncGroups() {
		counts[grp] = 0
	}
	for _, l := range r.Lines {
		counts[GroupOf(l)]++
	}
	return SyncRunSummary{
		ID:      r.ID,
		Source:  r.Source,
		Scope:   r.Scope,
		Started: r.Started,
		Ended:   r.Ended,
		Stopped: r.Stopped,
		Counts:  counts,
	}
}

func (g *Grout) SyncHistory(ctx context.Context) ([]SyncRunSummary, error) {
	_, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	out := []SyncRunSummary{}
	err = g.history.Each(func(r history.Run) bool {
		out = append(out, summarize(r))
		return true
	})
	if err != nil {
		return nil, newError(CodeStorage, err)
	}
	return out, nil
}

func (g *Grout) SyncHistoryRun(ctx context.Context, id string) (history.Run, error) {
	_, end, err := g.begin(ctx)
	if err != nil {
		return history.Run{}, err
	}
	defer end()
	r, err := g.history.Read(id)
	if errors.Is(err, history.ErrUnknownRun) {
		return history.Run{}, newError(CodeBadRequest, fmt.Errorf("%w %q", err, id))
	}
	if err != nil {
		return history.Run{}, newError(CodeStorage, err)
	}
	return r, nil
}

func (g *Grout) SyncMoves(ctx context.Context, limit int) ([]history.Move, error) {
	_, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	moves, err := g.moves.Newest(g.deviceID(), limit)
	if err != nil {
		return nil, newError(CodeStorage, err)
	}
	return moves, nil
}

func (g *Grout) LatestSyncLine(ctx context.Context, gameID int) (engine.Line, history.Run, bool, error) {
	_, end, err := g.begin(ctx)
	if err != nil {
		return engine.Line{}, history.Run{}, false, err
	}
	defer end()
	l, r, ok, err := g.history.Latest(gameID)
	if err != nil {
		return engine.Line{}, history.Run{}, false, newError(CodeStorage, err)
	}
	return l, r, ok, nil
}

func (g *Grout) PendingConflicts(ctx context.Context) ([]PendingConflict, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	conflicts, err := engine.Records{DB: g.saves.DB}.Conflicts(ctx, g.deviceID())
	if err != nil {
		return nil, classify(ctx, err, CodeStorage)
	}
	lib := g.snapshot()
	out := make([]PendingConflict, 0, len(conflicts))
	for _, c := range conflicts {
		d, ok, err := lib.GameDetail(ctx, c.GameID)
		if err != nil {
			return nil, classify(ctx, err, CodeStorage)
		}
		if !ok {
			continue
		}
		launch, local, err := lib.LaunchFile(ctx, c.GameID)
		if errors.Is(err, library.ErrUnknownGame) {
			continue
		}
		if err != nil {
			return nil, classify(ctx, err, CodeStorage)
		}
		if !local {
			continue
		}
		out = append(out, PendingConflict{GameID: c.GameID, Game: d.Name, RomPath: launch, Reason: c.Reason, RecordedAt: c.RecordedAt})
	}
	return out, nil
}
