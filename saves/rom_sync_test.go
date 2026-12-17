package saves

import (
	"path/filepath"
	"testing"

	"grout/cfw"
)

func romAt(fsSlug, path string) cfw.LocalRomFile {
	return cfw.LocalRomFile{FSSlug: fsSlug, FileName: filepath.Base(path), FilePath: path}
}

func TestFindLocalRom_ExactPath(t *testing.T) {
	scan := cfw.LocalRomScan{
		"gba": {romAt("gba", "/mnt/union/ROMS/GBA/Pokemon Emerald.gba")},
	}

	rom, ok := FindLocalRom(scan, "/mnt/union/ROMS/GBA/Pokemon Emerald.gba")
	if !ok || rom.FSSlug != "gba" {
		t.Fatalf("got %+v, %v; want the gba rom", rom, ok)
	}
}

// muOS can hand over the card's own mount while grout scanned the union one.
func TestFindLocalRom_OtherMountSameFile(t *testing.T) {
	scan := cfw.LocalRomScan{
		"gba": {romAt("gba", "/mnt/union/ROMS/GBA/Pokemon Emerald.gba")},
	}

	rom, ok := FindLocalRom(scan, "/mnt/mmc/ROMS/GBA/Pokemon Emerald.gba")
	if !ok || rom.FilePath != "/mnt/union/ROMS/GBA/Pokemon Emerald.gba" {
		t.Fatalf("got %+v, %v; want the union copy", rom, ok)
	}
}

// The same file name on two systems is settled by the folder it sits in.
func TestFindLocalRom_SameNameTwoSystems(t *testing.T) {
	scan := cfw.LocalRomScan{
		"gb":  {romAt("gb", "/mnt/union/ROMS/GB/Tetris.zip")},
		"gbc": {romAt("gbc", "/mnt/union/ROMS/GBC/Tetris.zip")},
	}

	rom, ok := FindLocalRom(scan, "/mnt/mmc/ROMS/GBC/Tetris.zip")
	if !ok || rom.FSSlug != "gbc" {
		t.Fatalf("got %+v, %v; want the gbc rom", rom, ok)
	}
}

// When neither the path nor the folder tells two games apart, guessing could
// sync the wrong game's save.
func TestFindLocalRom_AmbiguousMatchesNothing(t *testing.T) {
	scan := cfw.LocalRomScan{
		"gb":  {romAt("gb", "/mnt/union/ROMS/GB/Tetris.zip")},
		"gbc": {romAt("gbc", "/mnt/union/ROMS/GBC/Tetris.zip")},
	}

	if rom, ok := FindLocalRom(scan, "/somewhere/else/Tetris.zip"); ok {
		t.Fatalf("matched %+v; want no match", rom)
	}
}

// A multi-disc game is scanned as its folder; the launcher opens a file inside.
func TestFindLocalRom_GameFolder(t *testing.T) {
	scan := cfw.LocalRomScan{
		"psx": {romAt("psx", "/mnt/union/ROMS/PS/Final Fantasy VII")},
	}

	rom, ok := FindLocalRom(scan, "/mnt/union/ROMS/PS/Final Fantasy VII/Final Fantasy VII.m3u")
	if !ok || rom.FSSlug != "psx" {
		t.Fatalf("got %+v, %v; want the game folder", rom, ok)
	}
}

func TestFindLocalRom_Unknown(t *testing.T) {
	scan := cfw.LocalRomScan{
		"gba": {romAt("gba", "/mnt/union/ROMS/GBA/Pokemon Emerald.gba")},
	}

	for _, path := range []string{"", "/mnt/union/ROMS/GBA/Other.gba"} {
		if rom, ok := FindLocalRom(scan, path); ok {
			t.Errorf("%q matched %+v; want no match", path, rom)
		}
	}
}

// Nobody is there to pick a slot, so a first pull with several to choose from
// waits for a manual sync. Conflicts stay, since they are never executed.
func TestUnattended_LeavesSlotChoicesAndKeepsTheRest(t *testing.T) {
	items := []SyncItem{
		{LocalSave: LocalSave{RomID: 1}, Action: ActionUpload},
		{LocalSave: LocalSave{RomID: 2}, Action: ActionDownload, AvailableSlots: []string{"autosave", "nuzlocke"}},
		{LocalSave: LocalSave{RomID: 3}, Action: ActionConflict},
		{LocalSave: LocalSave{RomID: 4}, Action: ActionDownload, AvailableSlots: []string{"autosave"}},
	}

	got := Unattended(items)

	want := []int{1, 3, 4}
	if len(got) != len(want) {
		t.Fatalf("kept %d items, want %d", len(got), len(want))
	}
	for i, romID := range want {
		if got[i].LocalSave.RomID != romID {
			t.Errorf("item %d is rom %d, want %d", i, got[i].LocalSave.RomID, romID)
		}
	}
}
