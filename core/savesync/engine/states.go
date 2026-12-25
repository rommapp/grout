package engine

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type stateFile struct {
	Path       string
	Screenshot string
}

type stateBank struct {
	Core  string
	Root  string
	Bank  savesync.Bank
	Files map[savesync.StateSlot]stateFile
}

func (e *Engine) measureGame(ctx context.Context, g Game, rec *Record, phase Phase) (local, error) {
	l, err := e.measure(g, rec, phase)
	if err != nil {
		return l, err
	}
	if g.Hardcore != nil {
		l.Hardcore = *g.Hardcore
	}
	rules, ok := e.stateRules(g)
	if !ok {
		return l, nil
	}
	core, err := e.gameCore(ctx, g, l.Loc, rules)
	if err != nil || core == "" {
		return l, err
	}
	b, ok, err := e.collectStates(rules, g, core)
	if err != nil || !ok {
		return l, err
	}
	l.Core = b.Core
	l.States = b.Bank
	l.StateFiles = b.Files
	l.stateRoot = b.Root
	l.rules = rules
	return l, nil
}

func (e *Engine) stateRules(g Game) (*firmware.StateRules, bool) {
	if e.Firmware == nil {
		return nil, false
	}
	r, ok := e.Firmware.StateRules()
	if !ok {
		return nil, false
	}
	return r.ForStem(romStem(g.Launch)), true
}

func romStem(launch string) string {
	base := path.Base(launch)
	return strings.TrimSuffix(base, path.Ext(base))
}

func (e *Engine) romFolder(g Game) string {
	if roms := strings.TrimSuffix(e.Firmware.Roms, "/"); roms != "" {
		if rel, ok := strings.CutPrefix(g.Launch, roms+"/"); ok {
			if first, _, nested := strings.Cut(rel, "/"); nested {
				return first
			}
		}
	}
	return path.Base(path.Dir(g.Launch))
}

func namedCore(g Game) string {
	if g.Core != "" {
		return g.Core
	}
	if g.Emulator == "" {
		return ""
	}
	if catalog, err := firmware.KnownEmulators(); err == nil && catalog.Standalone(g.Emulator) {
		return g.Emulator
	}
	return ""
}

func (e *Engine) rememberCore(ctx context.Context, g Game, line Line) {
	core := namedCore(g)
	if core == "" || line.Outcome != OutcomeDone && line.Outcome != OutcomeRecorded {
		return
	}
	if _, ok := e.stateRules(g); !ok {
		return
	}
	if err := e.Records.PutGameCore(ctx, e.DeviceID, g.RomFileID, core, g.Emulator); err != nil {
		e.warn("game core not remembered", "game", g.Name, "core", core, "err", err)
	}
}

func (e *Engine) gameCore(ctx context.Context, g Game, loc firmware.SaveLocation, rules *firmware.StateRules) (string, error) {
	if core := namedCore(g); core != "" {
		return core, nil
	}
	core, _, ok, err := e.Records.GameCore(ctx, e.DeviceID, g.RomFileID)
	if err != nil {
		return "", err
	}
	if ok && core != "" {
		return core, nil
	}
	if loc.Emulator != "" {
		return loc.Emulator, nil
	}
	core, _ = rules.DefaultCore(g.Platform)
	return core, nil
}

type pickedState struct {
	name string
	at   time.Time
}

func (e *Engine) collectStates(rules *firmware.StateRules, g Game, core string) (stateBank, bool, error) {
	folder, ok := rules.CoreFolder(core)
	if !ok {
		return stateBank{}, false, nil
	}
	root, err := rules.Root(e.romFolder(g), folder, romStem(g.Launch))
	if err != nil {
		return stateBank{}, false, err
	}
	b := stateBank{Core: core, Root: root, Bank: savesync.Bank{}, Files: map[savesync.StateSlot]stateFile{}}
	entries, err := e.Host.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return b, true, nil
	}
	if err != nil {
		return stateBank{}, false, fmt.Errorf("listing states in %s: %w", root, err)
	}
	present := map[string]bool{}
	picked := map[savesync.StateSlot]pickedState{}
	for _, en := range entries {
		name := en.Name()
		if !en.Type().IsRegular() || strings.HasPrefix(name, fetch.StagePrefix) {
			continue
		}
		present[name] = true
		s, at, ok := rules.Match(name)
		if !ok {
			continue
		}
		slot, ok := savesync.ParseStateSlot(s)
		if !ok {
			continue
		}
		if cur, ok := picked[slot]; ok && (cur.at.After(at) || cur.at.Equal(at) && cur.name > name) {
			continue
		}
		picked[slot] = pickedState{name: name, at: at}
	}
	for slot, p := range picked {
		full := path.Join(root, p.name)
		hash, size, err := e.hashFile(full)
		if err != nil {
			return stateBank{}, false, fmt.Errorf("hashing %s: %w", full, err)
		}
		if size == 0 {
			continue
		}
		f := stateFile{Path: full}
		if shot, ok := rules.Screenshot(p.name); ok && present[shot] {
			f.Screenshot = path.Join(root, shot)
		}
		b.Bank[slot] = hash
		b.Files[slot] = f
	}
	return b, true, nil
}

