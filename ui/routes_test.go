package ui

import (
	"errors"
	"reflect"
	"testing"

	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

func TestRoutes(t *testing.T) {
	exit := router.ScreenExit
	rows := []struct {
		from Screen
		kind OutcomeKind
		next Screen
	}{
		{ScreenSplash, OutcomeNoServer, ScreenLanguage},
		{ScreenLanguage, OutcomeApplied, ScreenServerForm},
		{ScreenLanguage, OutcomeQuit, exit},
		{ScreenSplash, OutcomeSignedOut, ScreenSignIn},
		{ScreenSplash, OutcomeUnreachable, ScreenUnreachable},
		{ScreenSplash, OutcomeTooOld, ScreenTooOld},
		{ScreenSplash, OutcomeReady, ScreenPlatforms},
		{ScreenSplash, OutcomeNeedsRefresh, ScreenRefreshing},
		{ScreenSplash, OutcomeNeedsRegistration, ScreenSignIn},
		{ScreenSplash, OutcomeCancelled, exit},
		{ScreenSplash, OutcomeQuit, exit},
		{ScreenServerForm, OutcomeSaved, ScreenSignIn},
		{ScreenServerForm, OutcomeRetry, ScreenSplash},
		{ScreenServerForm, OutcomeQuit, exit},
		{ScreenSignIn, OutcomeQuit, exit},
		{ScreenPairing, OutcomeQuit, exit},
		{ScreenServerForm, OutcomeCancelled, exit},
		{ScreenSignIn, OutcomePair, ScreenPairing},
		{ScreenSignIn, OutcomeNeedsMapping, ScreenMapping},
		{ScreenSignIn, OutcomeNeedsRefresh, ScreenRefreshing},
		{ScreenSignIn, OutcomeReady, ScreenPlatforms},
		{ScreenPairing, OutcomeNeedsMapping, ScreenMapping},
		{ScreenPairing, OutcomeNeedsRefresh, ScreenRefreshing},
		{ScreenPairing, OutcomeReady, ScreenPlatforms},
		{ScreenPairing, OutcomeFailed, ScreenSignIn},
		{ScreenPairing, OutcomeCancelled, ScreenSignIn},
		{ScreenUnreachable, OutcomeRetry, ScreenSplash},
		{ScreenUnreachable, OutcomeChangeServer, ScreenServerForm},
		{ScreenUnreachable, OutcomeQuit, exit},
		{ScreenTooOld, OutcomeQuit, exit},
		{ScreenRefreshing, OutcomeRefreshed, ScreenPlatforms},
		{ScreenRefreshing, OutcomeFailed, ScreenUnreachable},
		{ScreenRefreshing, OutcomeCancelled, exit},
		{ScreenRefreshing, OutcomeQuit, exit},
		{ScreenPlatforms, OutcomeOpenPlatform, ScreenGames},
		{ScreenPlatforms, OutcomeOpenCollections, ScreenCollections},
		{ScreenPlatforms, OutcomeRetry, ScreenPlatforms},
		{ScreenPlatforms, OutcomeOpenSettings, ScreenSettings},
		{ScreenPlatforms, OutcomeQuit, exit},
		{ScreenSignOutConfirm, OutcomeConfirmed, ScreenSignIn},
		{ScreenSignOutConfirm, OutcomeCancelled, exit},
		{ScreenSettings, OutcomeBack, exit},
		{ScreenGeneralSettings, OutcomeBack, exit},
		{ScreenCollectionsSettings, OutcomeBack, exit},
		{ScreenTools, OutcomeBack, exit},
		{ScreenAdvanced, OutcomeBack, exit},
		{ScreenAdvanced, OutcomeExit, exit},
		{ScreenInfo, OutcomeSignOut, ScreenSignOutConfirm},
		{ScreenInfo, OutcomeBack, exit},
		{ScreenSettings, OutcomeOpenGeneral, ScreenGeneralSettings},
		{ScreenSettings, OutcomeOpenCollectionsSettings, ScreenCollectionsSettings},
		{ScreenSettings, OutcomeOpenMappings, ScreenMapping},
		{ScreenSettings, OutcomeOpenTools, ScreenTools},
		{ScreenSettings, OutcomeOpenAdvanced, ScreenAdvanced},
		{ScreenSettings, OutcomeOpenInfo, ScreenInfo},
		{ScreenCollections, OutcomeOpenCollection, ScreenCollectionPlatforms},
		{ScreenCollections, OutcomeBack, exit},
		{ScreenCollections, OutcomeOpenPlatform, ScreenGames},
		{ScreenCollectionPlatforms, OutcomeOpenPlatform, ScreenGames},
		{ScreenCollectionPlatforms, OutcomeBack, exit},
		{ScreenGames, OutcomeOpenGame, ScreenDetails},
		{ScreenGames, OutcomeSearch, ScreenSearch},
		{ScreenGames, OutcomeFilters, ScreenFilters},
		{ScreenGames, OutcomeRetry, ScreenGames},
		{ScreenGames, OutcomeBack, exit},
		{ScreenSearch, OutcomeApplied, ScreenGames},
		{ScreenSearch, OutcomeCancelled, ScreenGames},
		{ScreenFilters, OutcomeApplied, ScreenGames},
		{ScreenFilters, OutcomeCancelled, ScreenGames},
		{ScreenDetails, OutcomeBack, ScreenGames},
		{ScreenSplash, OutcomeNeedsMapping, ScreenMapping},
		{ScreenMapping, OutcomeSaved, ScreenRefreshing},
		{ScreenMapping, OutcomeSkipped, ScreenPlatforms},
		{ScreenMapping, OutcomeQuit, exit},
		{ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck},
		{ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu},
		{ScreenLegacyCheck, OutcomeMigrate, ScreenMigrateSaves},
		{ScreenLegacyCheck, OutcomeSignedOut, ScreenSplash},
		{ScreenSyncMenu, OutcomeMigrate, ScreenMigrateSaves},
		{ScreenMigrateSaves, OutcomeBack, ScreenSyncMenu},
		{ScreenMigrateSaves, OutcomeSignedOut, ScreenSplash},
		{ScreenMigrateSaves, OutcomeResolve, ScreenResolveConflicts},
		{ScreenMigrateSaves, OutcomePickChannel, ScreenChannelPicker},
		{ScreenSyncMenu, OutcomeSyncNow, ScreenSyncNow},
		{ScreenSyncMenu, OutcomeBack, exit},
		{ScreenSyncNow, OutcomeBack, ScreenSyncMenu},
		{ScreenSyncNow, OutcomeSignedOut, ScreenSplash},
		{ScreenSyncNow, OutcomeResolve, ScreenResolveConflicts},
		{ScreenSyncNow, OutcomePickChannel, ScreenChannelPicker},
		{ScreenSyncNow, OutcomeOpenRun, ScreenSyncRun},
		{ScreenMigrateSaves, OutcomeOpenRun, ScreenSyncRun},
		{ScreenSyncRun, OutcomeResolve, ScreenResolveConflicts},
		{ScreenSyncRun, OutcomePickChannel, ScreenChannelPicker},
		{ScreenSyncLine, OutcomeOpenRun, ScreenSyncRun},
		{ScreenSyncLine, OutcomeResolve, ScreenResolveConflicts},
		{ScreenSyncLine, OutcomePickChannel, ScreenChannelPicker},
		{ScreenSyncLine, OutcomeSignedOut, ScreenSplash},
		{ScreenResolveConflicts, OutcomeOpenRun, ScreenSyncRun},
		{ScreenResolveConflicts, OutcomeBack, exit},
		{ScreenResolveConflicts, OutcomeSignedOut, ScreenSplash},
		{ScreenChannelPicker, OutcomeBack, exit},
		{ScreenChannelPicker, OutcomeSignedOut, ScreenSplash},
	}
	for _, r := range rows {
		got, _ := newTable().transition(r.from, Outcome{Kind: r.kind}, router.NewStack())
		if got != r.next {
			t.Errorf("%d + %s = %d, want %d", r.from, r.kind, got, r.next)
		}
	}
}

func TestSyncFollowUpsReturnToSyncMenu(t *testing.T) {
	for _, c := range []struct {
		kind OutcomeKind
		to   Screen
	}{{OutcomeResolve, ScreenResolveConflicts}, {OutcomePickChannel, ScreenChannelPicker}} {
		tbl, stack := newTable(), router.NewStack()
		step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
		step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
		step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
		step(t, tbl, stack, ScreenSyncMenu, OutcomeSyncNow, ScreenSyncNow)
		step(t, tbl, stack, ScreenSyncNow, c.kind, c.to)
		step(t, tbl, stack, c.to, OutcomeBack, ScreenSyncMenu)
		step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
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
	next, _ := tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeSaved}, router.NewStack())
	if next != router.ScreenExit {
		t.Errorf("next = %d, want exit", next)
	}
	if !fired || gotFrom != ScreenPlatforms || gotKind != OutcomeSaved {
		t.Errorf("hook fired=%v from=%d kind=%s", fired, gotFrom, gotKind)
	}
}

