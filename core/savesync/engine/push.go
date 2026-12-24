package engine

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

var errChannelAppeared = errors.New("a default channel appeared")

type target struct {
	Channel *romm.Channel
	Create  bool
	Label   string
}

func (e *Engine) resolveTarget(ctx context.Context, g Game, t target) (string, string, *int, error) {
	if t.Create {
		channels, err := e.Server.Channels(ctx, e.DeviceID, []int{g.RomFileID})
		if err != nil {
			return "", "", nil, fmt.Errorf("listing channels for %s: %w", g.Name, err)
		}
		if newestOwnLabelled(channels, defaultChannelLabel) != nil {
			return "", "", nil, errChannelAppeared
		}
		id, err := NewChannelID()
		if err != nil {
			return "", "", nil, err
		}
		return id, defaultChannelLabel, nil, nil
	}
	if t.Channel == nil {
		return "", "", nil, fmt.Errorf("pushing %s: no channel", g.Name)
	}
	return t.Channel.ID, t.Label, t.Channel.CurrentSnapshotID, nil
}

func (e *Engine) push(ctx context.Context, g Game, t target, l local, approve bool, line *Line) error {
	channelID, label, expected, err := e.resolveTarget(ctx, g, t)
	if err != nil {
		return err
	}
	line.ChannelID = channelID
	line.ChannelLabel = label

	m := romm.Manifest{
		RomFileID:                g.RomFileID,
		ChannelID:                channelID,
		ExpectedCurrentID:        expected,
		Save:                     &romm.ManifestSave{Hash: l.Save.Content, Shape: l.Shape, Format: l.Format},
		IsHardcore:               l.Hardcore,
		ApproveHardcoreDowngrade: approve,
	}
	if t.Create {
		m.Label = label
	}

	res, err := e.Server.Push(ctx, e.DeviceID, m, nil)
	if err != nil {
		return fmt.Errorf("pushing %s: %w", g.Name, err)
	}
	if res.Kind == romm.PushMissing && slices.Contains(res.Missing, "save") {
		res, err = e.pushWithPart(ctx, g, m, l)
		if err != nil {
			return err
		}
	}

	switch res.Kind {
	case romm.PushWritten, romm.PushUnchanged:
		return e.recordPush(ctx, g, channelID, l, res, line)
	case romm.PushMissing:
		return fmt.Errorf("pushing %s: server still missing %s", g.Name, strings.Join(res.Missing, ", "))
	}
	if d, ok := savesync.PushConflict(res); ok {
		return e.recordPushConflict(ctx, g, channelID, l, res, d, line)
	}
	return fmt.Errorf("pushing %s: unexpected result %q", g.Name, res.Kind)
}

func (e *Engine) pushWithPart(ctx context.Context, g Game, m romm.Manifest, l local) (romm.PushResult, error) {
	part, cleanup, err := e.pushPart(l)
	if err != nil {
		return romm.PushResult{}, fmt.Errorf("preparing %s: %w", g.Name, err)
	}
	defer cleanup()
	res, err := e.Server.Push(ctx, e.DeviceID, m, []romm.PushPart{*part})
	if err != nil {
		return romm.PushResult{}, fmt.Errorf("pushing %s: %w", g.Name, err)
	}
	return res, nil
}

func (e *Engine) pushPart(l local) (*romm.PushPart, func(), error) {
	none := func() {}
	if l.Neutral {
		data := l.Data
		return &romm.PushPart{Name: "save", FileName: l.Artifact, Open: func() (io.ReadCloser, error) {
			return io.NopCloser(bytes.NewReader(data)), nil
		}}, none, nil
	}
	if len(l.Members) == 0 {
		return nil, none, errors.New("no save files")
	}
	if l.Shape == romm.ShapeSingle {
		return &romm.PushPart{Name: "save", FileName: l.Members[0].Name, Open: l.Members[0].Open}, none, nil
	}
	if err := os.MkdirAll(e.TempDir, 0755); err != nil {
		return nil, none, err
	}
	f, err := os.CreateTemp(e.TempDir, "push-*.zip")
	if err != nil {
		return nil, none, err
	}
	name := f.Name()
	cleanup := func() { os.Remove(name) }
	if err := WriteZip(f, l.Members); err != nil {
		f.Close()
		cleanup()
		return nil, none, err
	}
	if err := f.Close(); err != nil {
		cleanup()
		return nil, none, err
	}
	stem := strings.TrimSuffix(l.Name, path.Ext(l.Name))
	return &romm.PushPart{Name: "save", FileName: stem + ".zip", Open: func() (io.ReadCloser, error) {
		return os.Open(name)
	}}, cleanup, nil
}

func (e *Engine) recordPush(ctx context.Context, g Game, channelID string, l local, res romm.PushResult, line *Line) error {
	if res.Snapshot == nil {
		return fmt.Errorf("pushing %s: no snapshot returned", g.Name)
	}
	rec := Record{
		DeviceID:  e.DeviceID,
		RomFileID: g.RomFileID,
		ChannelID: channelID,
		Held:      res.Snapshot.ID,
		Hashes:    *l.Save,
		Shape:     l.Shape,
		Format:    l.Format,
		State:     l.State,
		SyncedAt:  e.Clock(),
	}
	if err := e.Records.PutRecord(ctx, rec); err != nil {
		return err
	}
	if err := e.Records.SetPreState(ctx, e.DeviceID, g.RomFileID, nil); err != nil {
		return err
	}
	if err := e.Records.ClearConflict(ctx, e.DeviceID, g.RomFileID); err != nil {
		return err
	}
	line.Outcome = OutcomeDone
	id := res.Snapshot.ID
	line.Snapshot = &id
	return nil
}

func (e *Engine) recordPushConflict(ctx context.Context, g Game, channelID string, l local, res romm.PushResult, d savesync.Decision, line *Line) error {
	c := Conflict{
		RomFileID:   g.RomFileID,
		GameID:      g.ID,
		ChannelID:   channelID,
		Reason:      d.Reason,
		Local:       *l.Save,
		LocalShape:  l.Shape,
		LocalFormat: l.Format,
		RecordedAt:  e.Clock(),
	}
	if rec, ok, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID); err != nil {
		return err
	} else if ok && rec.ChannelID == channelID {
		c.HeldID = rec.Held
	}
	if res.Current != nil {
		c.CurrentID = res.Current.ID
		if res.Current.Save != nil {
			c.Current = savesync.Hashes{Content: res.Current.Save.ContentHash, Identity: res.Current.Save.IdentityHash}
		}
	}
	if res.Kind == romm.PushMoved && res.Snapshot != nil {
		c.BranchID = res.Snapshot.ID
	}
	if err := e.Records.PutConflict(ctx, e.DeviceID, c); err != nil {
		return err
	}
	line.Outcome = OutcomeRecorded
	line.Reason = d.Reason
	return nil
}
