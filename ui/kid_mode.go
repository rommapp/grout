package ui

import (
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

const kidModeUnlockChord = "kid_mode_unlock"

var showToast = gaba.ShowToast

func unlockChord() []icons.VirtualButton {
	return []icons.VirtualButton{icons.VirtualButtonL1, icons.VirtualButtonR1, icons.VirtualButtonSelect}
}

func unlockOptions(onTrigger func()) gaba.ChordOptions {
	return gaba.ChordOptions{
		Window:    1500 * time.Millisecond,
		Hold:      5 * time.Second,
		Strict:    true,
		OnTrigger: onTrigger,
	}
}

func (s *screens) registerKidModeUnlock() {
	if err := gaba.RegisterChord(kidModeUnlockChord, unlockChord(), unlockOptions(s.unlockKidMode)); err != nil {
		gaba.GetLogger().Error("unable to register the kid mode unlock", "error", err)
	}
}

func (s *screens) unlockKidMode() {
	if s.kidMode.CompareAndSwap(true, false) {
		showToast(localize("kid_mode_unlocked", "Kid Mode unlocked"), gaba.ToastOptions{})
	}
}
