package installs

import (
	"context"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

type State string

const (
	StateQueued           State = "queued"
	StateDownloading      State = "downloading"
	StateDone             State = "done"
	StateAlreadyInstalled State = "already_installed"
	StateFailed           State = "failed"
	StateCancelled        State = "cancelled"
)

type Update struct {
	RequestID  string
	GameID     int
	Name       string
	Platform   string
	State      State
	Reason     string
	LaunchPath string
	Placed     []string
}

type Outcome int

const (
	OutcomeReported Outcome = iota + 1
	OutcomeRetryLater
	OutcomeDropped
)

type Failure int

const (
	FailOffline Failure = iota + 1
	FailBusy
	FailTransient
	FailGone
	FailFull
	FailStorage
	FailDamaged
	FailFatal
)

type Game struct {
	ID           int
	Name         string
	Platform     string
	PlatformSlug string
	Kind         library.GameKind
	Supported    bool
	Installed    bool
	FileNames    map[int]string
	LaunchPath   string
}

type Placement struct {
	LaunchPath string
	Placed     []string
}

type Deps struct {
	Lookup         func(ctx context.Context, r romm.InstallRequest) (Game, error)
	Download       func(ctx context.Context, gameID, fileID int, progress func(library.Progress)) (Placement, error)
	Report         func(ctx context.Context, requestID string, status romm.InstallStatus, reason string) error
	MultiFileGames bool
	Classify       func(err error) Failure
}
