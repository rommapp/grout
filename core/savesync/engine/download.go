package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"

	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type placementKind int

const (
	placeRestore placementKind = iota
	placeNative
	placePrimary
	placeUnsupported
)

func placementFor(format romm.SaveFormat, shape romm.SaveShape, neutralFolder bool) placementKind {
	switch format {
	case romm.FormatNeutral:
		if neutralFolder {
			return placeRestore
		}
		if shape == romm.ShapeSingle || shape == romm.ShapeMulti {
			return placeNative
		}
	case "":
		if shape == "" || shape == romm.ShapeSingle {
			return placementFor(romm.FormatNative, romm.ShapeSingle, neutralFolder)
		}
	case romm.FormatNative:
		if !neutralFolder {
			return placeNative
		}
		if shape == romm.ShapeSingle {
			return placePrimary
		}
	}
	return placeUnsupported
}

func (e *Engine) download(ctx context.Context, g Game, t target, l local, current romm.Snapshot, overwrite bool, line *Line) error {
	if t.Channel == nil {
		return fmt.Errorf("downloading %s: no channel", g.Name)
	}
	line.ChannelID = t.Channel.ID
	line.ChannelLabel = t.Channel.Label
	snap := current.Save
	kind := placeUnsupported
	if snap != nil {
		kind = placementFor(snap.Format, snap.Shape, l.Neutral)
		if kind == placeUnsupported {
			line.Reason = savesync.ReasonUnsupported
			line.Outcome = OutcomeSkipped
			return nil
		}
	}
	plans, err := e.planStates(g, l, current)
	if err != nil {
		return err
	}
	line.States = stateLines(l, plans, snapshotBank(&current, l.Core), savesync.ActionDownload, statesMove(l, current))
	defer discardStates(e, plans)
	if err := e.stageStates(ctx, g, plans); err != nil {
		return err
	}
	if snap == nil {
		if statesTouched(plans) {
			if err := e.backupFor(g, l, plans, false, line); err != nil {
				return err
			}
		}
		if err := e.commitStates(plans); err != nil {
			return fmt.Errorf("placing states of %s: %w", g.Name, err)
		}
		if line.Backup != "" {
			e.pruneBackups(g)
		}
		return e.claim(ctx, g, t, current, savesync.Hashes{}, "", "", l.State, line)
	}

	temp, cleanup, err := e.fetchVerified(ctx, g, *snap)
	if err != nil {
		return err
	}
	defer cleanup()

	if l.Save != nil || statesTouched(plans) {
		if err := e.backupFor(g, l, plans, l.Save != nil, line); err != nil {
			return err
		}
	}

	if err := e.commitStates(plans); err != nil {
		return fmt.Errorf("placing states of %s: %w", g.Name, err)
	}
	keep := statesTouched(plans)
	hashes, state, err := e.place(kind, l, temp, *snap, overwrite)
	switch {
	case errors.Is(err, ErrUnplaceable):
		dropBackupUnless(keep, line)
		line.Reason = savesync.ReasonUnsupported
		line.Outcome = OutcomeSkipped
		return nil
	case errors.Is(err, ErrNeedsChoice):
		dropBackupUnless(keep, line)
		line.Reason = savesync.ReasonNeedsSigilChoice
		line.Outcome = OutcomeSkipped
		return nil
	case errors.Is(err, ErrLocalChanged):
		dropBackupUnless(keep, line)
		return e.recordDownloadConflict(ctx, g, t, l, current, line)
	case err != nil:
		return fmt.Errorf("placing %s: %w", g.Name, err)
	}

	want := savesync.Hashes{Content: snap.ContentHash, Identity: snap.IdentityHash}
	if !hashes.Same(want) {
		return fmt.Errorf("placing %s: the saved file does not match the snapshot", g.Name)
	}
	e.pruneBackups(g)
	return e.claim(ctx, g, t, current, hashes, snap.Shape, snap.Format, state, line)
}

func (e *Engine) backupFor(g Game, l local, plans []statePlan, save bool, line *Line) error {
	dir, err := e.makeBackup(g, func(dir string) error {
		if save {
			if err := writeBackup(dir, l); err != nil {
				return err
			}
		}
		return e.backupStates(dir, plans)
	})
	if err != nil {
		return fmt.Errorf("backing up %s: %w", g.Name, err)
	}
	line.Backup = dir
	return nil
}

func dropBackupUnless(keep bool, line *Line) {
	if keep || line.Backup == "" {
		return
	}
	os.RemoveAll(line.Backup)
	line.Backup = ""
}

func (e *Engine) fetchVerified(ctx context.Context, g Game, s romm.SnapshotSave) (string, func(), error) {
	none := func() {}
	body, err := e.Server.DownloadSave(ctx, s)
	if err != nil {
		return "", none, fmt.Errorf("downloading %s: %w", g.Name, err)
	}
	defer body.Close()
	if err := os.MkdirAll(e.TempDir, 0755); err != nil {
		return "", none, err
	}
	f, err := os.CreateTemp(e.TempDir, "download-*")
	if err != nil {
		return "", none, err
	}
	name := f.Name()
	cleanup := func() { os.Remove(name) }
	size, err := io.Copy(f, body)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		f.Close()
		cleanup()
		return "", none, fmt.Errorf("downloading %s: %w", g.Name, err)
	}
	h, err := savesync.HashBlob(f, size)
	f.Close()
	if err != nil {
		cleanup()
		return "", none, fmt.Errorf("verifying %s: %w", g.Name, err)
	}
	if h.Content != s.ContentHash {
		cleanup()
		return "", none, fmt.Errorf("downloading %s: content hash %s does not match %s", g.Name, h.Content, s.ContentHash)
	}
	return name, cleanup, nil
}

