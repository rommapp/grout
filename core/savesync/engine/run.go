package engine

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

const channelBatchSize = 50

type RunOptions struct {
	Phase   Phase
	DryRun  bool
	Migrate bool
	Stop    func() bool
}

type gameResult struct {
	line     Line
	local    *local
	appeared bool
	err      error
}

func (e *Engine) Run(ctx context.Context, games []Game, untracked []string, o RunOptions, progress func(done, total int)) (Report, error) {
	report := Report{Phase: o.Phase, DryRun: o.DryRun}
	for _, p := range untracked {
		report.Lines = append(report.Lines, Line{
			RomPath: p,
			Action:  savesync.ReasonUntracked.Action(),
			Reason:  savesync.ReasonUntracked,
			Outcome: OutcomeSkipped,
		})
	}
	done := 0
	tick := func() {
		done++
		if progress != nil {
			progress(done, len(games))
		}
	}
	stopped := func() bool {
		if o.Stop != nil && o.Stop() {
			report.Stopped = true
			return true
		}
		return false
	}
	for start := 0; start < len(games); start += channelBatchSize {
		if stopped() {
			return report, nil
		}
		batch := games[start:min(start+channelBatchSize, len(games))]
		channels, err := e.Server.Channels(ctx, e.DeviceID, romFileIDs(batch))
		if err != nil {
			if stopsRun(err) {
				return report, err
			}
			for _, g := range batch {
				report.Lines = append(report.Lines, failedLine(newLine(g), err))
				tick()
			}
			continue
		}
		legacy, savesErr := e.legacySaves(ctx, batch, channels)
		if stopsRun(savesErr) {
			return report, savesErr
		}
		for i, g := range batch {
			if i > 0 && stopped() {
				return report, nil
			}
			if err := ctx.Err(); err != nil {
				return report, err
			}
			if savesErr != nil && legacyCandidate(g, channels) {
				report.Lines = append(report.Lines, failedLine(newLine(g), savesErr))
				tick()
				continue
			}
			var save *romm.Save
			if s, ok := legacy[g.ID]; ok {
				save = &s
			}
			line, err := e.runGame(ctx, g, channelsFor(channels, g.RomFileID), save, o)
			report.Lines = append(report.Lines, line)
			if err != nil {
				return report, err
			}
			tick()
		}
	}
	return report, nil
}

func channelsFor(channels []romm.Channel, romFileID int) []romm.Channel {
	var out []romm.Channel
	for _, c := range channels {
		if c.RomFileID != nil && *c.RomFileID == romFileID {
			out = append(out, c)
		}
	}
	return out
}

func newLine(g Game) Line {
	return Line{GameID: g.ID, Game: g.Name, RomFileID: g.RomFileID, RomPath: g.Launch}
}

func failedLine(line Line, err error) Line {
	if line.Reason == "" {
		line.Reason = savesync.ReasonFailed
		line.Action = savesync.ReasonFailed.Action()
	}
	line.Outcome = OutcomeFailed
	line.Error = err.Error()
	line.Err = err
	return line
}

func (e *Engine) runGame(ctx context.Context, g Game, channels []romm.Channel, legacy *romm.Save, o RunOptions) (Line, error) {
	line, err := e.runGameOnce(ctx, g, channels, legacy, o)
	if o.Phase == PhasePost && !o.DryRun {
		line = e.clearPreState(ctx, g, line)
	}
	return line, err
}

func (e *Engine) clearPreState(ctx context.Context, g Game, line Line) Line {
	rec, ok, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID)
	if err == nil && ok && len(rec.PreState) > 0 {
		err = e.Records.SetPreState(ctx, e.DeviceID, g.RomFileID, nil)
	}
	if err != nil && line.Outcome != OutcomeFailed {
		return failedLine(line, err)
	}
	return line
}

func (e *Engine) runGameOnce(ctx context.Context, g Game, channels []romm.Channel, legacy *romm.Save, o RunOptions) (Line, error) {
	res := e.syncGame(ctx, g, channels, legacy, o)
	if stopsRun(res.err) {
		return res.line, res.err
	}
	if res.appeared {
		relisted, err := e.Server.Channels(ctx, e.DeviceID, []int{g.RomFileID})
		switch {
		case stopsRun(err):
			return failedLine(res.line, err), err
		case err != nil:
			return failedLine(res.line, fmt.Errorf("listing channels for %s: %w", g.Name, err)), nil
		}
		migrated := res.line.MigratedFrom
		if migrated != nil {
			legacy = nil
		}
		res = e.syncGame(ctx, g, channelsFor(relisted, g.RomFileID), legacy, o)
		res.line.MigratedFrom = migrated
		if stopsRun(res.err) {
			return res.line, res.err
		}
		if res.appeared {
			return failedLine(res.line, errChannelAppeared), nil
		}
	}
	line := res.line
	if o.Phase == PhasePre && !o.DryRun && res.local != nil && res.local.PreState != nil && line.Outcome != OutcomeDone && line.Outcome != OutcomeFailed {
		if err := e.Records.SetPreState(ctx, e.DeviceID, g.RomFileID, res.local.PreState); err != nil {
			line = failedLine(line, err)
		}
	}
	return line, nil
}

