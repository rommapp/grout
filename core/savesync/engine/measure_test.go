package engine

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type measureEnv struct {
	e     *Engine
	root  string
	units *fakeUnits
}

func newMeasureEnv(t *testing.T) *measureEnv {
	t.Helper()
	def, err := firmware.Load("testfw")
	if err != nil {
		t.Fatal(err)
	}
	w, root := newNativeHost(t)
	fw, err := firmware.Resolve(def, w, firmware.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	units := newFakeUnits()
	return &measureEnv{
		e:     &Engine{Firmware: fw, Host: w, Units: units, DeviceID: "dev-a"},
		root:  root,
		units: units,
	}
}

func (m *measureEnv) real(p string) string {
	return filepath.Join(m.root, filepath.FromSlash(p))
}

func sum(s string) string {
	b := md5.Sum([]byte(s))
	return hex.EncodeToString(b[:])
}

const (
	gbaDir  = "/mnt/SDCARD/Saves/GBA"
	gba2Dir = "/mnt/SDCARD/Saves/GBA2"
)

func gbaGame() Game {
	return Game{ID: 1, Name: "Game", Platform: "gba", RomFileID: 5, Launch: "/mnt/SDCARD/Roms/GBA/Game.gba"}
}

func TestMeasurePrefersFolderHoldingSave(t *testing.T) {
	m := newMeasureEnv(t)
	put(t, m.root, "mnt/SDCARD/Saves/GBA2/Game.sav", "data")
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Loc.Dir != gba2Dir || l.Neutral || l.Format != romm.FormatNative {
		t.Fatalf("loc %+v neutral %v format %v", l.Loc, l.Neutral, l.Format)
	}
	if l.Save == nil || l.Save.Content != sum("data") {
		t.Fatalf("save %+v", l.Save)
	}
	if l.Name != "Game.sav" || l.Path != gba2Dir+"/Game.sav" || l.Shape != romm.ShapeSingle {
		t.Fatalf("name %q path %q shape %q", l.Name, l.Path, l.Shape)
	}
}

func TestMeasureFallsBackToFirstFolder(t *testing.T) {
	m := newMeasureEnv(t)
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Loc.Dir != gbaDir || !l.Neutral || l.Save != nil || l.Format != romm.FormatNeutral {
		t.Fatalf("loc %+v neutral %v save %v", l.Loc, l.Neutral, l.Save)
	}
}

func TestMeasureNeutralRequest(t *testing.T) {
	m := newMeasureEnv(t)
	g := gbaGame()
	g.Identities = []Identity{
		{Platform: "gba", SaveID: "SLUS-1"},
		{Platform: "gba", SaveID: "SLUS-2"},
		{Platform: "gba", TitleID: "SLUS-2"},
	}
	m.units.OptionsOut = map[string]string{"k": "v"}
	rec := &Record{State: []byte{4, 5}, PreState: []byte{7}}
	if _, err := m.e.measure(g, rec, PhaseAll); err != nil {
		t.Fatal(err)
	}
	if len(m.units.Collected) == 0 {
		t.Fatal("no collect")
	}
	got := m.units.Collected[0]
	want := UnitRequest{
		Emulator: "gpsp",
		Content:  g.Launch,
		Root:     m.real(gbaDir),
		Game:     g.Identities[0],
		GameIDs:  []string{"SLUS-1", "SLUS-2"},
		Options:  map[string]string{"k": "v"},
		State:    []byte{4, 5},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}

func TestMeasureDefaultIdentityAndSingleDisc(t *testing.T) {
	m := newMeasureEnv(t)
	if _, err := m.e.measure(gbaGame(), nil, PhaseAll); err != nil {
		t.Fatal(err)
	}
	got := m.units.Collected[0]
	if got.Game.Platform != "gba" || got.GameIDs != nil {
		t.Fatalf("game %+v ids %v", got.Game, got.GameIDs)
	}
}

func TestMeasureOddLaunchName(t *testing.T) {
	m := newMeasureEnv(t)
	g := gbaGame()
	g.Launch = "/mnt/SDCARD/Roms/GBA/Pokémon = Red (USA) [!].gba"
	put(t, m.root, "mnt/SDCARD/Saves/GBA2/Pokémon = Red (USA) [!].sav", "red")
	l, err := m.e.measure(g, nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Save == nil || l.Save.Content != sum("red") || l.Loc.Dir != gba2Dir {
		t.Fatalf("loc %+v save %+v", l.Loc, l.Save)
	}
}

func TestReasonNeedsSigilChoice(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{Err: ErrNeedsChoice})
	_, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if !errors.Is(err, ErrNeedsChoice) {
		t.Fatalf("err %v", err)
	}
}

func TestMeasureRestoreAgainIsMissing(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{C: Collected{
		Hashes:       savesync.Hashes{Content: "c", Identity: "i"},
		Data:         []byte("x"),
		RestoreAgain: true,
	}})
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Save != nil || !l.Neutral || l.Loc.Dir != gbaDir {
		t.Fatalf("save %v neutral %v dir %s", l.Save, l.Neutral, l.Loc.Dir)
	}
}

func TestMeasureNeutralHolds(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{C: Collected{
		Data:     []byte("unit"),
		Artifact: "art",
		Shape:    romm.ShapeFolder,
		Hashes:   savesync.Hashes{Content: "c", Identity: "i"},
		State:    []byte{1},
	}})
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Save == nil || *l.Save != (savesync.Hashes{Content: "c", Identity: "i"}) {
		t.Fatalf("save %+v", l.Save)
	}
	if string(l.Data) != "unit" || l.Artifact != "art" || l.Shape != romm.ShapeFolder || l.Path != gbaDir {
		t.Fatalf("local %+v", l)
	}
	if !reflect.DeepEqual(l.State, []byte{1}) {
		t.Fatalf("state %v", l.State)
	}
}

