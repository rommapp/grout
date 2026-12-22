package ui

import (
	"context"
	"errors"
	"os"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/i18n"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/resources"
)

type screens struct {
	ctx                       context.Context
	g                         *grout.Grout
	refreshIcon               *gaba.DynamicStatusBarIcon
	background                backgroundRefresh
	covers                    coverFetch
	platformsCursor           listCursor
	settingsCursor            listCursor
	syncMenuCursor            menuCursor
	historyCursor             keyedCursor
	runCursor                 keyedCursor
	timeline                  *timelineView
	collections               collectionsView
	collectionPlatformsCursor listCursor
	gamesPosition             int
	menu                      menuKey
	kidMode                   atomic.Bool
	legacy                    []engine.LegacyGame
}

func Run(ctx context.Context, g *grout.Grout) error {
	if err := initI18n(); err != nil {
		return err
	}
	if err := setLanguage(g.Settings().Language); err != nil {
		gaba.GetLogger().Error("unable to apply the language", "language", g.Settings().Language, "error", err)
	}
	mapping := setupInputMapping(g, g.Firmware())
	gaba.Init(gabaOptions(g.Firmware(), g.Settings().SwapFaceButtons))
	defer gaba.Close()
	s := &screens{ctx: ctx, g: g, refreshIcon: gaba.NewDynamicStatusBarIcon(""), menu: menuKeyFor(mapping)}
	s.kidMode.Store(g.Settings().KidMode)
	s.registerKidModeUnlock()
	r := router.New().OnTransition(newTable().transition)
	for screen, fn := range s.funcs() {
		r.Register(screen, fn)
	}
	return r.Run(ScreenSplash, Outcome{})
}

func (s *screens) funcs() map[Screen]router.ScreenFunc {
	return map[Screen]router.ScreenFunc{
		ScreenSplash:              s.splash,
		ScreenLanguage:            s.language,
		ScreenServerForm:          s.serverForm,
		ScreenSignIn:              s.signIn,
		ScreenPairing:             s.pairing,
		ScreenUnreachable:         s.unreachable,
		ScreenTooOld:              s.tooOld,
		ScreenPlatforms:           s.platforms,
		ScreenSignOutConfirm:      s.signOutConfirm,
		ScreenRefreshing:          s.refreshing,
		ScreenCollections:         s.collectionList,
		ScreenCollectionPlatforms: s.collectionPlatforms,
		ScreenGames:               s.games,
		ScreenSearch:              s.search,
		ScreenFilters:             s.filters,
		ScreenDetails:             s.details,
		ScreenMapping:             s.mapping,
		ScreenGameOptions:         s.gameOptions,
		ScreenGameQR:              s.gameQR,
		ScreenBios:                s.bios,
		ScreenSettings:            s.settings,
		ScreenGeneralSettings:     s.generalSettings,
		ScreenCollectionsSettings: s.collectionsSettings,
		ScreenTools:               s.tools,
		ScreenAdvanced:            s.advanced,
		ScreenInfo:                s.info,
		ScreenSyncMenu:            s.syncMenu,
		ScreenSyncNow:             s.syncNow,
		ScreenResolveConflicts:    s.resolveConflicts,
		ScreenChannelPicker:       s.channelPicker,
		ScreenSyncHistory:         s.syncHistoryList,
		ScreenSyncRun:             s.syncRun,
		ScreenSyncLine:            s.syncLine,
		ScreenSaveTimeline:        s.saveTimelineList,
		ScreenSnapshotDetail:      s.snapshotDetail,
		ScreenSaveSyncSettings:    s.saveSyncSettings,
		ScreenLegacyCheck:         s.legacyCheck,
		ScreenMigrateSaves:        s.migrateSaves,
	}
}

func initI18n() error {
	files, err := resources.GetLocaleMessageFiles()
	if err != nil {
		return err
	}
	return i18n.InitI18NFromBytes(files)
}

func setupInputMapping(g *grout.Grout, fw *firmware.Firmware) []byte {
	if g.HasInputMapping() {
		path := g.InputMappingPath()
		os.Setenv("INPUT_MAPPING_PATH", path)
		local, err := os.ReadFile(path)
		if err != nil {
			gaba.GetLogger().Error("unable to read the local input mapping", "error", err)
		}
		return local
	}
	mapping, err := fw.InputMapping()
	if err != nil {
		gaba.GetLogger().Error("unable to read the input mapping", "error", err)
		return nil
	}
	if mapping != nil {
		gaba.SetInputMappingBytes(mapping)
	}
	return mapping
}

func (s *screens) hostURL() string {
	cfg := s.g.Settings()
	if len(cfg.Hosts) == 0 {
		return ""
	}
	return cfg.Hosts[0].URL()
}

func (s *screens) deviceName(o Outcome) string {
	if o.DeviceName != "" {
		return o.DeviceName
	}
	return s.g.DefaultDeviceName()
}

func (s *screens) stopped() bool {
	return s.ctx.Err() != nil
}

type processed[T any] struct {
	value     T
	err       error
	done      bool
	cancelled bool
}

func process[T any](ctx context.Context, message string, opts gaba.ProcessMessageOptions, call func(context.Context) (T, error)) processed[T] {
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	var res processed[T]
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		res.value, res.err = call(child)
	}()
	done, err := gaba.ProcessMessage(message, processOptions(opts), func() (bool, error) {
		<-finished
		return true, nil
	})
	cancel()
	<-finished
	res.done = done
	res.cancelled = errors.Is(err, gaba.ErrCancelled)
	return res
}

func processOptions(opts gaba.ProcessMessageOptions) gaba.ProcessMessageOptions {
	if opts.CancelButton != icons.VirtualButtonUnassigned {
		opts.FooterHelpItems = []gaba.FooterHelpItem{footerCancel()}
	}
	return opts
}

func (s *screens) cancelledCall(err error) bool {
	return grout.CodeOf(err) == grout.CodeCancelled && !s.stopped()
}

func showMessage(message string) {
	_, _ = gaba.ConfirmationMessage(message, []gaba.FooterHelpItem{footerContinue()}, gaba.MessageOptions{})
}

func footerItem(button, id, fallback string) gaba.FooterHelpItem {
	return gaba.FooterHelpItem{ButtonName: button, HelpText: localize(id, fallback)}
}

func footerContinue() gaba.FooterHelpItem { return footerItem("A", "button_continue", "Continue") }
func footerSelect() gaba.FooterHelpItem   { return footerItem("A", "button_select", "Select") }
func footerBack() gaba.FooterHelpItem     { return footerItem("B", "button_back", "Back") }
func footerCancel() gaba.FooterHelpItem   { return footerItem("B", "button_cancel", "Cancel") }

func footerCycle() gaba.FooterHelpItem {
	return footerItem(icons.LeftRight, "button_cycle", "Cycle")
}
