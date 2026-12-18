package ui

import (
	"log/slog"

	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
)

type route struct {
	next     Screen
	clear    bool
	fallback Screen
	replace  bool
	beneath  Screen
}

func routes() map[Screen]map[OutcomeKind]route {
	exit := route{next: router.ScreenExit}
	back := route{next: screenBack}
	to := func(s Screen) route { return route{next: s} }
	platforms := route{next: ScreenPlatforms, clear: true}
	splash := route{next: ScreenSplash, clear: true}
	mapping := route{next: ScreenMapping, clear: true}
	refreshing := route{next: ScreenRefreshing, clear: true}
	syncRun := map[OutcomeKind]route{
		OutcomeBack:        to(ScreenSyncMenu),
		OutcomeOpenRun:     to(ScreenSyncRun),
		OutcomeResolve:     to(ScreenResolveConflicts),
		OutcomePickChannel: to(ScreenChannelPicker),
		OutcomeSignedOut:   splash,
	}
	return map[Screen]map[OutcomeKind]route{
		ScreenSplash: {
			OutcomeNoServer:          to(ScreenLanguage),
			OutcomeSignedOut:         to(ScreenSignIn),
			OutcomeUnreachable:       to(ScreenUnreachable),
			OutcomeTooOld:            to(ScreenTooOld),
			OutcomeNeedsRegistration: to(ScreenSignIn),
			OutcomeReady:             platforms,
			OutcomeNeedsRefresh:      to(ScreenRefreshing),
			OutcomeNeedsMapping:      to(ScreenMapping),
			OutcomeCancelled:         exit,
			OutcomeQuit:              exit,
		},
		ScreenLanguage: {
			OutcomeApplied: to(ScreenServerForm),
			OutcomeQuit:    exit,
		},
		ScreenServerForm: {
			OutcomeSaved:     to(ScreenSignIn),
			OutcomeRetry:     splash,
			OutcomeCancelled: back,
			OutcomeQuit:      exit,
		},
		ScreenSignIn: {
			OutcomePair:         to(ScreenPairing),
			OutcomeNeedsMapping: mapping,
			OutcomeNeedsRefresh: refreshing,
			OutcomeReady:        platforms,
			OutcomeCancelled:    {next: screenBack, fallback: ScreenServerForm},
			OutcomeQuit:         exit,
		},
		ScreenPairing: {
			OutcomeNeedsMapping: mapping,
			OutcomeNeedsRefresh: refreshing,
			OutcomeReady:        platforms,
			OutcomeFailed:       to(ScreenSignIn),
			OutcomeCancelled:    to(ScreenSignIn),
			OutcomeQuit:         exit,
		},
		ScreenUnreachable: {
			OutcomeRetry:        {next: ScreenSplash, clear: true},
			OutcomeChangeServer: to(ScreenServerForm),
			OutcomeQuit:         exit,
		},
		ScreenTooOld: {
			OutcomeQuit: exit,
		},
		ScreenRefreshing: {
			OutcomeRefreshed: platforms,
			OutcomeFailed:    to(ScreenUnreachable),
			OutcomeCancelled: exit,
			OutcomeQuit:      exit,
		},
		ScreenPlatforms: {
			OutcomeOpenPlatform:    to(ScreenGames),
			OutcomeOpenCollections: to(ScreenCollections),
			OutcomeRetry:           to(ScreenPlatforms),
			OutcomeOpenSettings:    to(ScreenSettings),
			OutcomeOpenSync:        to(ScreenLegacyCheck),
			OutcomeQuit:            exit,
		},
		ScreenLegacyCheck: {
			OutcomeSkipped:   to(ScreenSyncMenu),
			OutcomeMigrate:   {next: ScreenMigrateSaves, beneath: ScreenSyncMenu},
			OutcomeSignedOut: splash,
		},
		ScreenSyncMenu: {
			OutcomeMigrate:     to(ScreenMigrateSaves),
			OutcomeSyncNow:     to(ScreenSyncNow),
			OutcomeOpenHistory: to(ScreenSyncHistory),
			OutcomeBack:        back,
		},
		ScreenSyncNow:      syncRun,
		ScreenMigrateSaves: syncRun,
		ScreenResolveConflicts: {
			OutcomeOpenRun:   to(ScreenSyncRun),
			OutcomeBack:      back,
			OutcomeSignedOut: splash,
		},
		ScreenChannelPicker: {
			OutcomeBack:      back,
			OutcomeSignedOut: splash,
		},
		ScreenSyncHistory: {
			OutcomeOpenRun:   to(ScreenSyncRun),
			OutcomeBack:      back,
			OutcomeSignedOut: splash,
		},
		ScreenSyncRun: {
			OutcomeOpenLine:    to(ScreenSyncLine),
			OutcomeResolve:     {next: ScreenResolveConflicts, replace: true},
			OutcomePickChannel: {next: ScreenChannelPicker, replace: true},
			OutcomeBack:        back,
			OutcomeSignedOut:   splash,
		},
		ScreenSyncLine: {
			OutcomeOpenRun:     {next: ScreenSyncRun, replace: true},
			OutcomeResolve:     {next: ScreenResolveConflicts, replace: true},
			OutcomePickChannel: {next: ScreenChannelPicker, replace: true},
			OutcomeBack:        back,
			OutcomeSignedOut:   splash,
		},
		ScreenSaveTimeline: {
			OutcomeOpenSnapshot: to(ScreenSnapshotDetail),
			OutcomeBack:         back,
			OutcomeSignedOut:    splash,
		},
		ScreenSnapshotDetail: {
			OutcomeBack: back,
		},
		ScreenSignOutConfirm: {
			OutcomeConfirmed: {next: ScreenSignIn, clear: true},
			OutcomeCancelled: back,
		},
		ScreenSettings: {
			OutcomeOpenGeneral:             to(ScreenGeneralSettings),
			OutcomeOpenCollectionsSettings: to(ScreenCollectionsSettings),
			OutcomeOpenSaveSync:            to(ScreenSaveSyncSettings),
			OutcomeOpenMappings:            to(ScreenMapping),
			OutcomeOpenTools:               to(ScreenTools),
			OutcomeOpenAdvanced:            to(ScreenAdvanced),
			OutcomeOpenInfo:                to(ScreenInfo),
			OutcomeBack:                    back,
		},
		ScreenGeneralSettings:     {OutcomeBack: back},
		ScreenCollectionsSettings: {OutcomeBack: back, OutcomeSignedOut: splash},
		ScreenSaveSyncSettings:    {OutcomeBack: back, OutcomeSignedOut: splash},
		ScreenTools:               {OutcomeBack: back, OutcomeSignedOut: splash},
		ScreenAdvanced:            {OutcomeBack: back, OutcomeExit: exit, OutcomeSignedOut: splash},
		ScreenInfo: {
			OutcomeSignOut: to(ScreenSignOutConfirm),
			OutcomeBack:    back,
		},
		ScreenCollections: {
			OutcomeOpenCollection: to(ScreenCollectionPlatforms),
			OutcomeOpenPlatform:   to(ScreenGames),
			OutcomeBack:           back,
		},
		ScreenCollectionPlatforms: {
			OutcomeOpenPlatform: to(ScreenGames),
			OutcomeBack:         back,
		},
		ScreenGames: {
			OutcomeOpenGame:  to(ScreenDetails),
			OutcomeSearch:    to(ScreenSearch),
			OutcomeFilters:   to(ScreenFilters),
			OutcomeRetry:     to(ScreenGames),
			OutcomeBios:      to(ScreenBios),
			OutcomeSignedOut: splash,
			OutcomeBack:      back,
		},
		ScreenSearch: {
			OutcomeApplied:   to(ScreenGames),
			OutcomeCancelled: to(ScreenGames),
		},
		ScreenFilters: {
			OutcomeApplied:   to(ScreenGames),
			OutcomeCancelled: to(ScreenGames),
		},
		ScreenDetails: {
			OutcomeBack:      to(ScreenGames),
			OutcomeOptions:   to(ScreenGameOptions),
			OutcomeSignedOut: splash,
		},
		ScreenGameOptions: {
			OutcomeShowQR:       to(ScreenGameQR),
			OutcomeSyncStatus:   to(ScreenSyncLine),
			OutcomeOpenTimeline: to(ScreenSaveTimeline),
			OutcomeBack:         to(ScreenDetails),
			OutcomeSignedOut:    splash,
		},
		ScreenGameQR: {
			OutcomeBack: to(ScreenGameOptions),
		},
		ScreenBios: {
			OutcomeBack:      to(ScreenGames),
			OutcomeSignedOut: splash,
		},
		ScreenMapping: {
			OutcomeSaved:     {next: ScreenRefreshing, clear: true},
			OutcomeSkipped:   platforms,
			OutcomeQuit:      exit,
			OutcomeBack:      back,
			OutcomeSignedOut: splash,
		},
	}
}