func TestNonOutcomeResultIsReported(t *testing.T) {
	tbl := newTable()
	fired := false
	tbl.unknown = func(Screen, OutcomeKind) { fired = true }
	next, _ := tbl.transition(ScreenPlatforms, "nope", router.NewStack())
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
	if !reflect.DeepEqual(in, pushed) || in == nil {
		t.Errorf("input = %v, want %v", in, pushed)
	}
}

func TestBackReturnsEarlierInput(t *testing.T) {
	stack := router.NewStack()
	earlier := Outcome{Kind: OutcomeRetry}
	stack.Push(ScreenUnreachable, earlier, nil)
	back, input := newTable().transition(ScreenServerForm, Outcome{Kind: OutcomeCancelled}, stack)
	if back != ScreenUnreachable || !reflect.DeepEqual(input, earlier) {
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
	step(t, tbl, stack, ScreenSplash, OutcomeNoServer, ScreenLanguage)
	step(t, tbl, stack, ScreenLanguage, OutcomeApplied, ScreenServerForm)
	step(t, tbl, stack, ScreenServerForm, OutcomeSaved, ScreenSignIn)
}

func stepIn(t *testing.T, tbl *table, stack *router.Stack, from Screen, kind OutcomeKind, want Screen) Outcome {
	t.Helper()
	return outcomeOf(step(t, tbl, stack, from, kind, want))
}

func TestFirstLaunchBackChain(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	form := stepIn(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
	if form.Kind != OutcomeApplied || serverFormIsRoot(form) {
		t.Fatalf("server form input = %+v", form)
	}
	step(t, tbl, stack, ScreenServerForm, OutcomeCancelled, ScreenLanguage)
	step(t, tbl, stack, ScreenLanguage, OutcomeQuit, router.ScreenExit)
}

func TestResignInBackReachesRootServerForm(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeSignedOut, ScreenSignIn)
	form := stepIn(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
	if !serverFormIsRoot(form) || !stack.IsEmpty() {
		t.Fatalf("server form input = %+v, stack len = %d", form, stack.Len())
	}
	step(t, tbl, stack, ScreenServerForm, OutcomeSaved, ScreenSignIn)
	again := stepIn(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
	if !serverFormIsRoot(again) {
		t.Fatalf("server form input = %+v", again)
	}
	step(t, tbl, stack, ScreenServerForm, OutcomeCancelled, router.ScreenExit)
}

func TestCancelAfterFailedPairingLeavesSignIn(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	reachSignIn(t, tbl, stack)
	step(t, tbl, stack, ScreenSignIn, OutcomePair, ScreenPairing)
	step(t, tbl, stack, ScreenPairing, OutcomeFailed, ScreenSignIn)
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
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
	step(t, tbl, stack, ScreenSignIn, OutcomeCancelled, ScreenServerForm)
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
	if !reflect.DeepEqual(back, in) {
		t.Errorf("input = %v, want %v", back, in)
	}
}

func TestSettingsRoutes(t *testing.T) {
	opens := []struct {
		kind OutcomeKind
		to   Screen
	}{
		{OutcomeOpenGeneral, ScreenGeneralSettings},
		{OutcomeOpenCollectionsSettings, ScreenCollectionsSettings},
		{OutcomeOpenTools, ScreenTools},
		{OutcomeOpenAdvanced, ScreenAdvanced},
		{OutcomeOpenInfo, ScreenInfo},
	}
	for _, o := range opens {
		tbl, stack := newTable(), router.NewStack()
		step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
		step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSettings, ScreenSettings)
		tbl.last[ScreenSettings] = Outcome{Kind: OutcomeOpenSettings, Title: "kept"}
		step(t, tbl, stack, ScreenSettings, o.kind, o.to)
		got := step(t, tbl, stack, o.to, OutcomeBack, ScreenSettings)
		if out, _ := got.(Outcome); out.Title != "kept" {
			t.Errorf("%s: settings input = %+v, want it kept", o.kind, got)
		}
	}
}

func TestSignOutFromInfo(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSettings, ScreenSettings)
	step(t, tbl, stack, ScreenSettings, OutcomeOpenInfo, ScreenInfo)
	step(t, tbl, stack, ScreenInfo, OutcomeSignOut, ScreenSignOutConfirm)
	step(t, tbl, stack, ScreenSignOutConfirm, OutcomeCancelled, ScreenInfo)
	step(t, tbl, stack, ScreenInfo, OutcomeSignOut, ScreenSignOutConfirm)
	step(t, tbl, stack, ScreenSignOutConfirm, OutcomeConfirmed, ScreenSignIn)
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

func TestBackRowsReturnToPushedScreen(t *testing.T) {
	for _, from := range []Screen{ScreenCollections, ScreenCollectionPlatforms, ScreenGames} {
		stack := router.NewStack()
		stack.Push(ScreenPlatforms, nil, nil)
		got, _ := newTable().transition(from, Outcome{Kind: OutcomeBack}, stack)
		if got != ScreenPlatforms {
			t.Errorf("%d back = %d", from, got)
		}
	}
}

func TestSearchReturnsToGamesWithNewQuery(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenPlatform, ScreenGames)
	step(t, tbl, stack, ScreenGames, OutcomeSearch, ScreenSearch)
	q := library.Query{Search: "zel"}
	next, in := tbl.transition(ScreenSearch, Outcome{Kind: OutcomeApplied, Query: q}, stack)
	if next != ScreenGames || outcomeOf(in).Query.Search != "zel" {
		t.Fatalf("next = %d input = %v", next, in)
	}
	if stack.Len() != 1 || stack.Peek().Screen != ScreenPlatforms {
		t.Errorf("stack len = %d", stack.Len())
	}
}

func TestDetailsBackKeepsCursor(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	q := library.Query{PlatformID: 3, Search: "q"}
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: q}, stack)
	tbl.transition(ScreenGames, Outcome{Kind: OutcomeOpenGame, GameID: 42, Query: q}, stack)
	next, in := tbl.transition(ScreenDetails, Outcome{Kind: OutcomeBack, GameID: 42, Query: q}, stack)
	got := outcomeOf(in)
	if next != ScreenGames || got.GameID != 42 || got.Query.Search != "q" || got.Query.PlatformID != 3 {
		t.Errorf("next = %d input = %+v", next, got)
	}
}

