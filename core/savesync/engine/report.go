package engine

import (
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

type Phase string

const (
	PhaseAll  Phase = "all"
	PhasePre  Phase = "pre"
	PhasePost Phase = "post"
)

func Phases() []Phase {
	return []Phase{PhaseAll, PhasePre, PhasePost}
}

type Outcome string

const (
	OutcomeDone     Outcome = "done"
	OutcomePlanned  Outcome = "planned"
	OutcomeDeferred Outcome = "deferred"
	OutcomeRecorded Outcome = "recorded"
	OutcomeSkipped  Outcome = "skipped"
	OutcomeFailed   Outcome = "failed"
)

func Outcomes() []Outcome {
	return []Outcome{OutcomeDone, OutcomePlanned, OutcomeDeferred, OutcomeRecorded, OutcomeSkipped, OutcomeFailed}
}

type Choice string

const (
	ChoiceKeepLocal  Choice = "keep_local"
	ChoiceKeepServer Choice = "keep_server"
)

func Choices() []Choice {
	return []Choice{ChoiceKeepLocal, ChoiceKeepServer}
}

type Line struct {
	GameID        int             `json:"game_id"`
	Game          string          `json:"game"`
	RomFileID     int             `json:"rom_file_id"`
	RomPath       string          `json:"rom_path"`
	ChannelID     string          `json:"channel_id"`
	ChannelLabel  string          `json:"channel_label"`
	Format        romm.SaveFormat `json:"format"`
	Shape         romm.SaveShape  `json:"shape"`
	Emulator      string          `json:"emulator"`
	Core          string          `json:"core"`
	States        []StateLine     `json:"states"`
	LocalHash     string          `json:"local_hash"`
	RecordedHash  string          `json:"recorded_hash"`
	ServerCurrent *int            `json:"server_current"`
	ServerHash    string          `json:"server_hash"`
	Action        savesync.Action `json:"action"`
	Reason        savesync.Reason `json:"reason"`
	Outcome       Outcome         `json:"outcome"`
	Snapshot      *int            `json:"snapshot"`
	MigratedFrom  *int            `json:"migrated_from"`
	SavePath      string          `json:"save_path"`
	Backup        string          `json:"backup"`
	Error         string          `json:"error"`
	Err           error           `json:"-"`
}

type StateLine struct {
	Slot       savesync.StateSlot `json:"slot"`
	LocalHash  string             `json:"local_hash"`
	ServerHash string             `json:"server_hash"`
	Action     savesync.Action    `json:"action"`
	Path       string             `json:"path"`
}

type Report struct {
	Phase   Phase
	DryRun  bool
	Lines   []Line
	Stopped bool
	RunID   string
}
