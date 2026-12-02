package ui

import (
	"errors"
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
		{ScreenSplash, OutcomeNeedsRegistration, ScreenRegistering},
		{ScreenSplash, OutcomeCancelled, exit},
		{ScreenSplash, OutcomeQuit, exit},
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
		{ScreenRegistering, OutcomeCancelled, ScreenSignIn},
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
	states := grout.StartupStates()
	found := false
	for _, s := range states {
		found = found || s == grout.StartupNeedsRegistration
		if _, ok := routes()[ScreenSplash][outcomeForStartup(s)]; !ok {
			t.Errorf("startup state %s has no splash route", s)
		}
	}
	if !found {
		t.Errorf("startup states %v miss %s", states, grout.StartupNeedsRegistration)
	}
	if got := outcomeForStartup(grout.StartupNeedsRegistration); got != OutcomeNeedsRegistration {
		t.Errorf("needs registration maps to %s", got)
	}
	if got := outcomeForStartup(grout.StartupState("bogus")); got != OutcomeUnreachable {
		t.Errorf("unknown state maps to %s", got)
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
	tbl.transition(ScreenSplash, Outcome{Kind: OutcomeUnreachable, Err: errors.New("x")}, stack)
	next, _ := tbl.transition(ScreenUnreachable, Outcome{Kind: OutcomeChangeServer}, stack)
	if next != ScreenServerForm || stack.Len() != 1 || stack.Peek().Screen != ScreenUnreachable {
		t.Fatalf("next = %d, stack len = %d", next, stack.Len())
	}
	pushed := stack.Peek().Input
	back, in := tbl.transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, stack)
	if back != ScreenUnreachable || !stack.IsEmpty() {
		t.Errorf("back = %d, empty = %v", back, stack.IsEmpty())
	}
	if in != pushed || in == nil {
		t.Errorf("input = %v, want %v", in, pushed)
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

func step(t *testing.T, tbl *table, stack *router.Stack, from Screen, kind OutcomeKind, want Screen) any {
	t.Helper()
	next, in := tbl.transition(from, Outcome{Kind: kind}, stack)
	if next != want {
		t.Fatalf("%d + %s = %d, want %d", from, kind, next, want)
	}
	return in
}

func reachSignIn(t *testing.T, tbl *table, stack *router.Stack) {
	t.Helper()
	step(t, tbl, stack, ScreenSplash, OutcomeNoServer, ScreenServerForm)
	step(t, tbl, stack, ScreenServerForm, OutcomeSaved, ScreenSplash)
	step(t, tbl, stack, ScreenSplash, OutcomeSignedOut, ScreenSignIn)
}

func TestFirstLaunchCancelWalksBack(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
	step(t, tbl, stack, ScreenServerForm, OutcomeCancelled, router.ScreenExit)
}

func TestCancelAfterFailedPairingLeavesSignIn(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	step(t, tbl, stack, ScreenSignIn, OutcomePair, ScreenPairing)
	step(t, tbl, stack, ScreenPairing, OutcomeFailed, ScreenSignIn)
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
}

func TestCancelAfterCodeEntryLeavesSignIn(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	step(t, tbl, stack, ScreenSignIn, OutcomeCode, ScreenCodeEntry)
	step(t, tbl, stack, ScreenCodeEntry, OutcomeCancelled, ScreenSignIn)
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
}

func TestCodeRetryDoesNotGrowStack(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	step(t, tbl, stack, ScreenSignIn, OutcomeCode, ScreenCodeEntry)
	before := stack.Len()
	for i := 0; i < 3; i++ {
		step(t, tbl, stack, ScreenCodeEntry, OutcomeRetry, ScreenCodeEntry)
	}
	if stack.Len() != before {
		t.Errorf("stack len = %d, want %d", stack.Len(), before)
	}
}

func TestUnreachableRetryLoopDoesNotGrowStack(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	for i := 0; i < 3; i++ {
		step(t, tbl, stack, ScreenSplash, OutcomeUnreachable, ScreenUnreachable)
		step(t, tbl, stack, ScreenUnreachable, OutcomeRetry, ScreenSplash)
	}
	if stack.Len() != 0 {
		t.Fatalf("stack len = %d, want 0", stack.Len())
	}
	step(t, tbl, stack, ScreenSplash, OutcomeSignedOut, ScreenSignIn)
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, router.ScreenExit)
}

func TestBackRestoresInput(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	e1 := errors.New("e1")
	next, in := tbl.transition(ScreenSplash, Outcome{Kind: OutcomeUnreachable, Err: e1}, stack)
	if next != ScreenUnreachable {
		t.Fatalf("next = %d", next)
	}
	step(t, tbl, stack, ScreenUnreachable, OutcomeChangeServer, ScreenServerForm)
	next, back := tbl.transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, stack)
	if next != ScreenUnreachable {
		t.Fatalf("next = %d", next)
	}
	if back != in {
		t.Errorf("input = %v, want %v", back, in)
	}
}

func TestSignOutCancelReturnsHome(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenHome)
	step(t, tbl, stack, ScreenHome, OutcomeSignOut, ScreenSignOutConfirm)
	step(t, tbl, stack, ScreenSignOutConfirm, OutcomeCancelled, ScreenHome)
	if stack.Len() != 0 {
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
