package engine

import (
	"context"
	"log/slog"
	"time"

	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/romm"
)

type Server interface {
	Channels(ctx context.Context, deviceID string, romFileIDs []int) ([]romm.Channel, error)
	Push(ctx context.Context, deviceID string, m romm.Manifest, parts []romm.PushPart) (romm.PushResult, error)
	Hold(ctx context.Context, deviceID string, snapshotID int) (romm.Snapshot, error)
	DownloadSave(ctx context.Context, s romm.SnapshotSave) (*romm.Body, error)
	Saves(ctx context.Context, romIDs []int) ([]romm.Save, error)
	Snapshot(ctx context.Context, snapshotID int) (romm.Snapshot, error)
	DownloadState(ctx context.Context, s romm.SnapshotState) (*romm.Body, error)
	DownloadScreenshot(ctx context.Context, r romm.ScreenshotRef) (*romm.Body, error)
}

type Game struct {
	ID              int
	Name            string
	Platform        string
	RomFileID       int
	Launch          string
	Identities      []Identity
	LegacyLabel     string
	Emulator        string
	EmulatorVersion string
	Core            string
	CoreVersion     string
	Hardcore        *bool
}

type Engine struct {
	Firmware    *firmware.Firmware
	Host        host.Writable
	Units       Units
	Server      Server
	Records     Records
	DeviceID    string
	TempDir     string
	BackupDir   string
	BackupLimit int
	Clock       func() time.Time
	Log         *slog.Logger
}
