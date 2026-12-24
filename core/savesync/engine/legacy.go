package engine

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type LegacyGame struct {
	GameID    int
	Game      string
	RomFileID int
	SaveID    int
	SavedAt   time.Time
}

func (e *Engine) Legacy(ctx context.Context, games []Game) ([]LegacyGame, error) {
	var out []LegacyGame
	for start := 0; start < len(games); start += channelBatchSize {
		batch := games[start:min(start+channelBatchSize, len(games))]
		channels, err := e.Server.Channels(ctx, e.DeviceID, romFileIDs(batch))
		if err != nil {
			return nil, err
		}
		saves, err := e.legacySaves(ctx, batch, channels)
		if err != nil {
			return nil, err
		}
		for _, g := range batch {
			if s, ok := saves[g.ID]; ok {
				out = append(out, LegacyGame{GameID: g.ID, Game: g.Name, RomFileID: g.RomFileID, SaveID: s.ID, SavedAt: s.UpdatedAt})
			}
		}
	}
	return out, nil
}

func romFileIDs(games []Game) []int {
	ids := make([]int, len(games))
	for i, g := range games {
		ids[i] = g.RomFileID
	}
	return ids
}

func legacyCandidate(g Game, channels []romm.Channel) bool {
	for _, c := range channelsFor(channels, g.RomFileID) {
		if c.IsOwn && c.Current != nil {
			return false
		}
	}
	return true
}

func (e *Engine) legacySaves(ctx context.Context, batch []Game, channels []romm.Channel) (map[int]romm.Save, error) {
	var ids []int
	for _, g := range batch {
		if legacyCandidate(g, channels) {
			ids = append(ids, g.ID)
		}
	}
	out := map[int]romm.Save{}
	if len(ids) == 0 {
		return out, nil
	}
	saves, err := e.Server.Saves(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("listing saves: %w", err)
	}
	asked := map[int]bool{}
	for _, id := range ids {
		asked[id] = true
	}
	for _, s := range saves {
		if !asked[s.RomID] {
			continue
		}
		best, ok := out[s.RomID]
		if !ok || s.UpdatedAt.After(best.UpdatedAt) || s.UpdatedAt.Equal(best.UpdatedAt) && s.ID > best.ID {
			out[s.RomID] = s
		}
	}
	return out, nil
}

func legacyApplies(r savesync.Reason, current *romm.Snapshot) bool {
	if current != nil && len(current.States) > 0 {
		return false
	}
	return r == savesync.ReasonPushEmptyChannel || r == savesync.ReasonNothingNoSave || r == savesync.ReasonPushStatesEmptyChannel
}

func (e *Engine) migrate(ctx context.Context, g Game, t target, legacy romm.Save, line *Line) (bool, error) {
	channelID, label, expected, err := e.resolveTarget(ctx, g, t)
	if err != nil {
		return false, err
	}
	line.ChannelID = channelID
	line.ChannelLabel = label
	m := romm.Manifest{
		RomFileID:         g.RomFileID,
		ChannelID:         channelID,
		ExpectedCurrentID: expected,
		Save:              &romm.ManifestSave{CopyOf: legacy.ID},
	}
	if t.Create {
		m.Label = label
	}
	res, err := e.Server.Push(ctx, e.DeviceID, m, nil)
	if err != nil {
		return false, fmt.Errorf("copying save %d for %s: %w", legacy.ID, g.Name, err)
	}
	switch res.Kind {
	case romm.PushWritten, romm.PushUnchanged:
		return true, nil
	case romm.PushMoved:
		return false, nil
	}
	return false, fmt.Errorf("copying save %d for %s: unexpected result %q", legacy.ID, g.Name, res.Kind)
}

func (e *Engine) holdLegacy(ctx context.Context, g Game, t target, legacy romm.Save, o RunOptions, res gameResult) gameResult {
	res.line.Reason = savesync.ReasonSkipLegacySaves
	res.line.Action = savesync.ReasonSkipLegacySaves.Action()
	res.line.Snapshot = nil
	if !o.Migrate {
		res.line.Outcome = OutcomeSkipped
		return res
	}
	id := legacy.ID
	if o.DryRun {
		res.line.Outcome = OutcomePlanned
		res.line.MigratedFrom = &id
		return res
	}
	migrated, err := e.migrate(ctx, g, t, legacy, &res.line)
	switch {
	case errors.Is(err, errChannelAppeared):
	case err != nil:
		res.line = failedLine(res.line, err)
		res.err = err
		return res
	case migrated:
		res.line.MigratedFrom = &id
	}
	res.appeared = true
	return res
}