func TestLeavingPlatformResetsQuery(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{PlatformID: 1, Search: "x"}}, stack)
	step(t, tbl, stack, ScreenGames, OutcomeBack, ScreenPlatforms)
	next, in := tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{PlatformID: 2}}, stack)
	if next != ScreenGames || outcomeOf(in).Query.Search != "" || outcomeOf(in).Query.PlatformID != 2 {
		t.Errorf("next = %d input = %+v", next, outcomeOf(in))
	}
}

func gamesInputAfterEchoedCancel(t *testing.T, via Screen, open OutcomeKind) {
	t.Helper()
	tbl, stack := newTable(), router.NewStack()
	q := library.Query{PlatformID: 7, Search: "mario", Filters: map[library.Dim][]string{library.DimGenre: {"RPG"}}}
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{PlatformID: 7}, Title: "SNES"}, stack)
	next, in := tbl.transition(ScreenGames, Outcome{Kind: open, GameID: 300, Query: q, Title: "SNES"}, stack)
	if next != via {
		t.Fatalf("next = %d, want %d", next, via)
	}
	echo := outcomeOf(in)
	echo.Kind = OutcomeCancelled
	next, in = tbl.transition(via, echo, stack)
	got := outcomeOf(in)
	if next != ScreenGames || got.GameID != 300 || !reflect.DeepEqual(got.Query, q) || got.Title != "SNES" {
		t.Errorf("next = %d input = %+v", next, got)
	}
	if stack.Len() != 1 || stack.Peek().Screen != ScreenPlatforms {
		t.Errorf("stack len = %d", stack.Len())
	}
}

