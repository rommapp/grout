package saves

import (
	"errors"
	"fmt"

	"grout/cache"
	"grout/romm"
	"grout/settings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

// ResolveSaveUploads plans the uploads a full sync would make, and nothing
// else: no downloads, and no search for saves that exist only on the server.
//
// It is for a sync with little time left, such as while the system powers
// off, where a download cut short could leave a broken save. The server is
// asked only about the games local saves belong to.
func ResolveSaveUploads(client *romm.Client, config *settings.Config, deviceID string) (SyncResult, error) {
	logger := gaba.GetLogger()

	cm := cache.GetCacheManager()
	if cm == nil {
		return SyncResult{}, errors.New("cache manager not available")
	}

	localSaves := ScanSaves(config)
	recordedSlots := loadRecordedSlots(deviceID)
	recordedHashes := loadRecordedHashes(deviceID)
	states := buildClientSaveStates(localSaves, config, recordedSlots)

	// An empty scope, not nil: the server widens it with the ROMs of the saves
	// sent, so it answers about those games instead of the whole library.
	resp, err := client.Negotiate(romm.SyncNegotiatePayload{
		DeviceID: deviceID,
		Saves:    states,
		RomIDs:   []int{},
	})
	if err != nil {
		return SyncResult{}, fmt.Errorf("negotiate failed: %w", err)
	}

	items := mapOperationsToItems(UploadOperations(resp.Operations), localSaves, nil, cm, config, recordedSlots, recordedHashes)

	logger.Debug("Resolved save uploads", "localSaves", len(localSaves), "items", len(items), "sessionID", resp.SessionID)

	return SyncResult{Items: items, SessionID: resp.SessionID}, nil
}

// UploadOperations keeps the uploads of a negotiated plan.
func UploadOperations(ops []romm.SyncOperationSchema) []romm.SyncOperationSchema {
	uploads := make([]romm.SyncOperationSchema, 0, len(ops))
	for _, op := range ops {
		if op.Action == "upload" {
			uploads = append(uploads, op)
		}
	}
	return uploads
}

// WithoutRom drops a game's items from a plan, such as the game being played
// while the plan runs, whose save the emulator is still writing.
func WithoutRom(items []SyncItem, romID int) []SyncItem {
	kept := make([]SyncItem, 0, len(items))
	for _, item := range items {
		if item.LocalSave.RomID != romID {
			kept = append(kept, item)
		}
	}
	return kept
}
