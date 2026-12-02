package romm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
)

var ErrServerTooOld = errors.New("this RomM does not support save channels; update RomM to use Grout v3")

type Heartbeat struct {
	System struct {
		Version string `json:"VERSION"`
	} `json:"SYSTEM"`
	SaveSync *SaveSync `json:"SAVE_SYNC"`
	FinalURL *url.URL  `json:"-"`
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
	final, err := c.heartbeat(ctx, &h)
	if err != nil {
		var se *StatusError
		if isDecodeError(err) || (errors.As(err, &se) && notRommStatus(se.Code)) {
			return h, fmt.Errorf("%w: %v", ErrNotRomm, err)
		}
		return h, err
	}
	h.FinalURL = final
	if h.System.Version == "" {
		return h, fmt.Errorf("%w: no version in the heartbeat", ErrNotRomm)
	}
	return h, nil
}

func (c *Client) heartbeat(ctx context.Context, h *Heartbeat) (*url.URL, error) {
	resp, err := c.send(ctx, http.MethodGet, "/api/heartbeat", nil, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(h); err != nil {
		return nil, fmt.Errorf("romm: decoding /api/heartbeat: %w", err)
	}
	return resp.Request.URL, nil
}

func notRommStatus(code int) bool {
	if code == http.StatusTooManyRequests || code == http.StatusRequestTimeout {
		return false
	}
	return code >= 400 && code < 500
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
