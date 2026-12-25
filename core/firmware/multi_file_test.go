package firmware

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/rommapp/grout/core/firmware/host"
)

const multiFileDef = `
id = "fw"
name = "Firmware"
maintained = "upstream"
upstream = { repo = "github.com/x/fw", ref = "v1.0" }

[paths]
card  = { value = "/c", src = "x" }
roms  = { value = "{card}/Roms", src = "x" }
bios  = { value = "{card}/Bios", src = "x" }
saves = { value = "{card}/Saves", src = "x" }

[platform_sources]
roms = "x"
saves = "x"

[rom_folders]
`

func TestMultiFileGamesDefaultsTrue(t *testing.T) {
	if !loadResolved(t, "nextui", &host.Fake{Files: fstest.MapFS{}}).MultiFileGames() {
		t.Fatal("MultiFileGames = false without the key")
	}
}

func TestMultiFileGamesFalse(t *testing.T) {
	d, err := LoadHost([]byte(multiFileDef+`multi_file_games = { value = false, src = "x" }`), Registry{})
	if err != nil {
		t.Fatal(err)
	}
	f, err := Resolve(d, &host.Fake{}, Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	if f.MultiFileGames() {
		t.Fatal("MultiFileGames = true")
	}
}

func TestMultiFileGamesRejectsNonBool(t *testing.T) {
	_, err := LoadHost([]byte(multiFileDef+`multi_file_games = { value = "no", src = "x" }`), Registry{})
	if err == nil || !strings.Contains(err.Error(), "rom_folders.multi_file_games") {
		t.Fatalf("err=%v", err)
	}
}

func TestStringFactRejectsBool(t *testing.T) {
	_, err := LoadHost([]byte(multiFileDef+`style = { value = true, src = "x" }`), Registry{})
	if err == nil || !strings.Contains(err.Error(), "rom_folders.style") {
		t.Fatalf("err=%v", err)
	}
}