func TestSearchCancelForwardsEcho(t *testing.T) {
	gamesInputAfterEchoedCancel(t, ScreenSearch, OutcomeSearch)
}

func TestFiltersCancelForwardsEcho(t *testing.T) {
	gamesInputAfterEchoedCancel(t, ScreenFilters, OutcomeFilters)
}

func TestSearchAppliedStillForwards(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{PlatformID: 7}}, stack)
	step(t, tbl, stack, ScreenGames, OutcomeSearch, ScreenSearch)
	_, in := tbl.transition(ScreenSearch, Outcome{Kind: OutcomeApplied, Query: library.Query{PlatformID: 7, Search: "z"}}, stack)
	if outcomeOf(in).Query.Search != "z" {
		t.Errorf("input = %+v", outcomeOf(in))
	}
}

func TestDetailsRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	q := library.Query{PlatformID: 3}
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: q}, stack)
	tbl.transition(ScreenGames, Outcome{Kind: OutcomeOpenGame, GameID: 42, Query: q}, stack)
	next, in := tbl.transition(ScreenDetails, Outcome{Kind: OutcomeOptions, GameID: 42, Query: q, Title: "Zelda"}, stack)
	got := outcomeOf(in)
	if next != ScreenGameOptions || got.GameID != 42 || got.Title != "Zelda" || got.Query.PlatformID != 3 {
		t.Errorf("options next = %d input = %+v", next, got)
	}
	step(t, tbl, stack, ScreenDetails, OutcomeBack, ScreenGames)
	next, _ = tbl.transition(ScreenDetails, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}

func TestGamesRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	q := library.Query{PlatformID: 3}
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform, Query: q}, stack)
	next, in := tbl.transition(ScreenGames, Outcome{Kind: OutcomeBios, Query: q, Title: "PlayStation", GameID: 42}, stack)
	got := outcomeOf(in)
	if next != ScreenBios || got.GameID != 42 || got.Title != "PlayStation" || got.Query.PlatformID != 3 {
		t.Errorf("bios next = %d input = %+v", next, got)
	}
	step(t, tbl, stack, ScreenBios, OutcomeBack, ScreenGames)
	next, _ = tbl.transition(ScreenGames, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}

func TestUnifiedRoutesBackToCollections(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenCollections, ScreenCollections)
	key := library.CollectionKey{RemoteID: "9"}
	open := Outcome{Kind: OutcomeOpenPlatform, Query: library.Query{Collection: &key}, Title: "Favourites", Unified: true}
	next, in := tbl.transition(ScreenCollections, open, stack)
	if next != ScreenGames || !outcomeOf(in).Unified {
		t.Fatalf("open next = %d input = %+v", next, outcomeOf(in))
	}
	next, in = tbl.transition(ScreenGames, Outcome{Kind: OutcomeSearch, Query: open.Query, Title: "Favourites", Unified: true}, stack)
	if next != ScreenSearch || !outcomeOf(in).Unified {
		t.Fatalf("search next = %d input = %+v", next, outcomeOf(in))
	}
	next, in = tbl.transition(ScreenSearch, Outcome{Kind: OutcomeApplied, Query: open.Query, Title: "Favourites", Unified: true}, stack)
	if next != ScreenGames || !outcomeOf(in).Unified {
		t.Fatalf("applied next = %d input = %+v", next, outcomeOf(in))
	}
	step(t, tbl, stack, ScreenGames, OutcomeBack, ScreenCollections)
	step(t, tbl, stack, ScreenCollections, OutcomeBack, ScreenPlatforms)
}

func TestToolsRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenSettings}, stack)
	tbl.transition(ScreenSettings, Outcome{Kind: OutcomeOpenTools}, stack)
	next, _ := tbl.transition(ScreenTools, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}

func TestCollectionsSettingsRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenSettings}, stack)
	tbl.transition(ScreenSettings, Outcome{Kind: OutcomeOpenCollectionsSettings}, stack)
	next, _ := tbl.transition(ScreenCollectionsSettings, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}

func TestSyncNowReturnsToSyncMenu(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeSyncNow, ScreenSyncNow)
	step(t, tbl, stack, ScreenSyncNow, OutcomeBack, ScreenSyncMenu)
	if stack.Len() != 1 || stack.Peek().Screen != ScreenPlatforms {
		t.Fatalf("stack len = %d", stack.Len())
	}
	step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
	if !isTransient(ScreenSyncNow) {
		t.Errorf("sync now is kept on the stack")
	}
}

func TestSignInSuccessClearsStack(t *testing.T) {
	for _, kind := range []OutcomeKind{OutcomeNeedsMapping, OutcomeNeedsRefresh, OutcomeReady} {
		for _, from := range []Screen{ScreenSignIn, ScreenPairing} {
			tbl, stack := newTable(), router.NewStack()
			reachSignIn(t, tbl, stack)
			if from == ScreenPairing {
				step(t, tbl, stack, ScreenSignIn, OutcomePair, ScreenPairing)
			}
			tbl.transition(from, Outcome{Kind: kind}, stack)
			if !stack.IsEmpty() {
				t.Errorf("%d + %s left stack len %d", from, kind, stack.Len())
			}
		}
	}
}

func TestRemovedSignInScreensAreGone(t *testing.T) {
	for _, s := range Screens() {
		if _, ok := newTable().routes[s]; !ok {
			t.Errorf("screen %d has no routes", s)
		}
	}
	if got, want := len(Screens()), int(ScreenMigrateSaves)+1; got != want {
		t.Errorf("screens = %d, want %d", got, want)
	}
}

func walkToSyncRun(t *testing.T, tbl *table, stack *router.Stack) {
	t.Helper()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeSyncNow, ScreenSyncNow)
	next, _ := tbl.transition(ScreenSyncNow, Outcome{Kind: OutcomeOpenRun, RunID: "r", FromSync: true}, stack)
	if next != ScreenSyncRun {
		t.Fatalf("sync now + open_run = %d", next)
	}
}

func TestSyncRunFollowUpReplacesList(t *testing.T) {
	for _, c := range []struct {
		kind OutcomeKind
		to   Screen
	}{{OutcomeResolve, ScreenResolveConflicts}, {OutcomePickChannel, ScreenChannelPicker}} {
		tbl, stack := newTable(), router.NewStack()
		walkToSyncRun(t, tbl, stack)
		step(t, tbl, stack, ScreenSyncRun, c.kind, c.to)
		step(t, tbl, stack, c.to, OutcomeBack, ScreenSyncMenu)
	}
}

func TestLineMigrateReplacesRun(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeSkipped, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeOpenHistory, ScreenSyncHistory)
	step(t, tbl, stack, ScreenSyncHistory, OutcomeOpenRun, ScreenSyncRun)
	step(t, tbl, stack, ScreenSyncRun, OutcomeOpenLine, ScreenSyncLine)
	step(t, tbl, stack, ScreenSyncLine, OutcomeOpenRun, ScreenSyncRun)
	step(t, tbl, stack, ScreenSyncRun, OutcomeBack, ScreenSyncHistory)
}

