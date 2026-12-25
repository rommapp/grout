package firmware

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestSaveExtReplacesRomExtension(t *testing.T) {
	def := replaceOnce(locDef(""), `naming = { value = "retroarch" }`, "naming = { value = \"retroarch\" }\nsave_ext = { value = \"sav\" }")
	f := locFirmware(t, def, nil, Overrides{}, Registry{})
	if got := f.SaveName("Game.gb", "/mnt/SDCARD/Saves/GB"); got != "Game.sav" {
		t.Fatalf("%q", got)
	}
}

func TestSaveExtWithKeepRomExt(t *testing.T) {
	def := replaceOnce(locDef(""), `naming = { value = "retroarch" }`, "naming = { value = \"keep-rom-ext\" }\nsave_ext = { value = \"srm\" }")
	f := locFirmware(t, def, nil, Overrides{}, Registry{})
	if got := f.SaveName("Game.gb", "/mnt/SDCARD/Saves/GB"); got != "Game.gb.srm" {
		t.Fatalf("%q", got)
	}
}

func TestSaveExtYieldsToSavesOnDisk(t *testing.T) {
	def := replaceOnce(locDef(""), `naming = { value = "retroarch" }`, "naming = { value = \"retroarch\" }\nsave_ext = { value = \"sav\" }")
	f := locFirmware(t, def, fstest.MapFS{"mnt/SDCARD/Saves/GB/Other.srm": {}}, Overrides{}, Registry{})
	if got := f.SaveName("Game.gb", "/mnt/SDCARD/Saves/GB"); got != "Game.srm" {
		t.Fatalf("%q", got)
	}
}

func TestSaveExtRejectsUnknownExtension(t *testing.T) {
	for _, v := range []string{`"txt"`, `".sav"`, `""`, `true`} {
		_, err := LoadHost([]byte(multiFileDef+"[saves]\nsave_ext = { value = "+v+", src = \"x\" }"), Registry{})
		if err == nil || !strings.Contains(err.Error(), "saves.save_ext") {
			t.Fatalf("%s: err=%v", v, err)
		}
	}
}
