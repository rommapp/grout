package romm

import (
	"context"
	"net/url"
	"time"
)

const maxInstallReason = 500

type InstallStatus string

const (
	InstallPending          InstallStatus = "pending"
	InstallTaken            InstallStatus = "taken"
	InstallDone             InstallStatus = "done"
	InstallAlreadyInstalled InstallStatus = "already_installed"
	InstallFailed           InstallStatus = "failed"
	InstallCancelled        InstallStatus = "cancelled"
)

type InstallRequest struct {
	ID        string        `json:"id"`
	RomID     int           `json:"rom_id"`
	FileIDs   []int         `json:"file_ids"`
	Status    InstallStatus `json:"status"`
	CreatedAt time.Time     `json:"created_at"`
}

type installReport struct {
	Status InstallStatus `json:"status"`
	Reason string        `json:"reason,omitempty"`
}

func installsPath(deviceID, leaf string) string {
	return "/api/devices/" + url.PathEscape(deviceID) + "/installs/" + url.PathEscape(leaf)
}

func (c *Client) ClaimInstalls(ctx context.Context, deviceID string) ([]InstallRequest, error) {
	var out []InstallRequest
	err := c.postJSON(ctx, installsPath(deviceID, "claim"), nil, &out)
	return out, err
}

func (c *Client) ReportInstall(ctx context.Context, deviceID, requestID string, status InstallStatus, reason string) error {
	if r := []rune(reason); len(r) > maxInstallReason {
		reason = string(r[:maxInstallReason])
	}
	return c.putJSON(ctx, installsPath(deviceID, requestID), installReport{Status: status, Reason: reason}, nil)
}
