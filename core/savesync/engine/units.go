package engine

import (
	"errors"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type Identity struct {
	Platform  string
	TitleID   string
	SaveID    string
	RawSerial string
	N64Header string
	N64MD5    string
	N64MD5N64 string
	Features  uint32
}

type UnitRequest struct {
	Emulator       string
	Content        string
	Root           string
	Game           Identity
	GameIDs        []string
	Options        map[string]string
	State          []byte
	Claimed        []string
	OverwriteLocal bool
	UnitName       string
}

type Collected struct {
	Data           []byte
	Artifact       string
	Shape          romm.SaveShape
	Hashes         savesync.Hashes
	State          []byte
	Unowned        []string
	UnownedChanged int
	RestoreAgain   bool
}

type Units interface {
	Collect(r UnitRequest) (Collected, error)
	Restore(unit []byte, r UnitRequest) (Collected, error)
	Primary(r UnitRequest) (string, error)
	Options(emulator, rommSlug string, read map[string]string) (map[string]string, error)
}

var (
	ErrNeedsChoice  = errors.New("sigil needs a choice")
	ErrLocalChanged = errors.New("the saves changed since the last sync")
	ErrNoLayout     = errors.New("sigil builds no unit for this emulator and platform")
)
