package savesync

import "github.com/rommapp/grout/core/romm"

type Point struct {
	ID   int
	Save *Hashes
}

type Input struct {
	Held    *Point
	Current *Point
	Local   *Hashes
}

type Decision struct {
	Action   Action
	Reason   Reason
	Snapshot *int
}

func decision(r Reason, snapshot *int) Decision {
	return Decision{Action: r.Action(), Reason: r, Snapshot: snapshot}
}

func Decide(in Input) Decision {
	if in.Current == nil {
		if in.Local != nil {
			return decision(ReasonPushEmptyChannel, nil)
		}
		return decision(ReasonNothingNoSave, nil)
	}
	current := &in.Current.ID
	if in.Held == nil {
		switch {
		case in.Local == nil:
			return decision(ReasonDownloadFirstSync, current)
		case in.Current.Save != nil && in.Local.Same(*in.Current.Save):
			return decision(ReasonAdoptMatchesCurrent, current)
		}
		return decision(ReasonConflictFirstSync, current)
	}
	dirty := in.Local != nil && (in.Held.Save == nil || !in.Local.Same(*in.Held.Save))
	holdsCurrent := in.Held.ID == in.Current.ID
	switch {
	case in.Local == nil && holdsCurrent && in.Current.Save != nil:
		return decision(ReasonDownloadLocalMissing, current)
	case holdsCurrent && dirty:
		return decision(ReasonPushLocalChanged, current)
	case holdsCurrent:
		return decision(ReasonNothingUpToDate, nil)
	case dirty && in.Current.Save != nil && in.Local.Same(*in.Current.Save):
		return decision(ReasonAdoptChangedToCurrent, current)
	case dirty:
		return decision(ReasonConflictBothChanged, current)
	}
	return decision(ReasonDownloadServerAhead, current)
}

func PushConflict(r romm.PushResult) (Decision, bool) {
	var current *int
	if r.Current != nil {
		current = &r.Current.ID
	}
	switch {
	case r.Kind == romm.PushMoved && r.Reason == romm.ReasonMoved:
		return decision(ReasonConflictMoved, current), true
	case r.Kind == romm.PushMoved && r.Reason == romm.ReasonMovedFromOlder:
		return decision(ReasonConflictMovedFromOlder, current), true
	case r.Kind == romm.PushHardcoreDowngrade:
		return decision(ReasonConflictHardcoreDowngrade, current), true
	}
	return Decision{}, false
}
