package engine

import (
	"errors"
	"fmt"
	"path"

	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/ident"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type local struct {
	Loc      firmware.SaveLocation
	Neutral  bool
	Name     string
	Req      UnitRequest
	Hardcore bool
	Save     *savesync.Hashes
	Shape    romm.SaveShape
	Format   romm.SaveFormat
	Data     []byte
	Artifact string
	Members  []savesync.Member
	State    []byte
	PreState []byte
	Path     string

	Core       string
	States     savesync.Bank
	StateFiles map[savesync.StateSlot]stateFile
	stateRoot  string
	rules      *firmware.StateRules
}

func (e *Engine) measure(g Game, rec *Record, phase Phase) (local, error) {
	locs, _ := e.Firmware.SaveLocations(g.Platform, g.Launch)
	if len(locs) == 0 {
		return local{}, fmt.Errorf("no save folder for %s", g.Platform)
	}
	var first local
	named := namedCore(g)
	for i, loc := range locs {
		if named != "" {
			loc.Emulator = named
		}
		l, err := e.measureAt(g, rec, phase, loc)
		if err != nil {
			return local{}, err
		}
		if l.Save != nil {
			return l, nil
		}
		if i == 0 {
			first = l
		}
	}
	return first, nil
}

func (e *Engine) measureAt(g Game, rec *Record, phase Phase, loc firmware.SaveLocation) (local, error) {
	if loc.Emulator == "" {
		return e.measureNative(g, loc, false)
	}
	settings, err := e.Firmware.RetroArchSettings(loc.Emulator, g.Launch)
	if err != nil {
		return local{}, fmt.Errorf("reading retroarch settings for %s: %w", loc.Emulator, err)
	}
	options, err := e.Units.Options(loc.Emulator, g.Platform, settings.Options)
	if err != nil {
		return local{}, fmt.Errorf("reading options for %s: %w", loc.Emulator, err)
	}
	root, err := e.Host.Real(loc.Dir)
	if err != nil {
		return local{}, err
	}
	req := UnitRequest{
		Emulator: loc.Emulator,
		Content:  g.Launch,
		Root:     root,
		Game:     gameIdentity(g),
		GameIDs:  gameIDs(g),
		Options:  options,
	}
	if rec != nil {
		req.State = rec.State
		if phase == PhasePost && len(rec.PreState) > 0 {
			req.State = rec.PreState
		}
	}
	c, err := e.Units.Collect(req)
	if errors.Is(err, ErrNoLayout) {
		return e.measureNative(g, loc, settings.Hardcore)
	}
	if err != nil {
		return local{}, err
	}
	if phase == PhasePost && c.UnownedChanged > 0 {
		n := min(c.UnownedChanged, len(c.Unowned))
		req.Claimed = append([]string(nil), c.Unowned[:n]...)
		c, err = e.Units.Collect(req)
		if err != nil {
			return local{}, err
		}
	}
	l := local{
		Loc:      loc,
		Neutral:  true,
		Req:      req,
		Hardcore: settings.Hardcore,
		Format:   romm.FormatNeutral,
		State:    c.State,
		Path:     loc.Dir,
	}
	if phase == PhasePre && len(c.Unowned) > 0 {
		l.PreState = c.State
	}
	if c.RestoreAgain || len(c.Data) == 0 {
		return l, nil
	}
	h := c.Hashes
	l.Save = &h
	l.Shape = c.Shape
	l.Data = c.Data
	l.Artifact = c.Artifact
	return l, nil
}

func (e *Engine) measureNative(g Game, loc firmware.SaveLocation, hardcore bool) (local, error) {
	name := e.Firmware.SaveName(path.Base(g.Launch), loc.Dir)
	l := local{
		Loc:      loc,
		Name:     name,
		Hardcore: hardcore,
		Format:   romm.FormatNative,
		Path:     path.Join(loc.Dir, name),
	}
	members, err := NativeMembers(e.Host, loc.Dir, name)
	if err != nil {
		return local{}, err
	}
	if len(members) == 0 {
		return l, nil
	}
	unit, err := savesync.HashMembers(members)
	if err != nil {
		return local{}, err
	}
	l.Members = members
	l.Shape = unit.Shape
	h := unit.Hashes
	l.Save = &h
	return l, nil
}

func gameIdentity(g Game) Identity {
	if len(g.Identities) > 0 {
		return g.Identities[0]
	}
	p, ok := ident.Platform(g.Platform)
	if !ok {
		p = g.Platform
	}
	return Identity{Platform: p}
}

func gameIDs(g Game) []string {
	if len(g.Identities) < 2 {
		return nil
	}
	var out []string
	seen := map[string]bool{}
	for _, id := range g.Identities {
		v := id.SaveID
		if v == "" {
			v = id.TitleID
		}
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}
