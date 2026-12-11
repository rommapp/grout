package history

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/rommapp/grout/core/savesync/engine"
)

type Source string

const (
	SourceUI     Source = "ui"
	SourceCLI    Source = "cli"
	SourceLaunch Source = "launch"
)

func Sources() []Source {
	return []Source{SourceUI, SourceCLI, SourceLaunch}
}

type Scope string

const (
	ScopeAll  Scope = "all"
	ScopeGame Scope = "game"
)

func Scopes() []Scope {
	return []Scope{ScopeAll, ScopeGame}
}

type Run struct {
	ID      string        `json:"id"`
	Source  Source        `json:"source"`
	Scope   Scope         `json:"scope"`
	Phase   engine.Phase  `json:"phase"`
	Started time.Time     `json:"started"`
	Ended   time.Time     `json:"ended"`
	Stopped bool          `json:"stopped"`
	Lines   []engine.Line `json:"lines"`
}

type Store struct {
	Dir  string
	Keep int
}

var ErrUnknownRun = errors.New("unknown sync run")

const idLayout = "20060102T150405.000Z"

var idPattern = regexp.MustCompile(`^\d{8}T\d{6}\.\d{3}Z(-\d+)?$`)

func (s Store) path(id string) string {
	return filepath.Join(s.Dir, id+".json")
}

func (s Store) ids() ([]string, error) {
	entries, err := os.ReadDir(s.Dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		id := strings.TrimSuffix(e.Name(), ".json")
		if idPattern.MatchString(id) {
			ids = append(ids, id)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))
	return ids, nil
}

func (s Store) Save(r Run) (string, error) {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return "", err
	}
	base := r.Started.UTC().Format(idLayout)
	id := base
	for n := 2; ; n++ {
		if _, err := os.Stat(s.path(id)); errors.Is(err, os.ErrNotExist) {
			break
		}
		id = fmt.Sprintf("%s-%d", base, n)
	}
	r.ID = id
	if r.Lines == nil {
		r.Lines = []engine.Line{}
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(s.Dir, ".run-*.tmp")
	if err != nil {
		return "", err
	}
	_, werr := tmp.Write(data)
	cerr := tmp.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp.Name())
		return "", errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp.Name(), s.path(id)); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	s.prune()
	return id, nil
}

func (s Store) prune() {
	if s.Keep <= 0 {
		return
	}
	ids, err := s.ids()
	if err != nil || len(ids) <= s.Keep {
		return
	}
	for _, id := range ids[s.Keep:] {
		os.Remove(s.path(id))
	}
}

func (s Store) List() ([]Run, error) {
	ids, err := s.ids()
	if err != nil {
		return nil, err
	}
	runs := make([]Run, 0, len(ids))
	for _, id := range ids {
		r, err := s.Read(id)
		if err != nil {
			continue
		}
		runs = append(runs, r)
	}
	return runs, nil
}

func (s Store) Read(id string) (Run, error) {
	if !idPattern.MatchString(id) {
		return Run{}, ErrUnknownRun
	}
	data, err := os.ReadFile(s.path(id))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Run{}, ErrUnknownRun
		}
		return Run{}, err
	}
	var r Run
	if err := json.Unmarshal(data, &r); err != nil {
		return Run{}, err
	}
	return r, nil
}

func (s Store) Latest(gameID int) (engine.Line, Run, bool, error) {
	runs, err := s.List()
	if err != nil {
		return engine.Line{}, Run{}, false, err
	}
	for _, r := range runs {
		for _, l := range r.Lines {
			if l.GameID == gameID {
				return l, r, true, nil
			}
		}
	}
	return engine.Line{}, Run{}, false, nil
}
