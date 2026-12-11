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
	GameID        int
	Game          string
	RomFileID     int
	RomPath       string
	ChannelID     string
	ChannelLabel  string
	Format        romm.SaveFormat
	Shape         romm.SaveShape
	Emulator      string
	LocalHash     string
	RecordedHash  string
	ServerCurrent *int
	ServerHash    string
	Action        savesync.Action
	Reason        savesync.Reason
	Outcome       Outcome
	Snapshot      *int
	SavePath      string
	Backup        string
	Error         string
}

type Report struct {
	Phase   Phase
	DryRun  bool
	Lines   []Line
	Stopped bool
}
