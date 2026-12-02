package ui

import (
	"log/slog"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
)

type route struct {
	next  Screen
	clear bool
}

func routes() map[Screen]map[OutcomeKind]route {
	exit := route{next: router.ScreenExit}
	back := route{next: screenBack}
	to := func(s Screen) route { return route{next: s} }
	home := route{next: ScreenHome, clear: true}
	return map[Screen]map[OutcomeKind]route{
		ScreenSplash: {
			OutcomeNoServer:    to(ScreenServerForm),
			OutcomeSignedOut:   to(ScreenSignIn),
			OutcomeUnreachable: to(ScreenUnreachable),
			OutcomeTooOld:      to(ScreenTooOld),
			OutcomeReady:       home,
		},
		ScreenServerForm: {
			OutcomeSaved:     to(ScreenSplash),
			OutcomeCancelled: back,
		},
		ScreenSignIn: {
			OutcomePair:         to(ScreenPairing),
			OutcomeCode:         to(ScreenCodeEntry),
			OutcomeChangeServer: to(ScreenServerForm),
			OutcomeCancelled:    back,
		},
		ScreenPairing: {
			OutcomeSignedIn:    home,
			OutcomeFailed:      to(ScreenSignIn),
			OutcomeCancelled:   to(ScreenSignIn),
			OutcomeUnreachable: to(ScreenUnreachable),
		},
		ScreenCodeEntry: {
			OutcomeSignedIn:          home,
			OutcomeNeedsRegistration: to(ScreenRegistering),
			OutcomeRetry:             to(ScreenCodeEntry),
			OutcomeCancelled:         to(ScreenSignIn),
			OutcomeUnreachable:       to(ScreenUnreachable),
		},
		ScreenRegistering: {
			OutcomeRegistered: home,
			OutcomeFailed:     to(ScreenRegisterFailed),
		},
		ScreenRegisterFailed: {
			OutcomeRetry:     to(ScreenRegistering),
			OutcomeCancelled: to(ScreenSignIn),
		},
		ScreenUnreachable: {
			OutcomeRetry:        to(ScreenSplash),
			OutcomeChangeServer: to(ScreenServerForm),
			OutcomeQuit:         exit,
		},
		ScreenTooOld: {
			OutcomeQuit: exit,
		},
		ScreenHome: {
			OutcomeSignOut: to(ScreenSignOutConfirm),
			OutcomeQuit:    exit,
		},
		ScreenSignOutConfirm: {
			OutcomeConfirmed: {next: ScreenSignIn, clear: true},
			OutcomeCancelled: to(ScreenHome),
		},
	}
}

func isTransient(s Screen) bool {
	switch s {
	case ScreenSplash, ScreenPairing, ScreenRegistering, ScreenRegisterFailed, ScreenSignOutConfirm:
		return true
	}
	return false
}

type table struct {
	routes  map[Screen]map[OutcomeKind]route
	unknown func(from Screen, kind OutcomeKind)
}

func newTable() *table {
	return &table{routes: routes()}
}

func (t *table) transition(from Screen, result any, stack *router.Stack) (Screen, any) {
	outcome, ok := result.(Outcome)
	if !ok {
		return t.reportUnknown(from, "")
	}
	r, ok := t.routes[from][outcome.Kind]
	if !ok {
		return t.reportUnknown(from, outcome.Kind)
	}
	switch r.next {
	case router.ScreenExit:
		return router.ScreenExit, nil
	case screenBack:
		entry := stack.Pop()
		if entry == nil {
			return router.ScreenExit, nil
		}
		return entry.Screen, entry.Input
	}
	if r.clear {
		stack.Clear()
	} else if !isTransient(from) {
		stack.Push(from, nil, nil)
	}
	return r.next, outcome
}

func (t *table) reportUnknown(from Screen, kind OutcomeKind) (Screen, any) {
	slog.Error("unrouted ui outcome", "screen", int(from), "outcome", string(kind))
	if t.unknown != nil {
		t.unknown(from, kind)
	}
	return router.ScreenExit, nil
}
