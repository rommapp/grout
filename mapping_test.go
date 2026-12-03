package grout

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func mappingServer(t *testing.T) *fakeromm.Server {
	t.Helper()
	srv := fakeromm.New(t)
	srv.Platforms = []romm.Platform{
		{ID: 3, Slug: "n64", FSSlug: "n64", Name: "Nintendo 64"},
		{ID: 2, Slug: "psx", FSSlug: "psx", Name: "PlayStation"},
		{ID: 1, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance"},
	}
	return srv
}

func mappingGrout(t *testing.T, srv *fakeromm.Server) (*Grout, string) {
	t.Helper()
	o := testOptions(t, t.TempDir())
	g := open(t, o)
	if err := g.SetHost(config.Host{RootURI: srv.URL(), Token: "t"}); err != nil {
		t.Fatal(err)
	}
	return g, filepath.Join(o.Env["GROUT_ROOT"], "mnt", "SDCARD", "Roms")
}

func mkRoms(t *testing.T, roms string, folders ...string) {
	t.Helper()
	if err := os.MkdirAll(roms, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, f := range folders {
		if err := os.MkdirAll(filepath.Join(roms, f), 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func choiceBySlug(t *testing.T, m Mapping, fs string) MappingChoice {
	t.Helper()
	for _, c := range m.Platforms {
		if c.FSSlug == fs {
			return c
		}
	}
	t.Fatalf("no choice for %s", fs)
	return MappingChoice{}
}

func TestMappingChoicesOptions(t *testing.T) {
	g, roms := mappingGrout(t, mappingServer(t))
	mkRoms(t, roms, "GBA")
	m, err := g.MappingChoices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !m.RomsFound || len(m.Platforms) != 3 {
		t.Fatalf("mapping = %+v", m)
	}
	var names []string
	for _, c := range m.Platforms {
		names = append(names, c.Name)
	}
	if want := []string{"Game Boy Advance", "Nintendo 64", "PlayStation"}; !reflect.DeepEqual(names, want) {
		t.Fatalf("names = %v", names)
	}
	gba := choiceBySlug(t, m, "gba")
	wantGBA := []MappingOption{{MappingSkip, ""}, {MappingFolder, "GBA"}, {MappingCreate, "GBA Alt"}, {MappingCustom, ""}}
	if !reflect.DeepEqual(gba.Options, wantGBA) || gba.Selected != 1 {
		t.Fatalf("gba = %+v", gba)
	}
	psx := choiceBySlug(t, m, "psx")
	wantPSX := []MappingOption{{MappingSkip, ""}, {MappingCreate, "PSX"}, {MappingCustom, ""}}
	if !reflect.DeepEqual(psx.Options, wantPSX) || psx.Selected != 0 {
		t.Fatalf("psx = %+v", psx)
	}
	n64 := choiceBySlug(t, m, "n64")
	wantN64 := []MappingOption{{MappingSkip, ""}, {MappingCustom, ""}}
	if !reflect.DeepEqual(n64.Options, wantN64) || n64.Selected != 0 {
		t.Fatalf("n64 = %+v", n64)
	}
}

func TestMappingChoicesKeepsStoredMapping(t *testing.T) {
	g, roms := mappingGrout(t, mappingServer(t))
	mkRoms(t, roms, "GBA")
	if err := g.SetDirectoryMapping("gba", &config.DirectoryMapping{RomMSlug: "gba", RelativePath: "GBA Alt"}); err != nil {
		t.Fatal(err)
	}
	if err := g.SetDirectoryMapping("psx", &config.DirectoryMapping{RomMSlug: "psx", RelativePath: "Sony/PSX"}); err != nil {
		t.Fatal(err)
	}
	m, err := g.MappingChoices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	gba := choiceBySlug(t, m, "gba")
	if o := gba.Options[gba.Selected]; o.Kind != MappingCreate || o.RelativePath != "GBA Alt" {
		t.Fatalf("gba = %+v", gba)
	}
	psx := choiceBySlug(t, m, "psx")
	if o := psx.Options[psx.Selected]; o.Kind != MappingCustom || o.RelativePath != "Sony/PSX" {
		t.Fatalf("psx = %+v", psx)
	}
}

func TestMappingChoicesRomsMissing(t *testing.T) {
	g, _ := mappingGrout(t, mappingServer(t))
	m, err := g.MappingChoices(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if m.RomsFound || len(m.Platforms) != 0 {
		t.Fatalf("mapping = %+v", m)
	}
}

func TestMappingChoicesNotConfigured(t *testing.T) {
	g := openTest(t)
	_, err := g.MappingChoices(context.Background())
	wantCode(t, err, CodeNotConfigured)
}

func TestMappingChoicesServerError(t *testing.T) {
	srv := mappingServer(t)
	g, roms := mappingGrout(t, srv)
	mkRoms(t, roms)
	if err := g.SetDirectoryMapping("psx", &config.DirectoryMapping{RomMSlug: "psx", RelativePath: "PSX"}); err != nil {
		t.Fatal(err)
	}
	srv.SetPathStatus("/api/platforms", 500)
	_, err := g.MappingChoices(context.Background())
	wantCode(t, err, CodeServerUnreachable)
	cfg, _ := g.settings()
	want := map[string]config.DirectoryMapping{"psx": {RomMSlug: "psx", RelativePath: "PSX"}}
	if !reflect.DeepEqual(cfg.DirectoryMappings, want) {
		t.Fatalf("mappings = %+v", cfg.DirectoryMappings)
	}
}

func TestSaveMappingsCreatesFoldersAndReplaces(t *testing.T) {
	g, roms := mappingGrout(t, mappingServer(t))
	mkRoms(t, roms)
	if err := g.SetDirectoryMapping("psx", &config.DirectoryMapping{RomMSlug: "psx", RelativePath: "PSX"}); err != nil {
		t.Fatal(err)
	}
	err := g.SaveMappings(context.Background(), []MappingPick{{FSSlug: "gba", Slug: "gba", RelativePath: "GBA Alt"}})
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(roms, "GBA Alt")); err != nil || !fi.IsDir() {
		t.Fatalf("folder: %v", err)
	}
	cfg, _ := g.settings()
	want := map[string]config.DirectoryMapping{"gba": {RomMSlug: "gba", RelativePath: "GBA Alt"}}
	if !reflect.DeepEqual(cfg.DirectoryMappings, want) {
		t.Fatalf("mappings = %+v", cfg.DirectoryMappings)
	}
}

func TestSaveMappingsRefusesEscapingPaths(t *testing.T) {
	g, roms := mappingGrout(t, mappingServer(t))
	mkRoms(t, roms)
	if err := g.SetDirectoryMapping("psx", &config.DirectoryMapping{RomMSlug: "psx", RelativePath: "PSX"}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"../Saves", "/etc", "", "a/../../b", ".."} {
		err := g.SaveMappings(context.Background(), []MappingPick{{FSSlug: "gba", Slug: "gba", RelativePath: bad}})
		wantCode(t, err, CodeBadRequest)
		cfg, _ := g.settings()
		want := map[string]config.DirectoryMapping{"psx": {RomMSlug: "psx", RelativePath: "PSX"}}
		if !reflect.DeepEqual(cfg.DirectoryMappings, want) {
			t.Fatalf("%q: mappings = %+v", bad, cfg.DirectoryMappings)
		}
	}
	entries, err := os.ReadDir(filepath.Dir(roms))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("card entries = %v", entries)
	}
	if sub, _ := os.ReadDir(roms); len(sub) != 0 {
		t.Fatalf("roms entries = %v", sub)
	}
}