func (e *Engine) syncGame(ctx context.Context, g Game, channels []romm.Channel, legacy *romm.Save, o RunOptions) gameResult {
	line := newLine(g)
	fail := func(err error) gameResult { return gameResult{line: failedLine(line, err)} }

	rec, hasRec, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return fail(err)
	}
	chosen, _, err := e.Records.Choice(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return fail(err)
	}
	pick := PickChannel(channels, rec.ChannelID, chosen, g.LegacyLabel)
	if pick.Seeded != "" && !o.DryRun {
		if err := e.Records.SetChoice(ctx, e.DeviceID, g.RomFileID, pick.Seeded); err != nil {
			return fail(err)
		}
	}
	if pick.Reason != "" {
		line.Reason = pick.Reason
		line.Action = pick.Reason.Action()
		line.Outcome = OutcomeSkipped
		return gameResult{line: line}
	}

	var recPtr *Record
	if hasRec {
		recPtr = &rec
	}
	l, err := e.measureGame(ctx, g, recPtr, o.Phase)
	if errors.Is(err, ErrNeedsChoice) {
		line.Reason = savesync.ReasonNeedsSigilChoice
		line.Action = savesync.ReasonNeedsSigilChoice.Action()
		line.Outcome = OutcomeSkipped
		return gameResult{line: line}
	}
	if err != nil {
		return fail(err)
	}

	t := target{Channel: pick.Channel, Create: pick.Create, Label: defaultChannelLabel}
	if pick.Channel != nil {
		t.Label = pick.Channel.Label
		line.ChannelID = pick.Channel.ID
	}
	line.ChannelLabel = t.Label

	var held, current *savesync.Point
	onPicked := hasRec && pick.Channel != nil && rec.ChannelID == pick.Channel.ID
	if onPicked {
		held = &savesync.Point{ID: rec.Held}
		if rec.Hashes.Content != "" {
			hashes := rec.Hashes
			held.Save = &hashes
		}
		line.RecordedHash = rec.Hashes.Content
	}
	if onPicked && pick.Channel.Current == nil {
		parent := rec.Held
		t.Parent = &parent
	}
	var snap *romm.Snapshot
	if pick.Channel != nil && pick.Channel.Current != nil {
		snap = pick.Channel.Current
		current = &savesync.Point{ID: snap.ID}
		line.ServerCurrent = &snap.ID
		if snap.Save != nil {
			current.Save = &savesync.Hashes{Content: snap.Save.ContentHash, Identity: snap.Save.IdentityHash}
			line.ServerHash = snap.Save.ContentHash
		}
	}
	if l.Save != nil {
		line.LocalHash = l.Save.Content
	}
	line.Format = l.Format
	line.Shape = l.Shape
	line.Emulator = l.Loc.Emulator
	line.SavePath = l.Path

	line.Core = l.Core
	d, err := e.decide(ctx, l, held, snap, current)
	if err != nil {
		return gameResult{line: failedLine(line, err), err: err}
	}
	line.Action = d.Action
	line.Reason = d.Reason
	line.Snapshot = d.Snapshot
	if err := e.describeStates(g, l, snap, d.Action, &line); err != nil {
		return fail(err)
	}

	res := gameResult{line: line, local: &l}
	if legacy != nil && legacyApplies(d.Reason, snap) {
		return e.holdLegacy(ctx, g, t, *legacy, o, res)
	}
	if err := e.act(ctx, g, t, l, snap, onPicked, rec, d, o, &res.line); err != nil {
		if errors.Is(err, errChannelAppeared) {
			res.appeared = true
			return res
		}
		res.line = failedLine(res.line, err)
		res.err = err
		return res
	}
	if !o.DryRun {
		e.rememberCore(ctx, g, res.line)
	}
	return res
}

func (e *Engine) act(ctx context.Context, g Game, t target, l local, snap *romm.Snapshot, onPicked bool, rec Record, d savesync.Decision, o RunOptions, line *Line) error {
	switch d.Action {
	case savesync.ActionNothing:
		line.Outcome = OutcomeSkipped
		if o.DryRun {
			return nil
		}
		return e.Records.ClearConflict(ctx, e.DeviceID, g.RomFileID)
	case savesync.ActionConflict:
		if !o.DryRun {
			if err := e.Records.PutConflict(ctx, e.DeviceID, e.conflictFor(g, t, l, snap, onPicked, rec, d)); err != nil {
				return err
			}
		}
		line.Outcome = OutcomeRecorded
		if o.DryRun {
			line.Outcome = OutcomePlanned
		}
		return nil
	}
	if d.Action == savesync.ActionPush && o.Phase == PhasePre ||
		d.Action != savesync.ActionPush && o.Phase == PhasePost {
		line.Outcome = OutcomeDeferred
		return nil
	}
	if o.DryRun {
		line.Outcome = OutcomePlanned
		return nil
	}
	switch d.Action {
	case savesync.ActionPush:
		return e.push(ctx, g, t, l, false, line)
	case savesync.ActionDownload:
		return e.download(ctx, g, t, l, *snap, false, line)
	case savesync.ActionAdopt:
		return e.adopt(ctx, g, t, l, *snap, line)
	}
	return fmt.Errorf("syncing %s: unexpected action %q", g.Name, d.Action)
}

func (e *Engine) conflictFor(g Game, t target, l local, snap *romm.Snapshot, onPicked bool, rec Record, d savesync.Decision) Conflict {
	c := Conflict{
		RomFileID:   g.RomFileID,
		GameID:      g.ID,
		ChannelID:   t.Channel.ID,
		Reason:      d.Reason,
		LocalShape:  l.Shape,
		LocalFormat: l.Format,
		RecordedAt:  e.Clock(),
	}
	if l.Save != nil {
		c.Local = *l.Save
	}
	if onPicked {
		c.HeldID = rec.Held
	}
	if snap != nil {
		c.CurrentID = snap.ID
		if snap.Save != nil {
			c.Current = savesync.Hashes{Content: snap.Save.ContentHash, Identity: snap.Save.IdentityHash}
		}
	}
	return c
}

func stopsRun(err error) bool {
	var se *romm.StatusError
	return errors.As(err, &se) && se.Code == http.StatusUnauthorized
}