func (e *Engine) hashFile(p string) (string, int64, error) {
	real, err := e.Host.Real(p)
	if err != nil {
		return "", 0, err
	}
	f, err := os.Open(real)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", 0, err
	}
	h, err := savesync.HashBlob(f, info.Size())
	if err != nil {
		return "", 0, err
	}
	return h.Content, info.Size(), nil
}

func (l local) statesOn() bool {
	return l.Core != ""
}

func (l local) bank() stateBank {
	return stateBank{Core: l.Core, Root: l.stateRoot, Bank: l.States, Files: l.StateFiles}
}

func snapshotBank(s *romm.Snapshot, core string) savesync.Bank {
	out := savesync.Bank{}
	if s == nil || s.IsHardcore {
		return out
	}
	for k, st := range s.States[core] {
		if slot, ok := savesync.ParseStateSlot(k); ok {
			out[slot] = st.ContentHash
		}
	}
	return out
}

func (e *Engine) heldBank(ctx context.Context, heldID int, current *romm.Snapshot, core string) (savesync.Bank, error) {
	if current != nil && current.ID == heldID {
		return snapshotBank(current, core), nil
	}
	s, err := e.Server.Snapshot(ctx, heldID)
	if err != nil {
		return nil, fmt.Errorf("reading held snapshot %d: %w", heldID, err)
	}
	return snapshotBank(&s, core), nil
}

func reasonDecision(r savesync.Reason, snapshot *int) savesync.Decision {
	return savesync.Decision{Action: r.Action(), Reason: r, Snapshot: snapshot}
}

func (e *Engine) heldStates(ctx context.Context, heldID int, current *romm.Snapshot, core string) (savesync.Bank, bool, error) {
	b, err := e.heldBank(ctx, heldID, current, core)
	switch {
	case stopsRun(err) || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded):
		return nil, false, err
	case err != nil:
		e.warn("held snapshot unreadable, its states count as unknown", "snapshot", heldID, "err", err)
		return nil, false, nil
	}
	return b, true, nil
}

func (e *Engine) decide(ctx context.Context, l local, held *savesync.Point, snap *romm.Snapshot, current *savesync.Point) (savesync.Decision, error) {
	if l.statesOn() && !l.Hardcore && l.Save == nil && (held == nil || held.Save == nil) {
		var hp, cp *savesync.StatesPoint
		if snap != nil {
			cp = &savesync.StatesPoint{ID: snap.ID, Slots: snapshotBank(snap, l.Core), HasSave: snap.Save != nil}
		}
		if held != nil {
			hp = &savesync.StatesPoint{ID: held.ID}
		}
		if held != nil && snap != nil {
			b, _, err := e.heldStates(ctx, held.ID, snap, l.Core)
			if err != nil {
				return savesync.Decision{}, err
			}
			hp.Slots = b
		}
		return savesync.DecideStates(hp, cp, l.States), nil
	}
	d := savesync.Decide(savesync.Input{Held: held, Current: current, Local: l.Save})
	if !l.statesOn() || l.Hardcore || snap == nil {
		return d, nil
	}
	switch d.Action {
	case savesync.ActionAdopt:
		if !statesMove(l, *snap) {
			return d, nil
		}
		return e.decideAdopt(ctx, l, held, snap, d)
	case savesync.ActionDownload:
		if d.Reason != savesync.ReasonDownloadServerAhead || held == nil || !statesMove(l, *snap) {
			return d, nil
		}
		return e.decideServerAhead(ctx, l, held, snap, d)
	case savesync.ActionNothing:
		if held == nil || held.ID != snap.ID || snap.IsHardcore {
			return d, nil
		}
		if savesync.StatesChanged(snapshotBank(snap, l.Core), l.States, l.rules.AutoPushes) {
			return reasonDecision(savesync.ReasonPushStatesChanged, &snap.ID), nil
		}
	}
	return d, nil
}

func (e *Engine) decideAdopt(ctx context.Context, l local, held *savesync.Point, snap *romm.Snapshot, d savesync.Decision) (savesync.Decision, error) {
	cur := snapshotBank(snap, l.Core)
	if l.States.Equal(cur) {
		return d, nil
	}
	var hp *savesync.StatesPoint
	if held != nil {
		b, _, err := e.heldStates(ctx, held.ID, snap, l.Core)
		if err != nil {
			return savesync.Decision{}, err
		}
		hp = &savesync.StatesPoint{ID: held.ID, Slots: b}
	}
	sd := savesync.DecideStates(hp, &savesync.StatesPoint{ID: snap.ID, Slots: cur, HasSave: snap.Save != nil}, l.States)
	if sd.Action == savesync.ActionDownload || sd.Action == savesync.ActionConflict {
		return sd, nil
	}
	return d, nil
}

