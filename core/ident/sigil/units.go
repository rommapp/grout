package sigil

import (
	"errors"
	"fmt"
	"path/filepath"

	binding "github.com/rommforge/argosy-sigil/bindings/go"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

type Units struct{}

var _ engine.Units = Units{}

func (Units) Collect(r engine.UnitRequest) (engine.Collected, error) {
	res, err := binding.Collect(game(r.Game), r.Emulator, r.Content, r.Root, syncOptions(r))
	if err != nil {
		return engine.Collected{}, mapError(err)
	}
	if len(res.Alternates) > 0 {
		return engine.Collected{}, engine.ErrNeedsChoice
	}
	return collected(res), nil
}

func (Units) Restore(unit []byte, r engine.UnitRequest) (engine.Collected, error) {
	res, err := binding.Restore(unit, game(r.Game), r.Emulator, r.Content, r.Root, syncOptions(r))
	if err != nil {
		return engine.Collected{}, mapRestoreError(err)
	}
	return collected(res), nil
}

func (Units) Primary(r engine.UnitRequest) (string, error) {
	unit, err := binding.LocateSaves(game(r.Game), r.Emulator, r.Content, &binding.LocateOptions{
		SaveRoot: r.Root,
		Options:  r.Options,
	})
	if err != nil {
		return "", mapError(err)
	}
	for _, m := range unit.Members {
		if m.Role == binding.SaveRolePrimary && m.Present {
			return rootedPath(r.Root, m.Path), nil
		}
	}
	for _, m := range unit.Expected {
		if m.Role == binding.SaveRolePrimary {
			return rootedPath(r.Root, m.Path), nil
		}
	}
	return "", fmt.Errorf("no primary save for %s", r.Emulator)
}

func rootedPath(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, filepath.FromSlash(p))
}

func (Units) Options(emulator, rommSlug string, read map[string]string) (map[string]string, error) {
	return LayoutOptions(emulator, rommSlug, read)
}

func game(g engine.Identity) *binding.Result {
	res := binding.PersistedResult(g.Platform, g.TitleID, g.SaveID, g.Features)
	res.RawSerial = g.RawSerial
	res.N64Header = g.N64Header
	res.N64MD5 = g.N64MD5
	res.N64MD5N64 = g.N64MD5N64
	return res
}

func syncOptions(r engine.UnitRequest) *binding.SyncOptions {
	return &binding.SyncOptions{
		Options:        r.Options,
		GameIDs:        r.GameIDs,
		State:          r.State,
		OverwriteLocal: r.OverwriteLocal,
		Claimed:        r.Claimed,
		UnitName:       r.UnitName,
	}
}

func collected(res *binding.SyncResult) engine.Collected {
	return engine.Collected{
		Data:           res.Data,
		Artifact:       res.Artifact,
		Shape:          shape(res.Shape),
		Hashes:         savesync.Hashes{Content: res.ContentHash, Identity: res.IdentityHash},
		State:          res.State,
		Unowned:        res.Unowned,
		UnownedChanged: res.UnownedChanged,
		RestoreAgain:   res.RestoreAgain,
	}
}

func shape(s binding.SaveShape) romm.SaveShape {
	switch s {
	case binding.SaveShapeSingle:
		return romm.ShapeSingle
	case binding.SaveShapeMulti:
		return romm.ShapeMulti
	case binding.SaveShapeFolder:
		return romm.ShapeFolder
	}
	return ""
}

func mapRestoreError(err error) error {
	if errors.Is(err, binding.ErrUnsupportedFormat) || errors.Is(err, binding.ErrUnknownPlatform) {
		return err
	}
	return mapError(err)
}

func mapError(err error) error {
	if err == nil {
		return nil
	}
	var problem *binding.ProblemError
	hasProblem := errors.As(err, &problem) && problem.Problem != ""
	text := err.Error()
	if hasProblem {
		text = problem.Problem
	}
	switch {
	case errors.Is(err, binding.ErrAmbiguous):
		return fmt.Errorf("%w: %s", engine.ErrNeedsChoice, text)
	case errors.Is(err, binding.ErrUnsupportedFormat), errors.Is(err, binding.ErrUnknownPlatform):
		return fmt.Errorf("%w: %s", engine.ErrNoLayout, text)
	case errors.Is(err, binding.ErrConflict):
		return fmt.Errorf("%w: %s", engine.ErrLocalChanged, text)
	}
	return err
}
