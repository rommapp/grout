package firmware

import (
	"slices"
	"testing"
)

func TestBiosRels(t *testing.T) {
	eq(t, BiosRels("DC_BOOT.BIN"), []string{"dc/dc_boot.bin"})
	eq(t, BiosRels("scph1001.bin"), []string{"scph1001.bin"})
	eq(t, BiosRels("program.rom"), []string{"SGB1.sfc/program.rom", "SGB2.sfc/program.rom"})
	eq(t, BiosRels("some/dir/scph1001.bin"), []string{"scph1001.bin"})
}

func TestBiosRelsTableShape(t *testing.T) {
	table, err := biosSubfolders()
	if err != nil {
		t.Fatal(err)
	}
	if len(table) == 0 {
		t.Fatal("empty table")
	}
	for k, rels := range table {
		if len(rels) == 0 {
			t.Fatalf("%s has no paths", k)
		}
	}
}

func TestBiosRelsCoreSubfolders(t *testing.T) {
	cases := map[string]string{
		"font.bmp":        "np2kai/font.bmp",
		"2608_BD.WAV":     "np2kai/2608_BD.WAV",
		"n88.rom":         "quasi88/n88.rom",
		"neocd_f.rom":     "neocd/neocd_f.rom",
		"iplrom.dat":      "keropi/iplrom.dat",
		"IPLROM.X1":       "xmil/IPLROM.X1",
		"cdimono1.zip":    "same_cdi/bios/cdimono1.zip",
		"CHRGEN.BIN":      "galaksija/CHRGEN.BIN",
		"scummmodern.zip": "scummvm/theme/scummmodern.zip",
		"encoding.dat":    "scummvm/extra/encoding.dat",
	}
	for file, want := range cases {
		if got := BiosRels(file); !slices.Contains(got, want) {
			t.Errorf("BiosRels(%q) = %v, want it to include %q", file, got, want)
		}
	}
}
