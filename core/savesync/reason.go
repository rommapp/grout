package savesync

type Action string

const (
	ActionNothing  Action = "nothing"
	ActionPush     Action = "push"
	ActionAdopt    Action = "adopt"
	ActionDownload Action = "download"
	ActionConflict Action = "conflict"
	ActionSkip     Action = "skip"
)

func Actions() []Action {
	return []Action{ActionNothing, ActionPush, ActionAdopt, ActionDownload, ActionConflict, ActionSkip}
}

type Reason string

const (
	ReasonNothingNoSave              Reason = "nothing-no-save"
	ReasonNothingUpToDate            Reason = "nothing-up-to-date"
	ReasonNothingStatesUpToDate      Reason = "nothing-states-up-to-date"
	ReasonPushEmptyChannel           Reason = "push-empty-channel"
	ReasonPushLocalChanged           Reason = "push-local-changed"
	ReasonPushStatesEmptyChannel     Reason = "push-states-empty-channel"
	ReasonPushStatesChanged          Reason = "push-states-changed"
	ReasonAdoptMatchesCurrent        Reason = "adopt-matches-current"
	ReasonAdoptChangedToCurrent      Reason = "adopt-changed-to-current"
	ReasonAdoptStatesMatchCurrent    Reason = "adopt-states-match-current"
	ReasonDownloadFirstSync          Reason = "download-first-sync"
	ReasonDownloadLocalMissing       Reason = "download-local-missing"
	ReasonDownloadServerAhead        Reason = "download-server-ahead"
	ReasonDownloadStatesFirstSync    Reason = "download-states-first-sync"
	ReasonDownloadStatesLocalMissing Reason = "download-states-local-missing"
	ReasonDownloadStatesServerAhead  Reason = "download-states-server-ahead"
	ReasonConflictFirstSync          Reason = "conflict-first-sync"
	ReasonConflictBothChanged        Reason = "conflict-both-changed"
	ReasonConflictMoved              Reason = "conflict-moved"
	ReasonConflictMovedFromOlder     Reason = "conflict-moved-from-older"
	ReasonConflictHardcoreDowngrade  Reason = "conflict-hardcore-downgrade"
	ReasonConflictStatesFirstSync    Reason = "conflict-states-first-sync"
	ReasonConflictStatesBothChanged  Reason = "conflict-states-both-changed"
	ReasonNeedsChannelChoice         Reason = "needs-channel-choice"
	ReasonNeedsSigilChoice           Reason = "needs-sigil-choice"
	ReasonUntracked                  Reason = "untracked"
	ReasonUnsupported                Reason = "unsupported"
	ReasonSkipLegacySaves            Reason = "skip-legacy-saves"
	ReasonFailed                     Reason = "failed"
)

type reasonInfo struct {
	reason      Reason
	action      Action
	description string
}

var reasons = []reasonInfo{
	{ReasonNothingNoSave, ActionNothing, "The channel has no current and the device has no save."},
	{ReasonNothingUpToDate, ActionNothing, "The device holds the current and its save is unchanged."},
	{ReasonNothingStatesUpToDate, ActionNothing, "The device holds the current and its save states are unchanged."},
	{ReasonPushEmptyChannel, ActionPush, "The channel has no current; the device's save becomes it."},
	{ReasonPushLocalChanged, ActionPush, "The device holds the current and its save changed since."},
	{ReasonPushStatesEmptyChannel, ActionPush, "The channel has no current, or the current holds no save states; the device's states become them."},
	{ReasonPushStatesChanged, ActionPush, "The device holds the current and only its save states changed since."},
	{ReasonAdoptMatchesCurrent, ActionAdopt, "First sync on this device; its save already equals the current."},
	{ReasonAdoptChangedToCurrent, ActionAdopt, "The channel moved on and the device's save changed to equal it."},
	{ReasonAdoptStatesMatchCurrent, ActionAdopt, "The device's save states already equal the current's."},
	{ReasonDownloadFirstSync, ActionDownload, "First sync on this device, which has no save."},
	{ReasonDownloadLocalMissing, ActionDownload, "The device holds the current but its save is gone."},
	{ReasonDownloadServerAhead, ActionDownload, "The channel moved on and the device's save is unchanged."},
	{ReasonDownloadStatesFirstSync, ActionDownload, "First sync on this device; the current holds every local save state, or the device has none."},
	{ReasonDownloadStatesLocalMissing, ActionDownload, "The device holds the current but its save states are gone."},
	{ReasonDownloadStatesServerAhead, ActionDownload, "The channel moved on and the device's save states are unchanged."},
	{ReasonConflictFirstSync, ActionConflict, "First sync on this device; its save differs from the current."},
	{ReasonConflictBothChanged, ActionConflict, "The channel moved on and the device's save changed too."},
	{ReasonConflictMoved, ActionConflict, "A push lost a race: the channel moved on from the current it expected."},
	{ReasonConflictMovedFromOlder, ActionConflict, "A push lost a race: it built on a snapshot older than the current it expected."},
	{ReasonConflictHardcoreDowngrade, ActionConflict, "A softcore save would replace a hardcore current."},
	{ReasonConflictStatesFirstSync, ActionConflict, "First sync on this device; its save states differ from the current's."},
	{ReasonConflictStatesBothChanged, ActionConflict, "The channel moved on and the device's save states changed too."},
	{ReasonNeedsChannelChoice, ActionSkip, "The channel this device was set to use is gone; pick another."},
	{ReasonNeedsSigilChoice, ActionSkip, "sigil found more than one place the save could be: alternates, profiles or an ambiguous card."},
	{ReasonUntracked, ActionSkip, "The file on the card matches no game in RomM."},
	{ReasonUnsupported, ActionSkip, "The current is a multi-file or folder save in the other format, which Grout cannot place."},
	{ReasonSkipLegacySaves, ActionSkip, "The channel has no current and RomM holds saves for the game from before channels."},
	{ReasonFailed, ActionSkip, "Reading, sending or placing the save failed; the line says why."},
}

func Reasons() []Reason {
	out := make([]Reason, len(reasons))
	for i, r := range reasons {
		out[i] = r.reason
	}
	return out
}

func (r Reason) info() reasonInfo {
	for _, i := range reasons {
		if i.reason == r {
			return i
		}
	}
	return reasonInfo{}
}

func (r Reason) Description() string {
	return r.info().description
}

func (r Reason) Action() Action {
	return r.info().action
}
