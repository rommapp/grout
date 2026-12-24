package savesync

import "maps"

type StateSlot string

const StateAuto StateSlot = "auto"

func StateSlots() []StateSlot {
	return []StateSlot{StateAuto, "0", "1", "2", "3", "4", "5", "6", "7", "8", "9"}
}

func ParseStateSlot(s string) (StateSlot, bool) {
	if s == string(StateAuto) || len(s) == 1 && s[0] >= '0' && s[0] <= '9' {
		return StateSlot(s), true
	}
	return "", false
}

type Bank map[StateSlot]string

func (b Bank) Equal(o Bank) bool {
	return maps.Equal(b, o)
}

func (b Bank) HeldBy(o Bank) bool {
	for slot, hash := range b {
		if got, ok := o[slot]; !ok || got != hash {
			return false
		}
	}
	return true
}

func (b Bank) WithoutAuto() Bank {
	out := maps.Clone(b)
	delete(out, StateAuto)
	return out
}

type StatesPoint struct {
	ID      int
	Slots   Bank
	HasSave bool
}

func DecideStates(held, current *StatesPoint, local Bank) Decision {
	if current == nil {
		if len(local) == 0 {
			return decision(ReasonNothingNoSave, nil)
		}
		return decision(ReasonPushStatesEmptyChannel, nil)
	}
	id := &current.ID
	if held == nil {
		switch {
		case len(local) == 0:
			return decision(ReasonDownloadStatesFirstSync, id)
		case current.HasSave && !local.HeldBy(current.Slots):
			return decision(ReasonConflictStatesFirstSync, id)
		case current.HasSave:
			return decision(ReasonDownloadStatesFirstSync, id)
		case local.Equal(current.Slots):
			return decision(ReasonAdoptStatesMatchCurrent, id)
		case len(current.Slots) == 0:
			return decision(ReasonPushStatesEmptyChannel, id)
		case !local.HeldBy(current.Slots):
			return decision(ReasonConflictStatesFirstSync, id)
		}
		return decision(ReasonDownloadStatesFirstSync, id)
	}
	dirty := len(local) > 0 && !local.Equal(held.Slots)
	if held.ID == current.ID {
		switch {
		case dirty:
			return decision(ReasonPushStatesChanged, id)
		case len(local) == 0 && len(current.Slots) > 0:
			return decision(ReasonDownloadStatesLocalMissing, id)
		}
		return decision(ReasonNothingStatesUpToDate, nil)
	}
	switch {
	case dirty && local.Equal(current.Slots):
		return decision(ReasonAdoptStatesMatchCurrent, id)
	case dirty:
		return decision(ReasonConflictStatesBothChanged, id)
	}
	return decision(ReasonDownloadStatesServerAhead, id)
}

func StatesChanged(held Bank, local Bank, autoPushes bool) bool {
	if len(local) == 0 {
		return false
	}
	if autoPushes {
		return !local.Equal(held)
	}
	return !local.WithoutAuto().Equal(held.WithoutAuto())
}
