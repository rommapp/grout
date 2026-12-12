package history

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/rommapp/grout/core/savesync/engine"
)

func at(sec int) time.Time {
	return time.Date(2026, 12, 11, 10, 0, sec, 123000000, time.UTC)
}

func run(sec int, games ...int) Run {
	r := Run{Source: SourceUI, Scope: ScopeAll, Phase: engine.PhaseAll, Started: at(sec), Ended: at(sec + 1)}
	for _, g := range games {
		r.Lines = append(r.Lines, engine.Line{GameID: g, Game: "G"})
	}
	return r
}

func TestSaveThenRead(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	one, two := 3, 4
	r := run(1)
	r.Stopped = true
	r.Source = SourceCLI
	r.Scope = ScopeGame
	r.Phase = engine.PhasePre
	r.Lines = []engine.Line{
		{GameID: 1, Game: "A", RomPath: "a.gba", ServerCurrent: &one, Outcome: engine.OutcomeDone, Backup: "b"},
		{GameID: 2, Game: "B", Snapshot: &two, Outcome: engine.OutcomeFailed, Error: "boom"},
	}
	id, err := s.Save(r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Read(id)
	if err != nil {
		t.Fatal(err)
	}
	r.ID = id
	if !reflect.DeepEqual(got, r) {
		t.Fatalf("got %+v want %+v", got, r)
	}
	if id != "20261211T100001.123Z" {
		t.Fatalf("id %q", id)
	}
}

func TestKeepsNewest(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	var ids []string
	for i := 0; i < 52; i++ {
		r := run(0)
		r.Started = at(0).Add(time.Duration(i) * time.Minute)
		id, err := s.Save(r)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	entries, _ := os.ReadDir(s.Dir)
	if len(entries) != 50 {
		t.Fatalf("%d files", len(entries))
	}
	for _, id := range ids[:2] {
		if _, err := s.Read(id); err != ErrUnknownRun && err == nil {
			t.Fatalf("%s still readable", id)
		}
		if _, err := os.Stat(filepath.Join(s.Dir, id+".json")); err == nil {
			t.Fatalf("%s still present", id)
		}
	}
}

func TestSameStartGetsSuffix(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	a, err := s.Save(run(1))
	if err != nil {
		t.Fatal(err)
	}
	b, err := s.Save(run(1))
	if err != nil {
		t.Fatal(err)
	}
	c, err := s.Save(run(1))
	if err != nil {
		t.Fatal(err)
	}
	if a == b || b == c || a == c {
		t.Fatalf("%s %s %s", a, b, c)
	}
	if b != a+"-2" || c != a+"-3" {
		t.Fatalf("%s %s %s", a, b, c)
	}
}

func collect(t *testing.T, s Store) []Run {
	t.Helper()
	var runs []Run
	if err := s.Each(func(r Run) bool {
		runs = append(runs, r)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	return runs
}

func TestEachNewestFirst(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	for _, sec := range []int{2, 1, 3} {
		if _, err := s.Save(run(sec, sec)); err != nil {
			t.Fatal(err)
		}
	}
	runs := collect(t, s)
	if len(runs) != 3 || runs[0].Lines[0].GameID != 3 || runs[1].Lines[0].GameID != 2 || runs[2].Lines[0].GameID != 1 {
		t.Fatalf("%+v", runs)
	}
}

func TestEachStops(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	for _, sec := range []int{1, 2, 3} {
		if _, err := s.Save(run(sec, sec)); err != nil {
			t.Fatal(err)
		}
	}
	var seen []int
	if err := s.Each(func(r Run) bool {
		seen = append(seen, r.Lines[0].GameID)
		return len(seen) < 2
	}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(seen, []int{3, 2}) {
		t.Fatalf("seen %v", seen)
	}
}

func TestEachSkipsUnreadableFiles(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	if _, err := s.Save(run(1, 1)); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(s.Dir, "20261211T100005.000Z.json"), []byte(`{"id":`), 0o644)
	os.WriteFile(filepath.Join(s.Dir, "notes.txt"), []byte("x"), 0o644)
	if runs := collect(t, s); len(runs) != 1 {
		t.Fatalf("%d runs", len(runs))
	}
}

func TestEachMissingDir(t *testing.T) {
	s := Store{Dir: filepath.Join(t.TempDir(), "none"), Keep: 50}
	if runs := collect(t, s); len(runs) != 0 {
		t.Fatalf("%v", runs)
	}
}

func TestSaveKeepsRunFromEarlierClock(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 2}
	for _, sec := range []int{10, 20} {
		if _, err := s.Save(run(sec)); err != nil {
			t.Fatal(err)
		}
	}
	id, err := s.Save(run(5))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Read(id); err != nil {
		t.Fatalf("new run %q: %v", id, err)
	}
	ids, err := s.ids()
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"20261211T100020.123Z", id}; !reflect.DeepEqual(ids, want) {
		t.Fatalf("ids %v want %v", ids, want)
	}
}

func TestLatestStopsAtFirstHit(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	for _, sec := range []int{1, 2, 3} {
		if _, err := s.Save(run(sec, 7)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(s.path("20261211T100001.123Z"), 0); err != nil {
		t.Fatal(err)
	}
	var reads []string
	previous := readFile
	t.Cleanup(func() { readFile = previous })
	readFile = func(name string) ([]byte, error) {
		reads = append(reads, filepath.Base(name))
		return previous(name)
	}
	_, r, ok, err := s.Latest(7)
	if err != nil || !ok || !r.Started.Equal(at(3)) {
		t.Fatalf("%+v %v %v", r, ok, err)
	}
	if want := []string{"20261211T100003.123Z.json"}; !reflect.DeepEqual(reads, want) {
		t.Fatalf("reads %v want %v", reads, want)
	}
}

func TestPruneOnlyOwnFiles(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 1}
	os.WriteFile(filepath.Join(s.Dir, "notes.txt"), []byte("x"), 0o644)
	for i := 1; i <= 3; i++ {
		if _, err := s.Save(run(i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(s.Dir, "notes.txt")); err != nil {
		t.Fatal("notes.txt removed")
	}
	entries, _ := os.ReadDir(s.Dir)
	if len(entries) != 2 {
		t.Fatalf("%d entries", len(entries))
	}
}

func TestReadRejectsForeignID(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	for _, id := range []string{"../grout", "nope", ""} {
		if _, err := s.Read(id); err != ErrUnknownRun {
			t.Fatalf("%q: %v", id, err)
		}
	}
}

func TestLatestFindsNewestLine(t *testing.T) {
	s := Store{Dir: t.TempDir(), Keep: 50}
	s.Save(run(1, 7))
	mid := run(2, 7, 8)
	mid.Lines[0].Game = "mid"
	s.Save(mid)
	s.Save(run(3, 8))
	line, r, ok, err := s.Latest(7)
	if err != nil || !ok {
		t.Fatalf("%v %v", ok, err)
	}
	if line.Game != "mid" || !r.Started.Equal(at(2)) {
		t.Fatalf("%+v %+v", line, r)
	}
	_, _, ok, err = s.Latest(9)
	if err != nil || ok {
		t.Fatalf("%v %v", ok, err)
	}
}