func TestLineMigrateFromGameOptions(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenPlatform, ScreenGames)
	step(t, tbl, stack, ScreenGames, OutcomeOpenGame, ScreenDetails)
	step(t, tbl, stack, ScreenDetails, OutcomeOptions, ScreenGameOptions)
	step(t, tbl, stack, ScreenGameOptions, OutcomeSyncStatus, ScreenSyncLine)
	step(t, tbl, stack, ScreenSyncLine, OutcomeOpenRun, ScreenSyncRun)
	step(t, tbl, stack, ScreenSyncRun, OutcomeBack, ScreenGameOptions)
}

func TestLineBackKeepsFromSync(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	walkToSyncRun(t, tbl, stack)
	step(t, tbl, stack, ScreenSyncRun, OutcomeOpenLine, ScreenSyncLine)
	in := stepIn(t, tbl, stack, ScreenSyncLine, OutcomeBack, ScreenSyncRun)
	if !in.FromSync || in.RunID != "r" {
		t.Fatalf("input = %+v", in)
	}
}

func walkToEntryMigrate(t *testing.T, tbl *table, stack *router.Stack) {
	t.Helper()
	step(t, tbl, stack, ScreenSplash, OutcomeReady, ScreenPlatforms)
	step(t, tbl, stack, ScreenPlatforms, OutcomeOpenSync, ScreenLegacyCheck)
	step(t, tbl, stack, ScreenLegacyCheck, OutcomeMigrate, ScreenMigrateSaves)
}

func TestEntryMigrateRunBackReachesSyncMenu(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	walkToEntryMigrate(t, tbl, stack)
	next, _ := tbl.transition(ScreenMigrateSaves, Outcome{Kind: OutcomeOpenRun, RunID: "r", FromSync: true}, stack)
	if next != ScreenSyncRun {
		t.Fatalf("migrate saves + open_run = %d", next)
	}
	step(t, tbl, stack, ScreenSyncRun, OutcomeBack, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
}

func TestEntryMigrateFollowUpsReachSyncMenu(t *testing.T) {
	for _, c := range []struct {
		kind OutcomeKind
		to   Screen
	}{{OutcomeResolve, ScreenResolveConflicts}, {OutcomePickChannel, ScreenChannelPicker}} {
		tbl, stack := newTable(), router.NewStack()
		walkToEntryMigrate(t, tbl, stack)
		step(t, tbl, stack, ScreenMigrateSaves, c.kind, c.to)
		step(t, tbl, stack, c.to, OutcomeBack, ScreenSyncMenu)
		step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)

		tbl, stack = newTable(), router.NewStack()
		walkToEntryMigrate(t, tbl, stack)
		step(t, tbl, stack, ScreenMigrateSaves, OutcomeOpenRun, ScreenSyncRun)
		step(t, tbl, stack, ScreenSyncRun, c.kind, c.to)
		step(t, tbl, stack, c.to, OutcomeBack, ScreenSyncMenu)
		step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
	}
}

func TestEntryMigrateNoRowsBackReachesSyncMenu(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	walkToEntryMigrate(t, tbl, stack)
	step(t, tbl, stack, ScreenMigrateSaves, OutcomeBack, ScreenSyncMenu)
	step(t, tbl, stack, ScreenSyncMenu, OutcomeBack, ScreenPlatforms)
}

func TestLineFollowUpDoesNotReturnToLine(t *testing.T) {
	for _, c := range []struct {
		kind OutcomeKind
		to   Screen
	}{{OutcomeResolve, ScreenResolveConflicts}, {OutcomePickChannel, ScreenChannelPicker}} {
		tbl, stack := newTable(), router.NewStack()
		walkToSyncRun(t, tbl, stack)
		step(t, tbl, stack, ScreenSyncRun, OutcomeOpenLine, ScreenSyncLine)
		step(t, tbl, stack, ScreenSyncLine, c.kind, c.to)
		next, _ := tbl.transition(c.to, Outcome{Kind: OutcomeBack}, stack)
		if next == ScreenSyncLine {
			t.Errorf("%s back returned to the stale line", c.kind)
		}
	}
}