func isTransient(s Screen) bool {
	switch s {
	case ScreenSplash, ScreenPairing, ScreenSignOutConfirm, ScreenRefreshing, ScreenMapping, ScreenSyncNow, ScreenResolveConflicts, ScreenChannelPicker, ScreenLegacyCheck, ScreenMigrateSaves:
		return true
	}
	return false
}

type table struct {
	routes  map[Screen]map[OutcomeKind]route
	unknown func(from Screen, kind OutcomeKind)
	last    map[Screen]any
}

func newTable() *table {
	return &table{routes: routes(), last: map[Screen]any{}}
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
		if entry == nil && r.fallback != 0 {
			stack.Clear()
			t.last[r.fallback] = outcome
			return r.fallback, outcome
		}
		if entry == nil {
			return router.ScreenExit, nil
		}
		t.last[entry.Screen] = entry.Input
		return entry.Screen, entry.Input
	}
	var next any = outcome
	switch {
	case r.clear:
		stack.Clear()
	case r.next == from:
	case r.replace:
		if top := stack.Peek(); top != nil && top.Screen == r.next {
			stack.Pop()
		}
	default:
		if !popTo(stack, r.next) && !isTransient(from) {
			stack.Push(from, t.last[from], nil)
		}
	}
	if r.beneath != 0 {
		stack.Push(r.beneath, t.last[r.beneath], nil)
	}
	t.last[r.next] = next
	return r.next, next
}

func popTo(stack *router.Stack, screen Screen) bool {
	var popped []router.StackEntry
	for entry := stack.Pop(); entry != nil; entry = stack.Pop() {
		if entry.Screen == screen {
			return true
		}
		popped = append(popped, *entry)
	}
	for i := len(popped) - 1; i >= 0; i-- {
		stack.Push(popped[i].Screen, popped[i].Input, popped[i].Resume)
	}
	return false
}

func (t *table) reportUnknown(from Screen, kind OutcomeKind) (Screen, any) {
	slog.Error("unrouted ui outcome", "screen", int(from), "outcome", string(kind))
	if t.unknown != nil {
		t.unknown(from, kind)
	}
	return router.ScreenExit, nil
}
