package ui

import (
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync/engine"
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
	ScreenPlatforms
	ScreenSignOutConfirm
	ScreenRefreshing
	ScreenCollections
	ScreenCollectionPlatforms
	ScreenGames
	ScreenSearch
	ScreenFilters
	ScreenDetails
	ScreenMapping
	ScreenGameOptions
	ScreenGameQR
	ScreenBios
	ScreenSettings
	ScreenGeneralSettings
	ScreenCollectionsSettings
	ScreenTools
	ScreenAdvanced
	ScreenInfo
	ScreenSyncMenu
	ScreenSyncNow
	ScreenResolveConflicts
	ScreenChannelPicker
	ScreenSyncHistory
	ScreenSyncRun
	ScreenSyncLine
	ScreenSaveTimeline
	ScreenSnapshotDetail
	ScreenSaveSyncSettings
)

const screenBack Screen = -2

func Screens() []Screen {
	return []Screen{
		ScreenSplash, ScreenServerForm, ScreenSignIn, ScreenPairing, ScreenCodeEntry,
		ScreenRegistering, ScreenRegisterFailed, ScreenUnreachable, ScreenTooOld,
		ScreenPlatforms, ScreenSignOutConfirm, ScreenRefreshing, ScreenCollections,
		ScreenCollectionPlatforms, ScreenGames, ScreenSearch, ScreenFilters, ScreenDetails,
		ScreenMapping, ScreenGameOptions, ScreenGameQR, ScreenBios,
		ScreenSettings, ScreenGeneralSettings, ScreenCollectionsSettings, ScreenTools, ScreenAdvanced, ScreenInfo,
		ScreenSyncMenu, ScreenSyncNow, ScreenResolveConflicts, ScreenChannelPicker,
		ScreenSyncHistory, ScreenSyncRun, ScreenSyncLine, ScreenSaveTimeline, ScreenSnapshotDetail,
		ScreenSaveSyncSettings,
	}
}

type OutcomeKind string

const (
	OutcomeNoServer                OutcomeKind = "no_server"
	OutcomeSignedOut               OutcomeKind = "signed_out"
	OutcomeUnreachable             OutcomeKind = "unreachable"
	OutcomeTooOld                  OutcomeKind = "too_old"
	OutcomeReady                   OutcomeKind = "ready"
	OutcomeSaved                   OutcomeKind = "saved"
	OutcomeCancelled               OutcomeKind = "cancelled"
	OutcomePair                    OutcomeKind = "pair"
	OutcomeCode                    OutcomeKind = "code"
	OutcomeChangeServer            OutcomeKind = "change_server"
	OutcomeSignedIn                OutcomeKind = "signed_in"
	OutcomeNeedsRegistration       OutcomeKind = "needs_registration"
	OutcomeFailed                  OutcomeKind = "failed"
	OutcomeRegistered              OutcomeKind = "registered"
	OutcomeRetry                   OutcomeKind = "retry"
	OutcomeQuit                    OutcomeKind = "quit"
	OutcomeSignOut                 OutcomeKind = "sign_out"
	OutcomeConfirmed               OutcomeKind = "confirmed"
	OutcomeNeedsRefresh            OutcomeKind = "needs_refresh"
	OutcomeRefreshed               OutcomeKind = "refreshed"
	OutcomeOpenPlatform            OutcomeKind = "open_platform"
	OutcomeOpenCollections         OutcomeKind = "open_collections"
	OutcomeOpenCollection          OutcomeKind = "open_collection"
	OutcomeOpenGame                OutcomeKind = "open_game"
	OutcomeSearch                  OutcomeKind = "search"
	OutcomeFilters                 OutcomeKind = "filters"
	OutcomeApplied                 OutcomeKind = "applied"
	OutcomeBack                    OutcomeKind = "back"
	OutcomeNeedsMapping            OutcomeKind = "needs_mapping"
	OutcomeSkipped                 OutcomeKind = "skipped"
	OutcomeOptions                 OutcomeKind = "options"
	OutcomeBios                    OutcomeKind = "bios"
	OutcomeShowQR                  OutcomeKind = "show_qr"
	OutcomeOpenSettings            OutcomeKind = "open_settings"
	OutcomeOpenGeneral             OutcomeKind = "open_general"
	OutcomeOpenCollectionsSettings OutcomeKind = "open_collections_settings"
	OutcomeOpenMappings            OutcomeKind = "open_mappings"
	OutcomeOpenTools               OutcomeKind = "open_tools"
	OutcomeOpenAdvanced            OutcomeKind = "open_advanced"
	OutcomeOpenInfo                OutcomeKind = "open_info"
	OutcomeExit                    OutcomeKind = "exit"
	OutcomeOpenSync                OutcomeKind = "open_sync"
	OutcomeSyncNow                 OutcomeKind = "sync_now"
	OutcomeOpenHistory             OutcomeKind = "open_history"
	OutcomeResolve                 OutcomeKind = "resolve"
	OutcomePickChannel             OutcomeKind = "pick_channel"
	OutcomeOpenRun                 OutcomeKind = "open_run"
	OutcomeOpenLine                OutcomeKind = "open_line"
	OutcomeSyncStatus              OutcomeKind = "sync_status"
	OutcomeOpenTimeline            OutcomeKind = "open_timeline"
	OutcomeOpenSnapshot            OutcomeKind = "open_snapshot"
	OutcomeOpenSaveSync            OutcomeKind = "open_save_sync"
)

type Outcome struct {
	Kind       OutcomeKind
	Startup    grout.Startup
	Err        error
	DeviceName string
	Query      library.Query
	GameID     int
	Title      string
	Unified    bool
	RunID      string
	Line       *engine.Line
	GameIDs    []int
	Snapshot   *grout.TimelineSnapshot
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

func launchOutcome(state grout.StartupState, ready, mapped bool) OutcomeKind {
	kind := outcomeForStartup(state)
	switch {
	case kind != OutcomeReady:
		return kind
	case !mapped:
		return OutcomeNeedsMapping
	case !ready:
		return OutcomeNeedsRefresh
	}
	return OutcomeReady
}
