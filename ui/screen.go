package ui

import (
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
)

type Screen = router.Screen

const (
	ScreenSplash Screen = iota
	ScreenServerForm
	ScreenSignIn
	ScreenPairing
	ScreenCodeEntry
	ScreenRegistering
	ScreenRegisterFailed
	ScreenUnreachable
	ScreenTooOld
	ScreenHome
	ScreenSignOutConfirm
)

const screenBack Screen = -2

func Screens() []Screen {
	return []Screen{
		ScreenSplash, ScreenServerForm, ScreenSignIn, ScreenPairing, ScreenCodeEntry,
		ScreenRegistering, ScreenRegisterFailed, ScreenUnreachable, ScreenTooOld,
		ScreenHome, ScreenSignOutConfirm,
	}
}

type OutcomeKind string

const (
	OutcomeNoServer          OutcomeKind = "no_server"
	OutcomeSignedOut         OutcomeKind = "signed_out"
	OutcomeUnreachable       OutcomeKind = "unreachable"
	OutcomeTooOld            OutcomeKind = "too_old"
	OutcomeReady             OutcomeKind = "ready"
	OutcomeSaved             OutcomeKind = "saved"
	OutcomeCancelled         OutcomeKind = "cancelled"
	OutcomePair              OutcomeKind = "pair"
	OutcomeCode              OutcomeKind = "code"
	OutcomeChangeServer      OutcomeKind = "change_server"
	OutcomeSignedIn          OutcomeKind = "signed_in"
	OutcomeNeedsRegistration OutcomeKind = "needs_registration"
	OutcomeFailed            OutcomeKind = "failed"
	OutcomeRegistered        OutcomeKind = "registered"
	OutcomeRetry             OutcomeKind = "retry"
	OutcomeQuit              OutcomeKind = "quit"
	OutcomeSignOut           OutcomeKind = "sign_out"
	OutcomeConfirmed         OutcomeKind = "confirmed"
)

type Outcome struct {
	Kind       OutcomeKind
	Startup    grout.Startup
	Err        error
	DeviceName string
}

func outcomeOf(input any) Outcome {
	o, _ := input.(Outcome)
	return o
}

func outcomeForStartup(s grout.StartupState) OutcomeKind {
	switch s {
	case grout.StartupNoServer:
		return OutcomeNoServer
	case grout.StartupSignedOut:
		return OutcomeSignedOut
	case grout.StartupUnreachable:
		return OutcomeUnreachable
	case grout.StartupTooOld:
		return OutcomeTooOld
	case grout.StartupNeedsRegistration:
		return OutcomeNeedsRegistration
	case grout.StartupReady:
		return OutcomeReady
	default:
		return OutcomeUnreachable
	}
}
