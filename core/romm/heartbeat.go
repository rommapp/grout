package romm

import (
	"context"
	"errors"
)

var ErrServerTooOld = errors.New("this RomM does not support save channels; update RomM to use Grout v3")

type Heartbeat struct {
	System struct {
		Version string `json:"VERSION"`
	} `json:"SYSTEM"`
	SaveSync *SaveSync `json:"SAVE_SYNC"`
}

type SaveSync struct {
	SnapshotRetention          int `json:"SNAPSHOT_RETENTION"`
	SnapshotBranchLifetimeDays int `json:"SNAPSHOT_BRANCH_LIFETIME_DAYS"`
}

func (h Heartbeat) Snapshots() bool {
	return h.SaveSync != nil
}

func (c *Client) Heartbeat(ctx context.Context) (Heartbeat, error) {
	var h Heartbeat
	err := c.getJSON(ctx, "/api/heartbeat", nil, &h)
	return h, err
}

func (h Heartbeat) RequireSnapshots() error {
	if !h.Snapshots() {
		return ErrServerTooOld
	}
	return nil
}