func (e *Engine) place(kind placementKind, l local, temp string, s romm.SnapshotSave, overwrite bool) (savesync.Hashes, []byte, error) {
	switch kind {
	case placeRestore:
		data, err := os.ReadFile(temp)
		if err != nil {
			return savesync.Hashes{}, nil, err
		}
		req := l.Req
		req.OverwriteLocal = overwrite
		req.UnitName = s.FileName
		c, err := e.Units.Restore(data, req)
		if err != nil {
			return savesync.Hashes{}, nil, err
		}
		return c.Hashes, c.State, nil
	case placeNative:
		shape := s.Shape
		if s.Format == "" && shape == "" {
			shape = romm.ShapeSingle
		}
		if _, err := PlaceNative(e.Host, l.Loc.Dir, l.Name, temp, shape); err != nil {
			return savesync.Hashes{}, nil, err
		}
		members, err := NativeMembers(e.Host, l.Loc.Dir, l.Name)
		if err != nil {
			return savesync.Hashes{}, nil, err
		}
		unit, err := savesync.HashMembers(members)
		if err != nil {
			return savesync.Hashes{}, nil, err
		}
		return unit.Hashes, nil, nil
	}
	if err := e.placePrimary(l, temp); err != nil {
		return savesync.Hashes{}, nil, err
	}
	c, err := e.Units.Collect(l.Req)
	if err != nil {
		return savesync.Hashes{}, nil, err
	}
	return c.Hashes, c.State, nil
}

func (e *Engine) placePrimary(l local, temp string) error {
	p, err := e.Units.Primary(l.Req)
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(l.Req.Root, p)
	if err != nil || !filepath.IsLocal(rel) {
		return ErrUnplaceable
	}
	dest := path.Join(l.Loc.Dir, filepath.ToSlash(rel))
	src, err := os.Open(temp)
	if err != nil {
		return err
	}
	defer src.Close()
	f, staged, err := fetch.StageFile(e.Host, dest)
	if err != nil {
		return err
	}
	err = copyCapped(f, src)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fetch.Discard(e.Host, staged)
		return err
	}
	if err := fetch.Commit(e.Host, staged, dest); err != nil {
		fetch.Discard(e.Host, staged)
		return err
	}
	return nil
}

func (e *Engine) claim(ctx context.Context, g Game, t target, current romm.Snapshot, h savesync.Hashes, shape romm.SaveShape, format romm.SaveFormat, state []byte, line *Line) error {
	if _, err := e.Server.Hold(ctx, e.DeviceID, current.ID); err != nil {
		return fmt.Errorf("claiming %s: %w", g.Name, err)
	}
	rec := Record{
		DeviceID:  e.DeviceID,
		RomFileID: g.RomFileID,
		ChannelID: t.Channel.ID,
		Held:      current.ID,
		Hashes:    h,
		Shape:     shape,
		Format:    format,
		State:     state,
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
	id := current.ID
	line.Snapshot = &id
	return nil
}

func (e *Engine) adopt(ctx context.Context, g Game, t target, l local, current romm.Snapshot, line *Line) error {
	if t.Channel == nil {
		return fmt.Errorf("adopting %s: no channel", g.Name)
	}
	if l.Save == nil && current.Save != nil {
		return fmt.Errorf("adopting %s: no local save", g.Name)
	}
	line.ChannelID = t.Channel.ID
	line.ChannelLabel = t.Channel.Label
	if l.Save == nil {
		return e.claim(ctx, g, t, current, savesync.Hashes{}, "", "", l.State, line)
	}
	return e.claim(ctx, g, t, current, *l.Save, l.Shape, l.Format, l.State, line)
}

func (e *Engine) recordDownloadConflict(ctx context.Context, g Game, t target, l local, current romm.Snapshot, line *Line) error {
	c := Conflict{
		RomFileID:   g.RomFileID,
		GameID:      g.ID,
		ChannelID:   t.Channel.ID,
		Reason:      savesync.ReasonConflictBothChanged,
		CurrentID:   current.ID,
		LocalShape:  l.Shape,
		LocalFormat: l.Format,
		RecordedAt:  e.Clock(),
	}
	if l.Save != nil {
		c.Local = *l.Save
	}
	if current.Save != nil {
		c.Current = savesync.Hashes{Content: current.Save.ContentHash, Identity: current.Save.IdentityHash}
	}
	if rec, ok, err := e.Records.Record(ctx, e.DeviceID, g.RomFileID); err != nil {
		return err
	} else if ok && rec.ChannelID == t.Channel.ID {
		c.HeldID = rec.Held
	}
	if err := e.Records.PutConflict(ctx, e.DeviceID, c); err != nil {
		return err
	}
	line.Outcome = OutcomeRecorded
	line.Reason = savesync.ReasonConflictBothChanged
	return nil
}
