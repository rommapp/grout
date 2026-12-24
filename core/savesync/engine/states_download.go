package engine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"

	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type stateWrite struct {
	slot       savesync.StateSlot
	state      romm.SnapshotState
	dest       string
	shot       string
	old        *stateFile
	staged     string
	stagedShot string
}

type statePlan struct {
	core    string
	writes  []stateWrite
	removes []stateFile
}

func (p statePlan) replaced() []stateFile {
	var out []stateFile
	for _, w := range p.writes {
		if w.old != nil {
			out = append(out, *w.old)
		}
	}
	return append(out, p.removes...)
}

func statesTouched(plans []statePlan) bool {
	for _, p := range plans {
		if len(p.replaced()) > 0 {
			return true
		}
	}
	return false
}

func statesMove(l local, current romm.Snapshot) bool {
	return l.statesOn() && !(current.IsHardcore && l.rules.HardcoreDownload == firmware.HardcoreKeep)
}

func (e *Engine) planStates(g Game, l local, current romm.Snapshot) ([]statePlan, error) {
	if !statesMove(l, current) {
		return nil, nil
	}
	banks := []stateBank{l.bank()}
	if !current.IsHardcore {
		for _, core := range slices.Sorted(maps.Keys(current.States)) {
			if core == l.Core {
				continue
			}
			b, ok, err := e.collectStates(l.rules, g, core)
			if err != nil {
				return nil, err
			}
			if ok {
				banks = append(banks, b)
			}
		}
	}
	zone := e.zone()
	var plans []statePlan
	for _, b := range banks {
		target := map[savesync.StateSlot]romm.SnapshotState{}
		if !current.IsHardcore {
			for k, st := range current.States[b.Core] {
				if slot, ok := savesync.ParseStateSlot(k); ok {
					target[slot] = st
				}
			}
		}
		p := statePlan{core: b.Core}
		for _, slot := range slices.Sorted(maps.Keys(target)) {
			st := target[slot]
			if have, ok := b.Bank[slot]; ok && have == st.ContentHash {
				continue
			}
			name, ok := l.rules.FileName(string(slot), stateTime(st, current.CreatedAt, zone))
			if !ok {
				return nil, fmt.Errorf("states for %s: no file name for slot %s", g.Name, slot)
			}
			w := stateWrite{slot: slot, state: st, dest: path.Join(b.Root, name)}
			if st.Screenshot != nil {
				if shot, ok := l.rules.Screenshot(name); ok {
					w.shot = path.Join(b.Root, shot)
				}
			}
			if f, ok := b.Files[slot]; ok {
				w.old = &f
			}
			p.writes = append(p.writes, w)
		}
		for _, slot := range slices.Sorted(maps.Keys(b.Files)) {
			if _, ok := target[slot]; !ok {
				p.removes = append(p.removes, b.Files[slot])
			}
		}
		plans = append(plans, p)
	}
	return plans, nil
}

func discardStates(e *Engine, plans []statePlan) {
	for _, p := range plans {
		for _, w := range p.writes {
			if w.staged != "" {
				fetch.Discard(e.Host, w.staged)
			}
			if w.stagedShot != "" {
				fetch.Discard(e.Host, w.stagedShot)
			}
		}
	}
}

func (e *Engine) stageStates(ctx context.Context, g Game, plans []statePlan) error {
	for i := range plans {
		for j := range plans[i].writes {
			w := &plans[i].writes[j]
			staged, err := e.stageBody(ctx, w.dest, func() (*romm.Body, error) { return e.Server.DownloadState(ctx, w.state) }, w.state.ContentHash)
			if err != nil {
				return fmt.Errorf("downloading state %s of %s: %w", w.slot, g.Name, err)
			}
			w.staged = staged
			if w.shot == "" {
				continue
			}
			staged, err = e.stageBody(ctx, w.shot, func() (*romm.Body, error) { return e.Server.DownloadScreenshot(ctx, *w.state.Screenshot) }, "")
			if err != nil {
				return fmt.Errorf("downloading the screenshot of state %s of %s: %w", w.slot, g.Name, err)
			}
			w.stagedShot = staged
		}
	}
	return nil
}

func (e *Engine) stageBody(ctx context.Context, dest string, open func() (*romm.Body, error), want string) (string, error) {
	body, err := open()
	if err != nil {
		return "", err
	}
	defer body.Close()
	f, staged, err := fetch.StageFile(e.Host, dest)
	if err != nil {
		return "", err
	}
	err = copyCapped(f, body)
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && want != "" {
		err = verifyStaged(f, want)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		fetch.Discard(e.Host, staged)
		return "", err
	}
	return staged, nil
}

func verifyStaged(f *os.File, want string) error {
	info, err := f.Stat()
	if err != nil {
		return err
	}
	h, err := savesync.HashBlob(f, info.Size())
	if err != nil {
		return err
	}
	if h.Content != want {
		return fmt.Errorf("content hash %s does not match %s", h.Content, want)
	}
	return nil
}

func (e *Engine) backupStates(dir string, plans []statePlan) error {
	for _, p := range plans {
		sub := filepath.Join(dir, "states", p.core)
		for _, f := range p.replaced() {
			for _, src := range []string{f.Path, f.Screenshot} {
				if src == "" {
					continue
				}
				if err := e.backupFile(sub, src); err != nil {
					return fmt.Errorf("%s: %w", src, err)
				}
			}
		}
	}
	return nil
}

func (e *Engine) backupFile(dir, src string) error {
	real, err := e.Host.Real(src)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	return copyMember(filepath.Join(dir, path.Base(src)), func() (io.ReadCloser, error) { return os.Open(real) })
}

func (e *Engine) commitStates(plans []statePlan) error {
	for _, p := range plans {
		for _, w := range p.writes {
			if w.old != nil {
				if w.old.Path != w.dest {
					if err := e.removeCard(w.old.Path); err != nil {
						return err
					}
				}
				if w.old.Screenshot != "" && w.old.Screenshot != w.shot {
					if err := e.removeCard(w.old.Screenshot); err != nil {
						return err
					}
				}
			}
			if err := fetch.Commit(e.Host, w.staged, w.dest); err != nil {
				return err
			}
			if w.stagedShot != "" {
				if err := fetch.Commit(e.Host, w.stagedShot, w.shot); err != nil {
					return err
				}
			}
		}
		for _, f := range p.removes {
			for _, c := range []string{f.Path, f.Screenshot} {
				if c == "" {
					continue
				}
				if err := e.removeCard(c); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (e *Engine) removeCard(p string) error {
	real, err := e.Host.Real(p)
	if err != nil {
		return err
	}
	if err := os.Remove(real); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
