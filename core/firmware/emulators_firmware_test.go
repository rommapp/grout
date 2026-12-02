package firmware

import (
	"io/fs"
	"path"
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

func mockFirmware(t *testing.T, id string, extra fstest.MapFS) *Firmware {
	t.Helper()
	d, err := Load(id)
	if err != nil {
		t.Fatal(err)
	}
	mock, err := MockFS(id)
	if err != nil {
		t.Fatal(err)
	}
	env, err := MockEnv(id)
	if err != nil {
		t.Fatal(err)
	}
	files := fstest.MapFS{}
	err = fs.WalkDir(mock, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		data, err := fs.ReadFile(mock, p)
		if err != nil {
			return err
		}
		files[p] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range extra {
		files[k] = v
	}
	f, err := Resolve(d, &host.Fake{Files: files, Env: env}, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func romPath(t *testing.T, f *Firmware, slug string) string {
	t.Helper()
	dirs := f.RomDirs(slug)
	if len(dirs) == 0 {
		t.Fatalf("%s has no ROM folder", slug)
	}
	return path.Join(dirs[0], "Game.bin")
}

func firstEmulator(t *testing.T, f *Firmware, slug string) string {
	t.Helper()
	locs, _ := f.SaveLocations(slug, romPath(t, f, slug))
	if len(locs) == 0 {
		t.Fatalf("%s has no save location", slug)
	}
	return locs[0].Emulator
}

type emulatorSpot struct {
	firmware string
	want     map[string]string
	hardcore string
	files    fstest.MapFS
	cheevos  func(f *Firmware) fstest.MapFS
}

const bothCheevos = "cheevos_enable = \"true\"\ncheevos_hardcore_mode_enable = \"true\"\n"

func cheevosInConfig(f *Firmware) fstest.MapFS {
	p, err := resolvePath("retroarch.config", *f.Def.RetroArch.Config, f.Version, f.Host, f.vars(), f.reg)
	if err != nil {
		panic(err)
	}
	return fstest.MapFS{p[1:]: &fstest.MapFile{Data: []byte(bothCheevos)}}
}

func hardcoreKeyOnly(f *Firmware) fstest.MapFS {
	files := cheevosInConfig(f)
	for k := range files {
		files[k] = &fstest.MapFile{Data: []byte("cheevos_hardcore_mode_enable = \"true\"\n")}
	}
	return files
}

func knulliCheevos(*Firmware) fstest.MapFS {
	return fstest.MapFS{"userdata/system/knulli.conf": {Data: []byte("global.retroachievements=1\nglobal.retroachievements.hardcore=1\n")}}
}

func rocknixCheevos(*Firmware) fstest.MapFS {
	return fstest.MapFS{"storage/.config/system/configs/system.cfg": {Data: []byte("global.retroachievements=1\nglobal.retroachievements.hardcore=1\n")}}
}

func spruceCheevos(*Firmware) fstest.MapFS {
	return fstest.MapFS{"mnt/SDCARD/Saves/spruce/spruce-config.json": {Data: []byte(`{"menuOptions": {"RetroAchievements Settings": {"modeToggle": {"selected": "Hardcore"}}}}`)}}
}

func TestFirmwareEmulatorSpots(t *testing.T) {
	for _, tc := range []emulatorSpot{
		{firmware: "allium", want: map[string]string{"psx": "pcsx_rearmed", "gba": "gpsp", "snes": "mednafen_supafaust"}, hardcore: "psx"},
		{firmware: "onion", want: map[string]string{"psx": "pcsx_rearmed", "gba": "mgba", "snes": "mednafen_supafaust"}, hardcore: "psx"},
		{firmware: "muos", want: map[string]string{"psx": "pcsx_rearmed", "gba": "mgba", "snes": "snes9x"}, hardcore: "psx"},
		{firmware: "knulli", want: map[string]string{"psx": "pcsx_rearmed", "gba": "mgba", "snes": "snes9x"}, hardcore: "psx", cheevos: knulliCheevos},
		{firmware: "knulli", want: map[string]string{"gba": "gpsp", "snes": ""}, files: fstest.MapFS{"userdata/system/knulli.conf": {Data: []byte("gba.core=gpsp\nsnes.core=snes9x_next\n")}}},
		{firmware: "knulli", want: map[string]string{"nds": "", "genesis": "picodrive"}, files: fstest.MapFS{"usr/share/knulli/configgen/configgen-defaults-arch.yml": {Data: []byte("nds:\n  emulator: advanced_drastic\nmegadrive:\n  core: picodrive\n")}}},
		{firmware: "rocknix", want: map[string]string{"psx": "pcsx_rearmed", "gba": "mgba", "snes": "snes9x"}, hardcore: "psx", cheevos: rocknixCheevos},
		{firmware: "rocknix", want: map[string]string{"gba": "gpsp", "psx": "pcsx_rearmed"}, files: fstest.MapFS{"storage/.config/system/configs/system.cfg": {Data: []byte("gba.core=gpsp\npsx.core=pcsx_rearmed32\n")}}},
		{firmware: "spruce", want: map[string]string{"psx": "pcsx_rearmed", "gba": "", "snes": "mednafen_supafaust"}, hardcore: "psx", cheevos: spruceCheevos},
		{firmware: "leaf", want: map[string]string{"psx": "pcsx_rearmed", "gba": "mgba", "snes": "snes9x"}, hardcore: "psx", cheevos: hardcoreKeyOnly},
	} {
		t.Run(tc.firmware, func(t *testing.T) {
			f := mockFirmware(t, tc.firmware, tc.files)
			for slug, want := range tc.want {
				if got := firstEmulator(t, f, slug); got != want {
					t.Errorf("%s: emulator %q, want %q", slug, got, want)
				}
			}
			if tc.hardcore == "" {
				return
			}
			cheevos := tc.cheevos
			if cheevos == nil {
				cheevos = cheevosInConfig
			}
			files := fstest.MapFS{}
			for k, v := range tc.files {
				files[k] = v
			}
			for k, v := range cheevos(f) {
				files[k] = v
			}
			f = mockFirmware(t, tc.firmware, files)
			s, err := f.RetroArchSettings(firstEmulator(t, f, tc.hardcore), romPath(t, f, tc.hardcore))
			if err != nil || !s.Hardcore {
				t.Fatalf("hardcore %+v %v", s, err)
			}
		})
	}
}

func TestFirmwareFlycastRoots(t *testing.T) {
	for _, tc := range []struct {
		firmware string
		index    int
		want     string
	}{
		{"leaf", 0, "/mnt/sdcard/BIOS/dc"},
		{"muos", 1, "/run/muos/storage/bios/dc"},
		{"spruce", 0, "/mnt/SDCARD/BIOS/dc"},
	} {
		t.Run(tc.firmware, func(t *testing.T) {
			f := mockFirmware(t, tc.firmware, nil)
			locs, _ := f.SaveLocations("dc", romPath(t, f, "dc"))
			if len(locs) <= tc.index {
				t.Fatalf("%+v", locs)
			}
			if got := locs[tc.index]; got.Emulator != "flycast" || got.Dir != tc.want {
				t.Fatalf("%+v, want flycast at %s", locs, tc.want)
			}
		})
	}
}

func TestFirmwareKnulliFlycastStaysInSaveFolder(t *testing.T) {
	f := mockFirmware(t, "knulli", nil)
	locs, _ := f.SaveLocations("dc", romPath(t, f, "dc"))
	if len(locs) != 1 || locs[0].Emulator != "flycast" || locs[0].Dir != "/userdata/saves/dreamcast" {
		t.Fatalf("%+v", locs)
	}
}

func TestFirmwareFlycastArcadeKeepsSaveFolder(t *testing.T) {
	for _, tc := range []struct {
		firmware string
		slug     string
		rom      string
		want     string
	}{
		{"muos", "naomi", "/run/muos/storage/rom/naomi/Game.zip", "/run/muos/storage/save/file/Flycast"},
		{"spruce", "arcade", "/mnt/SDCARD/Roms/NAOMI/Game.zip", "/mnt/SDCARD/Saves/saves/Flycast"},
	} {
		t.Run(tc.firmware, func(t *testing.T) {
			f := mockFirmware(t, tc.firmware, nil)
			locs, _ := f.SaveLocations(tc.slug, tc.rom)
			var got []string
			for _, l := range locs {
				if l.Emulator == "flycast" {
					got = append(got, l.Dir)
				}
			}
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("%+v, want flycast at %s", locs, tc.want)
			}
		})
	}
}
