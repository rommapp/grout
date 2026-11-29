package spruce

import (
	"runtime"

	"github.com/rommapp/grout/core/firmware/host"
)

var archCores = map[string]host.Folder{
	"PS":     {Dir: "PCSX-ReARMed", Emulator: "pcsx_rearmed"},
	"FAKE08": {Dir: "fake-08", Emulator: "fake08"},
}

func ArchSaves(_ host.Host, romFolder string) ([]host.Folder, bool) {
	arch := "64"
	if runtime.GOARCH == "arm" {
		arch = "32"
	}
	folders := archFolders(romFolder, arch)
	return folders, folders != nil
}

func archFolders(romFolder, arch string) []host.Folder {
	core, ok := archCores[romFolder]
	if !ok {
		return nil
	}
	return []host.Folder{{Dir: core.Dir + "-" + arch, Emulator: core.Emulator}}
}
