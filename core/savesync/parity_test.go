package savesync

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rommapp/grout/core/romm"
)

type golden struct {
	Name   string `json:"name"`
	Rule   string `json:"rule"`
	Source string `json:"source"`
}

type hashingCase struct {
	golden
	Members []struct {
		Name string `json:"name"`
		Data string `json:"data"`
	} `json:"members"`
	Shape    romm.SaveShape `json:"shape"`
	Content  string         `json:"content"`
	Identity string         `json:"identity"`
}

type pointJSON struct {
	ID   int     `json:"id"`
	Save *Hashes `json:"save"`
}

type decisionCase struct {
	golden
	Held    *pointJSON `json:"held"`
	Current *pointJSON `json:"current"`
	Local   *Hashes    `json:"local"`
	Action  Action     `json:"action"`
}

type pushCase struct {
	golden
	Status int             `json:"status"`
	Body   json.RawMessage `json:"body"`
	Kind   romm.PushKind   `json:"kind"`
}

func loadGolden[T any](t *testing.T, name string) []T {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "parity", name))
	if err != nil {
		t.Fatal(err)
	}
	var out []T
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if len(out) == 0 {
		t.Fatalf("%s has no cases", name)
	}
	return out
}

func (p *pointJSON) point() *Point {
	if p == nil {
		return nil
	}
	return &Point{ID: p.ID, Save: p.Save}
}

func TestParityHashing(t *testing.T) {
	for _, c := range loadGolden[hashingCase](t, "hashing.json") {
		t.Run(c.Name, func(t *testing.T) {
			members := make([]Member, len(c.Members))
			for i, m := range c.Members {
				members[i] = mem(m.Name, m.Data)
			}
			u, err := HashMembers(members)
			if err != nil {
				t.Fatal(err)
			}
			if u.Shape != c.Shape || u.Hashes.Identity != c.Identity || u.Hashes.Content != c.Content {
				t.Fatalf("got %+v", u)
			}
		})
	}
}

func TestParityDecisions(t *testing.T) {
	for _, c := range loadGolden[decisionCase](t, "decisions.json") {
		t.Run(c.Name, func(t *testing.T) {
			d := Decide(Input{Held: c.Held.point(), Current: c.Current.point(), Local: c.Local})
			if d.Action != c.Action {
				t.Fatalf("got %+v", d)
			}
		})
	}
}

func TestParityPushResponses(t *testing.T) {
	for _, c := range loadGolden[pushCase](t, "push_responses.json") {
		t.Run(c.Name, func(t *testing.T) {
			r, err := romm.ParsePushResponse(c.Status, c.Body)
			if err != nil {
				t.Fatal(err)
			}
			if r.Kind != c.Kind {
				t.Fatalf("got %s", r.Kind)
			}
		})
	}
}

func TestParityCoversEveryPushKind(t *testing.T) {
	seen := map[romm.PushKind]bool{}
	for _, c := range loadGolden[pushCase](t, "push_responses.json") {
		seen[c.Kind] = true
	}
	for _, k := range romm.PushKinds() {
		if !seen[k] {
			t.Errorf("no golden case for %s", k)
		}
	}
}

func TestGoldenCasesCiteTheirRule(t *testing.T) {
	var all []golden
	for _, c := range loadGolden[hashingCase](t, "hashing.json") {
		all = append(all, c.golden)
	}
	for _, c := range loadGolden[decisionCase](t, "decisions.json") {
		all = append(all, c.golden)
	}
	for _, c := range loadGolden[pushCase](t, "push_responses.json") {
		all = append(all, c.golden)
	}
	for _, g := range all {
		if g.Name == "" || g.Rule == "" || g.Source == "" {
			t.Errorf("case %+v lacks a name, rule or source", g)
		}
	}
}
