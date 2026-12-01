package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rommapp/grout/core/firmware"
)

func TestRenderRoundTrips(t *testing.T) {
	c := firmware.Catalog{
		SigilRef:      "abc1234",
		Layouts:       []string{"a_standalone", "b"},
		StandaloneIDs: []string{"a_standalone"},
		LibretroRepo:  "github.com/libretro/libretro-core-info",
		LibretroRef:   "def5678",
		Cores:         map[string]string{"z": "Zed", "a": "A Core"},
	}
	out := render(c)
	if out != render(c) {
		t.Fatal("unstable output")
	}
	got, err := firmware.DecodeCatalog([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, c) {
		t.Fatalf("round trip = %+v, want %+v", got, c)
	}
}

func TestCoresFrom(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a_libretro.info"), []byte("display_name = \"x\"\ncorename = \"A Core\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b_libretro.info"), []byte("display_name = \"y\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := coresFrom(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, map[string]string{"a": "A Core"}) {
		t.Fatalf("coresFrom = %v", got)
	}
}

func TestStandaloneIDs(t *testing.T) {
	readme := "| id | platform | emulator | kind |\n|---|---|---|---|\n| `mgba` | [gba](gba.md) | mGBA | libretro |\n| `duckstation` | [psx](psx.md) | DuckStation | standalone |\n| `citra` | [3ds](3ds.md) | Citra, and its libretro core | standalone |\n"
	got := standaloneIDs([]byte(readme))
	if !reflect.DeepEqual(got, []string{"citra", "duckstation"}) {
		t.Fatalf("%v", got)
	}
}
