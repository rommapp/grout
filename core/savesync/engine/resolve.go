package engine

import (
	"context"
	"errors"
	"fmt"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

var (
	ErrNoConflict     = errors.New("the game has no pending conflict")
	ErrUnknownChannel = errors.New("the game has no such channel")
)

type ChannelInfo struct {
	ID         string
	Label      string
	IsOwn      bool
	IsHardcore bool
	InUse      bool
	Chosen     bool
	Current    *romm.Snapshot
}

func (e *Engine) gameChannels(ctx context.Context, g Game) ([]romm.Channel, error) {
	channels, err := e.Server.Channels(ctx, e.DeviceID, []int{g.RomFileID})
	if err != nil {
		return nil, fmt.Errorf("listing channels for %s: %w", g.Name, err)
	}
	return channelsFor(channels, g.RomFileID), nil
}

func (e *Engine) Resolve(ctx context.Context, g Game, choice Choice, dryRun bool) (Report, error) {
	if choice != ChoiceKeepLocal && choice != ChoiceKeepServer {
		return Report{}, fmt.Errorf("resolving %s: unknown choice %q", g.Name, choice)
	}
	c, ok, err := e.Records.Conflict(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return Report{}, err
	}
	if !ok {
		return Report{}, ErrNoConflict
	}
	line := newLine(g)
	line.ChannelID = c.ChannelID
	line.Reason = c.Reason
	line.Action = savesync.ActionDownload
	if choice == ChoiceKeepLocal {
		line.Action = savesync.ActionPush
	}
	err = e.resolve(ctx, g, c, choice, dryRun, &line)
	if err != nil {
		line = failedLine(line, err)
	}
	report := Report{Phase: PhaseAll, DryRun: dryRun, Lines: []Line{line}}
	if stopsRun(err) {
		return report, err
	}
	return report, nil
}

func (e *Engine) resolve(ctx context.Context, g Game, c Conflict, choice Choice, dryRun bool, line *Line) error {
	channels, err := e.gameChannels(ctx, g)
	if err != nil {
		return err
	}
	ch := channelByID(channels, c.ChannelID)
	if ch == nil {
		line.Reason = savesync.ReasonNeedsChannelChoice
		line.Action = savesync.ReasonNeedsChannelChoice.Action()
		line.Outcome = OutcomeSkipped
		return nil
	}
	line.ChannelLabel = ch.Label
	currentID := 0
	if ch.Current != nil {
		currentID = ch.Current.ID
		line.ServerCurrent = &currentID
		if ch.Current.Save != nil {
			line.ServerHash = ch.Current.Save.ContentHash
		}
	}
	if currentID != c.CurrentID {
		return e.recordMoved(ctx, c, ch, dryRun, line)
	}

	rec, hasRec, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return err
	}
	var recPtr *Record
	if hasRec {
		recPtr = &rec
	}
	l, err := e.measureGame(ctx, g, recPtr, PhaseAll)
	if err != nil {
		return err
	}
	if l.Save != nil {
		line.LocalHash = l.Save.Content
	}
	line.Format = l.Format
	line.Shape = l.Shape
	line.Emulator = l.Loc.Emulator
	line.SavePath = l.Path
	line.Core = l.Core
	if err := e.describeStates(g, l, ch.Current, line.Action, line); err != nil {
		return err
	}

	if choice == ChoiceKeepLocal && l.Save == nil && (l.Hardcore || len(l.States) == 0) {
		return fmt.Errorf("resolving %s: no local save to keep", g.Name)
	}
	if choice == ChoiceKeepServer && ch.Current == nil {
		return fmt.Errorf("resolving %s: the channel has no save to take", g.Name)
	}
	if dryRun {
		line.Outcome = OutcomePlanned
		return nil
	}
	t := target{Channel: ch, Label: ch.Label}
	if hasRec && rec.ChannelID == ch.ID && ch.Current == nil {
		parent := rec.Held
		t.Parent = &parent
	}
	if choice == ChoiceKeepLocal {
		err = e.push(ctx, g, t, l, c.Reason == savesync.ReasonConflictHardcoreDowngrade, line)
	} else {
		err = e.download(ctx, g, t, l, *ch.Current, true, line)
	}
	if err != nil {
		return err
	}
	e.rememberCore(ctx, g, *line)
	return nil
}

func (e *Engine) recordMoved(ctx context.Context, c Conflict, ch *romm.Channel, dryRun bool, line *Line) error {
	line.Action = savesync.ActionConflict
	if dryRun {
		line.Outcome = OutcomePlanned
		return nil
	}
	c.CurrentID = 0
	c.Current = savesync.Hashes{}
	c.BranchID = 0
	if ch.Current != nil {
		c.CurrentID = ch.Current.ID
		if ch.Current.Save != nil {
			c.Current = savesync.Hashes{Content: ch.Current.Save.ContentHash, Identity: ch.Current.Save.IdentityHash}
		}
	}
	c.RecordedAt = e.Clock()
	if err := e.Records.PutConflict(ctx, e.DeviceID, c); err != nil {
		return err
	}
	line.Outcome = OutcomeRecorded
	return nil
}

func (e *Engine) Choose(ctx context.Context, g Game, channelID string) (Report, error) {
	channels, err := e.gameChannels(ctx, g)
	if err != nil {
		return Report{}, err
	}
	target := channelID
	if channelID == "" {
		if err := e.Records.ClearChoice(ctx, e.DeviceID, g.RomFileID); err != nil {
			return Report{}, err
		}
		rec, _, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID)
		if err != nil {
			return Report{}, err
		}
		pick := PickChannel(channels, rec.ChannelID, "", g.LegacyLabel)
		target = ""
		if pick.Channel != nil {
			target = pick.Channel.ID
		}
	} else {
		if channelByID(channels, channelID) == nil {
			return Report{}, ErrUnknownChannel
		}
		if err := e.Records.SetChoice(ctx, e.DeviceID, g.RomFileID, channelID); err != nil {
			return Report{}, err
		}
	}
	c, ok, err := e.Records.Conflict(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return Report{}, err
	}
	if ok && c.ChannelID != target {
		if err := e.Records.ClearConflict(ctx, e.DeviceID, g.RomFileID); err != nil {
			return Report{}, err
		}
	}
	return e.Run(ctx, []Game{g}, nil, RunOptions{Phase: PhaseAll}, nil)
}

func (e *Engine) Channels(ctx context.Context, g Game) ([]ChannelInfo, error) {
	channels, err := e.gameChannels(ctx, g)
	if err != nil {
		return nil, err
	}
	rec, _, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return nil, err
	}
	chosen, _, err := e.Records.Choice(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return nil, err
	}
	pick := PickChannel(channels, rec.ChannelID, chosen, g.LegacyLabel)
	out := make([]ChannelInfo, 0, len(channels))
	for _, c := range channels {
		out = append(out, ChannelInfo{
			ID:         c.ID,
			Label:      c.Label,
			IsOwn:      c.IsOwn,
			IsHardcore: c.IsHardcore,
			InUse:      pick.Channel != nil && pick.Channel.ID == c.ID,
			Chosen:     chosen != "" && c.ID == chosen,
			Current:    c.Current,
		})
	}
	return out, nil
}