func TestMeasurePostClaimsChanged(t *testing.T) {
	m := newMeasureEnv(t)
	root := m.real(gbaDir)
	m.units.script(root,
		collectResult{C: Collected{Unowned: []string{"A", "B", "C"}, UnownedChanged: 2, Hashes: savesync.Hashes{Content: "first"}}},
		collectResult{C: Collected{Data: []byte("d"), Hashes: savesync.Hashes{Content: "second", Identity: "second"}, State: []byte{8}}},
	)
	rec := &Record{State: []byte{1}, PreState: []byte{2}}
	l, err := m.e.measure(gbaGame(), rec, PhasePost)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.units.Collected) != 2 {
		t.Fatalf("collects %d", len(m.units.Collected))
	}
	first, second := m.units.Collected[0], m.units.Collected[1]
	if !reflect.DeepEqual(first.State, []byte{2}) || !reflect.DeepEqual(second.State, []byte{2}) {
		t.Fatalf("states %v %v", first.State, second.State)
	}
	if first.Claimed != nil || !reflect.DeepEqual(second.Claimed, []string{"A", "B"}) {
		t.Fatalf("claimed %v %v", first.Claimed, second.Claimed)
	}
	if l.Save == nil || l.Save.Content != "second" {
		t.Fatalf("save %+v", l.Save)
	}
	if !reflect.DeepEqual(l.Req.Claimed, []string{"A", "B"}) {
		t.Fatalf("req %+v", l.Req)
	}
}

func TestMeasurePostWithoutPreStateUsesState(t *testing.T) {
	m := newMeasureEnv(t)
	rec := &Record{State: []byte{1}}
	if _, err := m.e.measure(gbaGame(), rec, PhasePost); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(m.units.Collected[0].State, []byte{1}) {
		t.Fatalf("state %v", m.units.Collected[0].State)
	}
}

func TestMeasurePreKeepsPreState(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{C: Collected{
		Unowned: []string{"A"},
		State:   []byte{6, 6},
		Data:    []byte("d"),
		Hashes:  savesync.Hashes{Content: "c", Identity: "c"},
	}})
	l, err := m.e.measure(gbaGame(), &Record{State: []byte{1}, PreState: []byte{2}}, PhasePre)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.PreState, []byte{6, 6}) {
		t.Fatalf("pre state %v", l.PreState)
	}
	if !reflect.DeepEqual(m.units.Collected[0].State, []byte{1}) {
		t.Fatalf("request state %v", m.units.Collected[0].State)
	}
	m2 := newMeasureEnv(t)
	m2.units.script(m2.real(gbaDir), collectResult{C: Collected{State: []byte{3}}})
	l, err = m2.e.measure(gbaGame(), nil, PhasePre)
	if err != nil {
		t.Fatal(err)
	}
	if l.PreState != nil {
		t.Fatalf("pre state %v", l.PreState)
	}
}

func TestMeasureNoLayoutIsNative(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{Err: ErrNoLayout})
	put(t, m.root, "mnt/SDCARD/Saves/GBA/Game.srm", "srm")
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Loc.Dir != gbaDir || l.Neutral || l.Format != romm.FormatNative {
		t.Fatalf("loc %+v neutral %v format %v", l.Loc, l.Neutral, l.Format)
	}
	if l.Save == nil || l.Save.Content != sum("srm") || l.Name != "Game.srm" {
		t.Fatalf("name %q save %+v", l.Name, l.Save)
	}
}

func TestMeasureNeutralHashesWithoutDataIsNoSave(t *testing.T) {
	m := newMeasureEnv(t)
	m.units.script(m.real(gbaDir), collectResult{C: Collected{Hashes: savesync.Hashes{Content: "c", Identity: "i"}}})
	l, err := m.e.measure(gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Save != nil || !l.Neutral || l.Loc.Dir != gbaDir {
		t.Fatalf("save %v neutral %v dir %s", l.Save, l.Neutral, l.Loc.Dir)
	}
}

func TestMeasureNoLocationsIsError(t *testing.T) {
	m := newMeasureEnv(t)
	g := gbaGame()
	g.Platform = "nowhere"
	if _, err := m.e.measure(g, nil, PhaseAll); err == nil {
		t.Fatal("want error")
	}
}
