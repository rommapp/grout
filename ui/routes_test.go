package ui

import (
	"testing"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
)

func TestRoutes(t *testing.T) {
	exit := router.ScreenExit
	rows := []struct {
		from Screen
		kind OutcomeKind
		next Screen
	}{
		{ScreenSplash, OutcomeNoServer, ScreenServerForm},
		{ScreenSplash, OutcomeSignedOut, ScreenSignIn},
		{ScreenSplash, OutcomeUnreachable, ScreenUnreachable},
		{ScreenSplash, OutcomeTooOld, ScreenTooOld},
		{ScreenSplash, OutcomeReady, ScreenHome},
		{ScreenServerForm, OutcomeSaved, ScreenSplash},
		{ScreenServerForm, OutcomeCancelled, exit},
		{ScreenSignIn, OutcomePair, ScreenPairing},
		{ScreenSignIn, OutcomeCode, ScreenCodeEntry},
		{ScreenSignIn, OutcomeChangeServer, ScreenServerForm},
		{ScreenSignIn, OutcomeCancelled, exit},
		{ScreenPairing, OutcomeSignedIn, ScreenHome},
		{ScreenPairing, OutcomeFailed, ScreenSignIn},
		{ScreenPairing, OutcomeCancelled, ScreenSignIn},
		{ScreenPairing, OutcomeUnreachable, ScreenUnreachable},
		{ScreenCodeEntry, OutcomeSignedIn, ScreenHome},
		{ScreenCodeEntry, OutcomeNeedsRegistration, ScreenRegistering},
		{ScreenCodeEntry, OutcomeRetry, ScreenCodeEntry},
		{ScreenCodeEntry, OutcomeCancelled, ScreenSignIn},
		{ScreenCodeEntry, OutcomeUnreachable, ScreenUnreachable},
		{ScreenRegistering, OutcomeRegistered, ScreenHome},
		{ScreenRegistering, OutcomeFailed, ScreenRegisterFailed},
		{ScreenRegisterFailed, OutcomeRetry, ScreenRegistering},
		{ScreenRegisterFailed, OutcomeCancelled, ScreenSignIn},
		{ScreenUnreachable, OutcomeRetry, ScreenSplash},
		{ScreenUnreachable, OutcomeChangeServer, ScreenServerForm},
		{ScreenUnreachable, OutcomeQuit, exit},
		{ScreenTooOld, OutcomeQuit, exit},
		{ScreenHome, OutcomeSignOut, ScreenSignOutConfirm},
		{ScreenHome, OutcomeQuit, exit},
		{ScreenSignOutConfirm, OutcomeConfirmed, ScreenSignIn},
		{ScreenSignOutConfirm, OutcomeCancelled, ScreenHome},
	}
	for _, r := range rows {
		got, _ := newTable().transition(r.from, Outcome{Kind: r.kind}, router.NewStack())
		if got != r.next {
			t.Errorf("%d + %s = %d, want %d", r.from, r.kind, got, r.next)
		}
	}
}

func TestEveryScreenHasRoutes(t *testing.T) {
	valid := map[Screen]bool{screenBack: true, router.ScreenExit: true}
	for _, s := range Screens() {
		valid[s] = true
	}
	table := routes()
	for _, s := range Screens() {
		if len(table[s]) == 0 {
			t.Errorf("screen %d has no routes", s)
		}
	}
	for from, row := range table {
		for kind, r := range row {
			if !valid[r.next] {
				t.Errorf("%d + %s routes to unknown screen %d", from, kind, r.next)
			}
		}
	}
}

func TestEveryStartupStateRoutesFromSplash(t *testing.T) {
	for _, s := range grout.StartupStates() {
		if _, ok := routes()[ScreenSplash][outcomeForStartup(s)]; !ok {
			t.Errorf("startup state %s has no splash route", s)
		}
	}
}

func TestUnknownOutcomeIsReported(t *testing.T) {
	tbl := newTable()
	var gotFrom Screen
	var gotKind OutcomeKind
	fired := false
	tbl.unknown = func(from Screen, kind OutcomeKind) {
		fired = true
		gotFrom, gotKind = from, kind
	}
	next, _ := tbl.transition(ScreenHome, Outcome{Kind: OutcomeSaved}, router.NewStack())
	if next != router.ScreenExit {
		t.Errorf("next = %d, want exit", next)
	}
	if !fired || gotFrom != ScreenHome || gotKind != OutcomeSaved {
		t.Errorf("hook fired=%v from=%d kind=%s", fired, gotFrom, gotKind)
	}
}

func TestNonOutcomeResultIsReported(t *testing.T) {
	tbl := newTable()
	fired := false
	tbl.unknown = func(Screen, OutcomeKind) { fired = true }
	next, _ := tbl.transition(ScreenHome, "nope", router.NewStack())
	if next != router.ScreenExit || !fired {
		t.Errorf("next = %d fired = %v", next, fired)
	}
}

func TestBackWithEmptyStackExits(t *testing.T) {
	next, _ := newTable().transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, router.NewStack())
	if next != router.ScreenExit {
		t.Errorf("next = %d, want exit", next)
	}
}

func TestBackReturnsToPushedScreen(t *testing.T) {
	tbl := newTable()
	stack := router.NewStack()
	next, _ := tbl.transition(ScreenUnreachable, Outcome{Kind: OutcomeChangeServer}, stack)
	if next != ScreenServerForm || stack.Len() != 1 || stack.Peek().Screen != ScreenUnreachable {
		t.Fatalf("next = %d, stack len = %d", next, stack.Len())
	}
	back, _ := tbl.transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, stack)
	if back != ScreenUnreachable || !stack.IsEmpty() {
		t.Errorf("back = %d, empty = %v", back, stack.IsEmpty())
	}
}

func TestBackReturnsEarlierInput(t *testing.T) {
	stack := router.NewStack()
	earlier := Outcome{Kind: OutcomeRetry}
	stack.Push(ScreenUnreachable, earlier, nil)
	back, input := newTable().transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, stack)
	if back != ScreenUnreachable || input != earlier {
		t.Errorf("back = %d, input = %v", back, input)
	}
}

func TestTransientScreensAreNotPushed(t *testing.T) {
	stack := router.NewStack()
	newTable().transition(ScreenSplash, Outcome{Kind: OutcomeSignedOut}, stack)
	if !stack.IsEmpty() {
		t.Errorf("stack len = %d, want 0", stack.Len())
	}
}

func TestReadyClearsStack(t *testing.T) {
	stack := router.NewStack()
	stack.Push(ScreenSignIn, nil, nil)
	stack.Push(ScreenServerForm, nil, nil)
	newTable().transition(ScreenSplash, Outcome{Kind: OutcomeReady}, stack)
	if !stack.IsEmpty() {
		t.Errorf("stack len = %d, want 0", stack.Len())
	}
}
