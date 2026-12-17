package saves

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"grout/cache"
	"grout/cfw"
	"grout/romm"
	"grout/settings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

// ErrRomNotFound means the game a launcher named is not one grout can match
// to the RomM library, so there is nothing to sync for it.
var ErrRomNotFound = errors.New("rom not found in the local library")

// LocateRom finds the game a launcher names by romPath in the local library,
// with its RomM ID filled in. It reads only the disk and the cache, so a game
// RomM does not know is turned away before any request is made.
func LocateRom(config *settings.Config, romPath string) (cfw.LocalRomFile, error) {
	cm := cache.GetCacheManager()
	if cm == nil {
		return cfw.LocalRomFile{}, errors.New("cache manager not available")
	}

	local, ok := FindLocalRom(cfw.ScanRoms(*config), romPath)
	if !ok {
		return cfw.LocalRomFile{}, fmt.Errorf("%w: %s", ErrRomNotFound, romPath)
	}
	nameNoExt := strings.TrimSuffix(local.FileName, filepath.Ext(local.FileName))
	rom, err := cm.GetRomByFSLookup(local.FSSlug, nameNoExt)
	if err != nil {
		return cfw.LocalRomFile{}, fmt.Errorf("%w: %s (%s)", ErrRomNotFound, romPath, local.FSSlug)
	}
	local.RomID = rom.ID
	local.RomName = rom.Name
	return local, nil
}

// ResolveSaveSyncForRom plans a sync for one game, found by LocateRom, the
// way a launcher hook needs it right before a game starts or right after it
// exits.
//
// Only that game's saves are hashed and sent, and the server is asked about
// that ROM alone, so the run stays short however large the library is. The
// plan is the same one a full sync would make for this game.
func ResolveSaveSyncForRom(client *romm.Client, config *settings.Config, deviceID string, rom cfw.LocalRomFile) (SyncResult, error) {
	logger := gaba.GetLogger()

	cm := cache.GetCacheManager()
	if cm == nil {
		return SyncResult{}, errors.New("cache manager not available")
	}

	resolvedRoms := map[int]cfw.LocalRomFile{rom.RomID: rom}

	logger.Debug("Resolving save sync for one ROM", "romID", rom.RomID, "romName", rom.RomName, "path", rom.FilePath)

	var localSaves []LocalSave
	for _, ls := range ScanSaves(config) {
		if ls.RomID == rom.RomID {
			localSaves = append(localSaves, ls)
		}
	}

	recordedSlots := loadRecordedSlots(deviceID)
	recordedHashes := loadRecordedHashes(deviceID)
	states := buildClientSaveStates(localSaves, config, recordedSlots)

	resp, err := client.Negotiate(romm.SyncNegotiatePayload{
		DeviceID: deviceID,
		Saves:    states,
		RomIDs:   []int{rom.RomID},
	})
	if err != nil {
		return SyncResult{}, fmt.Errorf("negotiate failed: %w", err)
	}

	// A server that predates rom_ids answers for the whole library. Saves of
	// other games are left for the next full sync.
	ops := make([]romm.SyncOperationSchema, 0, len(resp.Operations))
	for _, op := range resp.Operations {
		if op.RomID == rom.RomID {
			ops = append(ops, op)
		}
	}

	items := mapOperationsToItems(ops, localSaves, resolvedRoms, cm, config, recordedSlots, recordedHashes)
	items = append(items, discoverRemoteOnlySaves(client, config, deviceID, localSaves, items, resolvedRoms)...)

	logger.Debug("Resolved save sync for one ROM", "romID", rom.RomID, "items", len(items), "sessionID", resp.SessionID)

	return SyncResult{Items: items, SessionID: resp.SessionID}, nil
}

// FindLocalRom picks the scanned ROM a launcher means by romPath.
//
// The launcher and grout can reach the same card through different mounts
// (muOS has /mnt/union as well as each card's own), so after an exact match
// the file name decides, with the folder it sits in breaking a tie. A game
// that lives in a folder of its own, like a multi-disc set behind an .m3u, is
// matched by that folder.
func FindLocalRom(scan cfw.LocalRomScan, romPath string) (cfw.LocalRomFile, bool) {
	if romPath == "" {
		return cfw.LocalRomFile{}, false
	}
	target := filepath.Clean(romPath)

	for _, roms := range scan {
		for _, rom := range roms {
			if filepath.Clean(rom.FilePath) == target {
				return rom, true
			}
		}
	}

	// The file itself, then the folder holding it, then that folder's own
	// folder: a game folder can keep its discs one level down.
	path := target
	for range 3 {
		if rom, ok := matchByName(scan, path); ok {
			return rom, true
		}
		parent := filepath.Dir(path)
		if parent == path || parent == "." || parent == string(filepath.Separator) {
			break
		}
		path = parent
	}

	return cfw.LocalRomFile{}, false
}

// matchByName finds the one scanned entry named like path. Two entries with
// the same name are told apart by their folder; if that still leaves more
// than one, nothing matches rather than guessing.
func matchByName(scan cfw.LocalRomScan, path string) (cfw.LocalRomFile, bool) {
	name := filepath.Base(path)
	folder := filepath.Base(filepath.Dir(path))

	var sameName, sameFolder []cfw.LocalRomFile
	for _, roms := range scan {
		for _, rom := range roms {
			if rom.FileName != name {
				continue
			}
			sameName = append(sameName, rom)
			if filepath.Base(filepath.Dir(rom.FilePath)) == folder {
				sameFolder = append(sameFolder, rom)
			}
		}
	}

	switch {
	case len(sameFolder) == 1:
		return sameFolder[0], true
	case len(sameName) == 1:
		return sameName[0], true
	}
	return cfw.LocalRomFile{}, false
}

// Unattended keeps what can run with nobody there to ask.
//
// A game whose server saves sit in several slots, being pulled for the first
// time, is left out: picking one blindly could overwrite the save the player
// wanted, and that cannot be undone. Conflicts stay in the plan but are never
// executed, so they are reported and offered again on the next manual sync.
func Unattended(items []SyncItem) []SyncItem {
	pending := NeedsSlotChoice(items)
	if len(pending) == 0 {
		return items
	}

	drop := make(map[int]bool, len(pending))
	for _, index := range pending {
		drop[index] = true
		gaba.GetLogger().Info("Leaving a save for the next manual sync: several slots to choose from",
			"romID", items[index].LocalSave.RomID, "slots", items[index].AvailableSlots)
	}
	return Without(items, drop)
}
