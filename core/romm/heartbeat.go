package romm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	if err := c.getJSON(ctx, "/api/heartbeat", nil, &h); err != nil {
		var se *StatusError
		if isDecodeError(err) || (errors.As(err, &se) && se.Code >= 400 && se.Code < 500) {
			return h, fmt.Errorf("%w: %v", ErrNotRomm, err)
		}
		return h, err
	}
	if h.System.Version == "" {
		return h, fmt.Errorf("%w: no version in the heartbeat", ErrNotRomm)
	}
	return h, nil
}

func isDecodeError(err error) bool {
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	return errors.As(err, &syntax) ||
		errors.As(err, &typed) ||
		errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF)
}

func (h Heartbeat) RequireSnapshots() error {
	if !h.Snapshots() {
		return ErrServerTooOld
	}
	return nil
}
