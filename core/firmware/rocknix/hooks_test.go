package rocknix

import (
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

var vars = map[string]string{"card": "/storage", "roms": "/storage/roms"}

func conf(lines string) *host.Fake {
	return &host.Fake{Files: fstest.MapFS{"storage/.config/system/configs/system.cfg": &fstest.MapFile{Data: []byte(lines)}}}
}

func TestCoreFromSystemConf(t *testing.T) {
	for _, tc := range []struct {
		name, conf, folder, want string
		ok                       bool
	}{
		{"system core", "gba.core=gpsp\n", "gba", "gpsp", true},
		{"no line uses the table", "snes.core=snes9x\n", "gba", "", false},
		{"auto is unset", "gba.core=auto\n", "gba", "", false},
		{"last line wins", "gba.core=gpsp\ngba.core=mgba\n", "gba", "mgba", true},
		{"alias", "psx.core=pcsx_rearmed32\n", "psx", "pcsx_rearmed", true},
		{"folder differs from system", "colecovision.core=bluemsx\n", "coleco", "bluemsx", true},
		{"folder key is not the system", "coleco.core=bluemsx\n", "coleco", "", false},
		{"standalone is native", "psp.emulator=ppsspp-sa\n", "psp", "", true},
		{"retroarch emulator keeps core", "gba.emulator=retroarch\ngba.core=gpsp\n", "gba", "gpsp", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Core(conf(tc.conf), vars, tc.folder, "")
			if got != tc.want || ok != tc.ok {
				t.Fatalf("Core = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestHardcoreFromSystemConf(t *testing.T) {
	const game = "/storage/roms/psx/Crash.cue"
	for _, tc := range []struct {
		name, conf, game string
		want             bool
	}{
		{"global on", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", game, true},
		{"true spelling", "global.retroachievements=1\nglobal.retroachievements.hardcore=true\n", game, true},
		{"cheevos must be exactly 1", "global.retroachievements=true\nglobal.retroachievements.hardcore=1\n", game, false},
		{"system before global", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\npsx.retroachievements.hardcore=0\n", game, false},
		{"game before system", "global.retroachievements=1\npsx.retroachievements.hardcore=0\npsx[\"Crash.cue\"].retroachievements.hardcore=1\n", game, true},
		{"first line wins", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\nglobal.retroachievements.hardcore=0\n", game, true},
		{"empty value skipped", "global.retroachievements=1\npsx.retroachievements.hardcore=\nglobal.retroachievements.hardcore=1\n", game, true},
		{"system without cheevos", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", "/storage/roms/amiga/a.adf", false},
		{"folder maps to system", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\n", "/storage/roms/sgfx/a.pce", true},
		{"netplay forces off", "global.retroachievements=1\nglobal.retroachievements.hardcore=1\nglobal.netplay=1\n", game, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, decided, err := Hardcore(conf(tc.conf), vars, "pcsx_rearmed", tc.game)
			if err != nil || !decided || got != tc.want {
				t.Fatalf("Hardcore = %v, %v, %v; want %v", got, decided, err, tc.want)
			}
		})
	}
}

func TestHardcoreOutsideRomsIsUndecided(t *testing.T) {
	_, decided, err := Hardcore(conf("global.retroachievements=1\n"), vars, "pcsx_rearmed", "/media/psx/a.cue")
	if err != nil || decided {
		t.Fatalf("%v %v", decided, err)
	}
}

func TestCorePerGame(t *testing.T) {
	const rom = "/storage/roms/psx/Crash = #1.cue"
	for _, tc := range []struct {
		name, conf, want string
		ok               bool
	}{
		{"game core", "psx.core=pcsx_rearmed\npsx[\"Crash  1.cue\"].core=swanstation\n", "swanstation", true},
		{"game auto uses system", "psx.core=pcsx_rearmed\npsx[\"Crash  1.cue\"].core=auto\n", "pcsx_rearmed", true},
		{"game standalone is native", "psx[\"Crash  1.cue\"].emulator=duckstation-sa\n", "", true},
		{"other game ignored", "psx[\"Other.cue\"].core=swanstation\n", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := Core(conf(tc.conf), vars, "psx", rom)
			if got != tc.want || ok != tc.ok {
				t.Fatalf("Core = %q, %v; want %q, %v", got, ok, tc.want, tc.ok)
			}
		})
	}
}
