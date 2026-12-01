package knulli

import (
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

var vars = map[string]string{"card": "/userdata", "roms": "/userdata/roms"}

func conf(lines string) *host.Fake {
	return &host.Fake{Files: fstest.MapFS{"userdata/system/knulli.conf": &fstest.MapFile{Data: []byte(lines)}}}
}

func TestCoreFromConf(t *testing.T) {
	for _, tc := range []struct {
		name, conf, folder, want string
		ok                       bool
	}{
		{"system core", "gba.core=mgba\n", "gba", "mgba", true},
		{"no line uses the table", "snes.core=snes9x\n", "gba", "", false},
		{"commented line", "#gba.core=gpsp\n", "gba", "", false},
		{"alias", "megadrive.core=genesisplusgx\n", "megadrive", "genesis_plus_gx", true},
		{"system beats global", "global.core=fceumm\ngba.core=gpsp\n", "gba", "gpsp", true},
		{"global applies", "global.core=gpsp\n", "gba", "gpsp", true},
		{"default is unset", "gba.core=default\n", "gba", "", false},
		{"auto is unset", "gba.core=auto\n", "gba", "", false},
		{"last line wins", "gba.core=gpsp\ngba.core=mgba\n", "gba", "mgba", true},
		{"standalone is native", "nds.emulator=drastic\nnds.core=drastic\n", "nds", "", true},
		{"libretro emulator keeps core", "gba.emulator=libretro\ngba.core=gpsp\n", "gba", "gpsp", true},
		{"subfolder is not a system", "nds.core=melonds\n", "nds/advanced_drastic/saves", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Core(conf(tc.conf), vars, tc.folder)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("Core = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestCoreWithoutConf(t *testing.T) {
	if got, ok := Core(&host.Fake{Files: fstest.MapFS{}}, vars, "gba"); got != "" || ok {
		t.Fatalf("%q %v", got, ok)
	}
}

const psxGame = "/userdata/roms/psx/sub/Crash = #1.cue"

func TestHardcoreFromConf(t *testing.T) {
	for _, tc := range []struct {
		name, conf, emulator, game string
		want                       bool
	}{
		{"global both on", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", "pcsx_rearmed", psxGame, true},
		{"hardcore without cheevos", "global.retroachievements.hardcore=1\n", "pcsx_rearmed", psxGame, false},
		{"system turns hardcore off", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\npsx.retroachievements.hardcore=0\n", "pcsx_rearmed", psxGame, false},
		{"truthy words", "global.retroachievements=On\npsx.retroachievements.hardcore=enabled\n", "pcsx_rearmed", psxGame, true},
		{"folder level", "global.retroachievements=1\npsx.folder[\"/userdata/roms/psx/sub\"].retroachievements.hardcore=true\n", "pcsx_rearmed", psxGame, true},
		{"game level strips = and #", "global.retroachievements=1\npsx[\"Crash  1.cue\"].retroachievements.hardcore=1\n", "pcsx_rearmed", psxGame, true},
		{"core outside the allowlist", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", "mame2003_plus", psxGame, false},
		{"cheevos_force", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\nglobal.cheevos_force=1\n", "mame2003_plus", psxGame, true},
		{"alias in allowlist", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", "mednafen_pce_fast", "/userdata/roms/pcengine/a.pce", true},
		{"default ignored", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\npsx.retroachievements.hardcore=default\n", "pcsx_rearmed", psxGame, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, decided, err := Hardcore(conf(tc.conf), vars, tc.emulator, tc.game)
			if err != nil || !decided || got != tc.want {
				t.Fatalf("Hardcore = %v, %v, %v; want %v", got, decided, err, tc.want)
			}
		})
	}
}

func TestHardcoreOutsideRomsIsUndecided(t *testing.T) {
	_, decided, err := Hardcore(conf("global.retroachievements=1\n"), vars, "pcsx_rearmed", "/media/usb/psx/a.cue")
	if err != nil || decided {
		t.Fatalf("%v %v", decided, err)
	}
}

func TestHardcoreWithoutConfIsSoftcore(t *testing.T) {
	got, decided, err := Hardcore(&host.Fake{Files: fstest.MapFS{}}, vars, "pcsx_rearmed", psxGame)
	if err != nil || !decided || got {
		t.Fatalf("%v %v %v", got, decided, err)
	}
}