func (e *Engine) decideServerAhead(ctx context.Context, l local, held *savesync.Point, snap *romm.Snapshot, d savesync.Decision) (savesync.Decision, error) {
	if len(l.States) == 0 || l.States.Equal(snapshotBank(snap, l.Core)) {
		return d, nil
	}
	b, known, err := e.heldStates(ctx, held.ID, snap, l.Core)
	if err != nil {
		return savesync.Decision{}, err
	}
	if known && !savesync.StatesChanged(b, l.States, l.rules.AutoPushes) {
		return d, nil
	}
	return reasonDecision(savesync.ReasonConflictStatesBothChanged, &snap.ID), nil
}

var stateTagPattern = regexp.MustCompile(` \[(\d{4}-\d{2}-\d{2}_\d{2}-\d{2}-\d{2})(?:-(\d{3}))?\]`)

const stateTagLayout = "2006-01-02_15-04-05"

func stateTime(st romm.SnapshotState, created time.Time, skew time.Duration, zone *time.Location) time.Time {
	if t, ok := tagTime(st.FileName); ok {
		return t.Add(skew).In(zone)
	}
	return created.In(zone)
}

func tagTime(name string) (time.Time, bool) {
	stem := strings.TrimSuffix(name, path.Ext(name))
	m := stateTagPattern.FindAllStringSubmatch(stem, -1)
	if len(m) == 0 {
		return time.Time{}, false
	}
	last := m[len(m)-1]
	t, err := time.ParseInLocation(stateTagLayout, last[1], time.UTC)
	if err != nil {
		return time.Time{}, false
	}
	if last[2] != "" {
		ms, _ := time.ParseDuration(last[2] + "ms")
		t = t.Add(ms)
	}
	return t, true
}

const (
	zoneStep    = 15 * time.Minute
	maxZoneSkew = 14 * time.Hour
	tagSlack    = 15 * time.Second
)

func serverSkew(s romm.Snapshot) time.Duration {
	if s.CreatedAt.IsZero() {
		return 0
	}
	var names []string
	if s.Save != nil {
		names = append(names, s.Save.FileName)
	}
	for _, slots := range s.States {
		for _, st := range slots {
			names = append(names, st.FileName)
		}
	}
	var newest time.Time
	for _, n := range names {
		if t, ok := tagTime(n); ok && t.After(newest) {
			newest = t
		}
	}
	if newest.IsZero() {
		return 0
	}
	d := s.CreatedAt.Sub(newest)
	q := d.Round(zoneStep)
	if q.Abs() > maxZoneSkew || (d-q).Abs() > tagSlack {
		return 0
	}
	return q
}

func (e *Engine) warn(msg string, args ...any) {
	if e.Log != nil {
		e.Log.Warn(msg, args...)
	}
}

func (e *Engine) zone() *time.Location {
	return e.Clock().Location()
}

func stateLines(l local, plans []statePlan, server savesync.Bank, action savesync.Action, moves bool) []StateLine {
	if !l.statesOn() {
		return nil
	}
	dest := map[savesync.StateSlot]string{}
	for _, p := range plans {
		if p.core != l.Core {
			continue
		}
		for _, w := range p.writes {
			dest[w.slot] = w.dest
		}
	}
	var slots []savesync.StateSlot
	for s := range l.States {
		slots = append(slots, s)
	}
	for s := range server {
		if _, ok := l.States[s]; !ok {
			slots = append(slots, s)
		}
	}
	slices.Sort(slots)
	out := make([]StateLine, 0, len(slots))
	for _, s := range slots {
		sl := StateLine{Slot: s, LocalHash: l.States[s], ServerHash: server[s], Action: savesync.ActionNothing, Path: l.StateFiles[s].Path}
		if moves && sl.LocalHash != sl.ServerHash {
			sl.Action = action
		}
		if d, ok := dest[s]; ok {
			sl.Path = d
		}
		out = append(out, sl)
	}
	return out
}

func (e *Engine) describeStates(g Game, l local, snap *romm.Snapshot, action savesync.Action, line *Line) error {
	if !l.statesOn() {
		return nil
	}
	server := snapshotBank(snap, l.Core)
	switch action {
	case savesync.ActionDownload:
		if snap == nil {
			break
		}
		plans, err := e.planStates(g, l, *snap)
		if err != nil {
			return err
		}
		line.States = stateLines(l, plans, server, action, statesMove(l, *snap))
		return nil
	case savesync.ActionPush:
		line.States = stateLines(l, nil, server, action, !l.Hardcore)
		return nil
	case savesync.ActionConflict:
		line.States = stateLines(l, nil, server, action, true)
		return nil
	}
	line.States = stateLines(l, nil, server, action, false)
	return nil
}
