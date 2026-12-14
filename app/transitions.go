package main

import (
	"grout/cache"
	"grout/catalog"
	"grout/cfw"
	"grout/saves"
	"grout/settings"
	"grout/ui"
	"os"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/i18n"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
)

type transitionContext struct {
	state           *AppState
	stack           *router.Stack
	quitOnBack      bool
	showCollections bool
}

func buildTransitionFunc(state *AppState, quitOnBack bool, initialShowCollections bool) router.TransitionFunc {
	showCollections := initialShowCollections
	return func(from router.Screen, result any, stack *router.Stack) (router.Screen, any) {
		ctx := &transitionContext{
			state:           state,
			stack:           stack,
			quitOnBack:      quitOnBack,
			showCollections: showCollections,
		}
		defer func() { showCollections = ctx.showCollections }()

		switch from {
		case ScreenPlatformSelection:
			return transitionPlatformSelection(ctx, result)
		case ScreenGameList:
			return transitionGameList(ctx, result)
		case ScreenSearch:
			return transitionSearch(ctx, result)
		case ScreenGameDetails:
			return transitionGameDetails(ctx, result)
		case ScreenGameOptions:
			return transitionGameOptions(ctx, result)
		case ScreenGameQR:
			return popOrExit(stack)
		case ScreenCollectionList:
			return transitionCollectionList(ctx, result)
		case ScreenCollectionPlatformSelection:
			return transitionCollectionPlatformSelection(ctx, result)
		case ScreenSettings:
			return transitionSettings(ctx, result)
		case ScreenGeneralSettings:
			return transitionGeneralSettings(ctx, result)
		case ScreenCollectionsSettings:
			return transitionCollectionsSettings(ctx, result)
		case ScreenToolsSettings:
			return transitionToolsSettings(ctx, result)
		case ScreenAdvancedSettings:
			return transitionAdvancedSettings(ctx, result)
		case ScreenPlatformMapping:
			return transitionPlatformMapping(ctx, result)
		case ScreenInfo:
			return transitionInfo(ctx, result)
		case ScreenLogoutConfirmation:
			return transitionLogoutConfirmation(ctx, result)
		case ScreenRebuildCache:
			return transitionRebuildCache(ctx, result)
		case ScreenBIOSDownload:
			return popOrExit(stack)
		case ScreenArtworkSync:
			return popOrExit(stack)
		case ScreenMetadataSync:
			return popOrExit(stack)
		case ScreenUpdateCheck:
			return transitionUpdateCheck(ctx, result)
		case ScreenGameFilters:
			return transitionGameFilters(ctx, result)
		case ScreenSaveSync:
			return transitionSaveSync(ctx, result)
		case ScreenSaveConflict:
			return transitionSaveConflict(ctx, result)
		case ScreenSyncMenu:
			return transitionSyncMenu(ctx, result)
		case ScreenSyncedGames:
			return transitionSyncedGames(ctx, result)
		case ScreenSyncHistory:
			return popOrExit(stack)
		case ScreenSaveSyncSettings:
			return transitionSaveSyncSettings(ctx, result)
		case ScreenSaveMapping:
			return transitionSaveMapping(ctx, result)
		case ScreenServerAddress:
			return transitionServerAddress(ctx, result)
		case ScreenInputMapping:
			// The toolkit reads the mapping once at startup, so a new one only
			// takes effect on the next run. The screen has already said so.
			if r, ok := result.(ui.InputMappingOutput); ok && r.Saved {
				os.Exit(0)
			}
			return popOrExit(stack)
		}

		return router.ScreenExit, nil
	}
}

func transitionPlatformSelection(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.PlatformSelectionOutput)

	if len(r.ReorderedPlatforms) > 0 {
		savePlatformOrder(ctx.state, r.ReorderedPlatforms)
	}

	pushInput := ui.PlatformSelectionInput{
		Platforms:       &ctx.state.Platforms,
		QuitOnBack:      ctx.quitOnBack,
		ShowCollections: ctx.showCollections,
		ShowSaveSync:    ctx.state.Host.DeviceID != "",
	}

	switch r.Action {
	case ui.PlatformSelectionActionSelected:
		ctx.stack.Push(ScreenPlatformSelection, pushInput, r)
		return ScreenGameList, ui.GameListInput{
			Config:   ctx.state.Config,
			Host:     ctx.state.Host,
			Platform: r.SelectedPlatform,
		}

	case ui.PlatformSelectionActionCollections:
		ctx.stack.Push(ScreenPlatformSelection, pushInput, r)
		return ScreenCollectionList, ui.CollectionSelectionInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.PlatformSelectionActionSettings:
		ctx.stack.Push(ScreenPlatformSelection, pushInput, r)
		return ScreenSettings, ui.SettingsInput{
			Config: ctx.state.Config,
			CFW:    ctx.state.CFW,
			Host:   ctx.state.Host,
		}

	case ui.PlatformSelectionActionSaveSync:
		ctx.stack.Push(ScreenPlatformSelection, pushInput, r)
		return ScreenSyncMenu, ui.SyncMenuInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.PlatformSelectionActionQuit:
		return router.ScreenExit, nil
	}

	return router.ScreenExit, nil
}

func transitionSyncMenu(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SyncMenuOutput)

	pushInput := ui.SyncMenuInput{
		Config: ctx.state.Config,
		Host:   ctx.state.Host,
	}

	switch r.Action {
	case ui.SyncMenuActionSyncNow:
		ctx.stack.Push(ScreenSyncMenu, pushInput, r)
		return ScreenSaveSync, ui.SaveSyncInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.SyncMenuActionSyncedGames:
		ctx.stack.Push(ScreenSyncMenu, pushInput, r)
		return ScreenSyncedGames, ui.SyncedGamesInput{
			Config:    ctx.state.Config,
			Host:      ctx.state.Host,
			Platforms: &ctx.state.Platforms,
			DeviceID:  ctx.state.Host.DeviceID,
		}

	case ui.SyncMenuActionHistory:
		ctx.stack.Push(ScreenSyncMenu, pushInput, r)
		return ScreenSyncHistory, ui.SyncHistoryInput{
			DeviceID: ctx.state.Host.DeviceID,
		}

	case ui.SyncMenuActionBack:
		return popOrExit(ctx.stack)
	}

	return router.ScreenExit, nil
}

func transitionSaveMapping(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SaveMappingOutput)
	if r.Config != nil {
		ctx.state.Config = r.Config
		if r.Action == ui.SaveMappingActionSaved {
			settings.SaveConfig(r.Config)
			ui.ApplyRuntimeSettings(r.Config)
		}
	}
	return popOrExit(ctx.stack)
}

func transitionSyncedGames(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SyncedGamesOutput)
	if r.Config != nil {
		ctx.state.Config = r.Config
	}

	if r.Action == ui.SyncedGamesActionSyncNow {
		// Resume data is nil because SyncedGamesScreen doesn't track scroll position
		// externally: it manages its own navigation loops internally.
		ctx.stack.Push(ScreenSyncedGames, ui.SyncedGamesInput{
			Config:    ctx.state.Config,
			Host:      ctx.state.Host,
			Platforms: &ctx.state.Platforms,
			DeviceID:  ctx.state.Host.DeviceID,
		}, nil)
		syncInput := ui.SaveSyncInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}
		if r.NewSlotName != "" {
			syncInput.NewSlotName = r.NewSlotName
			syncInput.NewSlotRomID = r.NewSlotRomID
		}
		return ScreenSaveSync, syncInput
	}

	return popOrExit(ctx.stack)
}

func transitionSaveSyncSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SaveSyncSettingsOutput)
	needsSave := false

	if r.Host.DeviceID != "" && r.Host.DeviceID != ctx.state.Host.DeviceID {
		ctx.state.Host.DeviceID = r.Host.DeviceID
		needsSave = true
	}
	if r.Host.DeviceName != ctx.state.Host.DeviceName {
		ctx.state.Host.DeviceName = r.Host.DeviceName
		needsSave = true
	}
	// The screen saves its own config. It cannot be checked here: it was
	// handed the very config it edits, so there is nothing left to compare
	// against. Only the host, which travels by value, is settled here.
	if needsSave {
		if len(ctx.state.Config.Hosts) > 0 {
			ctx.state.Config.Hosts[0] = ctx.state.Host
		} else {
			ctx.state.Config.Hosts = []settings.Host{ctx.state.Host}
		}
		settings.SaveConfig(ctx.state.Config)
		ui.ApplyRuntimeSettings(ctx.state.Config)
	}

	if r.Action == ui.SaveSyncSettingsActionSaveMapping {
		ctx.stack.Push(ScreenSaveSyncSettings, buildSaveSyncSettingsInput(ctx.state), nil)
		return ScreenSaveMapping, ui.SaveMappingInput{
			Config: ctx.state.Config,
		}
	}

	return popOrExit(ctx.stack)
}

func transitionSaveSync(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SaveSyncOutput)
	if !r.NeedsConflictResolution {
		return popOrExit(ctx.stack)
	}

	// Build the conflict display list from ConflictIndices (in order) so it stays
	// aligned with the index map and shows exactly the conflicts the caller selected,
	// e.g. on an execution-time 409 loop-back, only the newly surfaced conflicts, not
	// ones the user already skipped.
	conflicts := make([]saves.SyncItem, 0, len(r.ConflictIndices))
	for ci := 0; ci < len(r.ConflictIndices); ci++ {
		if idx, ok := r.ConflictIndices[ci]; ok && idx < len(r.Items) {
			conflicts = append(conflicts, r.Items[idx])
		}
	}

	return ScreenSaveConflict, ui.SaveConflictInput{
		Items:           conflicts,
		AllItems:        r.Items,
		ConflictIndices: r.ConflictIndices,
		SessionID:       r.SessionID,
	}
}

func transitionSaveConflict(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SaveConflictOutput)

	if r.Action != ui.SaveConflictActionResolved {
		return popOrExit(ctx.stack)
	}

	for ci, resolved := range r.Items {
		if idx, ok := r.ConflictIndices[ci]; ok && idx < len(r.AllItems) {
			r.AllItems[idx] = resolved
		}
	}

	return ScreenSaveSync, ui.SaveSyncInput{
		Config:        ctx.state.Config,
		Host:          ctx.state.Host,
		ResolvedItems: r.AllItems,
		SessionID:     r.SessionID,
	}
}

func transitionGameList(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.GameListOutput)

	pushInput := ui.GameListInput{
		Config:       ctx.state.Config,
		Host:         ctx.state.Host,
		Platform:     r.Platform,
		Collection:   r.Collection,
		Games:        r.AllGames,
		HasBIOS:      r.HasBIOS,
		SearchFilter: r.SearchFilter,
		GameFilter:   r.GameFilter,
		LastApplied:  r.LastApplied,
	}

	switch r.Action {
	case ui.GameListActionSelected:
		if len(r.SelectedGames) > 1 {
			executeMultiDownloadUI(ctx.state, r)

			return ScreenGameList, ui.GameListInput{
				Config:               ctx.state.Config,
				Host:                 ctx.state.Host,
				Platform:             r.Platform,
				Collection:           r.Collection,
				Games:                r.AllGames,
				HasBIOS:              r.HasBIOS,
				SearchFilter:         r.SearchFilter,
				GameFilter:           r.GameFilter,
				LastApplied:          r.LastApplied,
				LastSelectedIndex:    r.LastSelectedIndex,
				LastSelectedPosition: r.LastSelectedPosition,
			}
		}

		ctx.stack.Push(ScreenGameList, pushInput, r)
		return ScreenGameDetails, ui.GameDetailsInput{
			Config:   ctx.state.Config,
			Host:     ctx.state.Host,
			Platform: r.Platform,
			Game:     r.SelectedGames[0],
		}

	case ui.GameListActionSearch:
		ctx.stack.Push(ScreenGameList, pushInput, r)
		return ScreenSearch, ui.SearchInput{
			InitialText: r.SearchFilter,
		}

	case ui.GameListActionClearSearch:
		return ScreenGameList, ui.GameListInput{
			Config:       ctx.state.Config,
			Host:         ctx.state.Host,
			Platform:     r.Platform,
			Collection:   r.Collection,
			Games:        r.AllGames,
			HasBIOS:      r.HasBIOS,
			SearchFilter: r.SearchFilter,
			GameFilter:   r.GameFilter,
			LastApplied:  r.LastApplied,
		}

	case ui.GameListActionFilters:
		ctx.stack.Push(ScreenGameList, pushInput, r)
		return ScreenGameFilters, ui.GameFiltersInput{
			Platform:                r.Platform,
			Collection:              r.Collection,
			CurrentFilters:          r.GameFilter,
			SearchQuery:             r.SearchFilter,
			HideDownloadedByDefault: catalog.HidesDownloaded(*ctx.state.Config, cache.GameFilter{}),
		}

	case ui.GameListActionBIOS:
		ctx.stack.Push(ScreenGameList, pushInput, r)
		return ScreenBIOSDownload, ui.BIOSDownloadInput{
			Config:   *ctx.state.Config,
			Host:     ctx.state.Host,
			Platform: r.Platform,
		}

	case ui.GameListActionBack:
		return popOrExit(ctx.stack)
	}

	return router.ScreenExit, nil
}

func transitionSearch(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SearchOutput)

	entry := ctx.stack.Pop()
	if entry == nil {
		return router.ScreenExit, nil
	}

	switch r.Action {
	case ui.SearchActionApply:
		if entry.Screen == ScreenGameList {
			prevInput := entry.Input.(ui.GameListInput)
			return ScreenGameList, ui.GameListInput{
				Config:       prevInput.Config,
				Host:         prevInput.Host,
				Platform:     prevInput.Platform,
				Collection:   prevInput.Collection,
				Games:        prevInput.Games,
				HasBIOS:      prevInput.HasBIOS,
				SearchFilter: r.Query,
				GameFilter:   prevInput.GameFilter,
				LastApplied:  ui.GameListAppliedSearch,
			}
		}
		if entry.Screen == ScreenCollectionList {
			prevInput := entry.Input.(ui.CollectionSelectionInput)
			return ScreenCollectionList, ui.CollectionSelectionInput{
				Config:       prevInput.Config,
				Host:         prevInput.Host,
				SearchFilter: r.Query,
			}
		}

	case ui.SearchActionCancel:
		if entry.Screen == ScreenGameList {
			prevInput := entry.Input.(ui.GameListInput)
			prevResume := entry.Resume.(ui.GameListOutput)
			return ScreenGameList, ui.GameListInput{
				Config:               prevInput.Config,
				Host:                 prevInput.Host,
				Platform:             prevInput.Platform,
				Collection:           prevInput.Collection,
				Games:                prevInput.Games,
				HasBIOS:              prevInput.HasBIOS,
				SearchFilter:         prevInput.SearchFilter,
				GameFilter:           prevInput.GameFilter,
				LastApplied:          prevInput.LastApplied,
				LastSelectedIndex:    prevResume.LastSelectedIndex,
				LastSelectedPosition: prevResume.LastSelectedPosition,
			}
		}
		if entry.Screen == ScreenCollectionList {
			prevInput := entry.Input.(ui.CollectionSelectionInput)
			prevResume := entry.Resume.(ui.CollectionSelectionOutput)
			return ScreenCollectionList, ui.CollectionSelectionInput{
				Config:               prevInput.Config,
				Host:                 prevInput.Host,
				SearchFilter:         prevInput.SearchFilter,
				LastSelectedIndex:    prevResume.LastSelectedIndex,
				LastSelectedPosition: prevResume.LastSelectedPosition,
			}
		}
	}

	return router.ScreenExit, nil
}

func transitionGameDetails(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.GameDetailsOutput)

	switch r.Action {
	case ui.GameDetailsActionDownload:
		executeDownloadUI(ctx.state, r, ctx.stack)

		return popOrExit(ctx.stack)

	case ui.GameDetailsActionOptions:
		ctx.stack.Push(ScreenGameDetails, ui.GameDetailsInput{
			Config:   ctx.state.Config,
			Host:     ctx.state.Host,
			Platform: r.Platform,
			Game:     r.Game,
		}, nil)
		return ScreenGameOptions, ui.GameOptionsInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
			Game:   r.Game,
		}

	case ui.GameDetailsActionBack:
		return popOrExit(ctx.stack)
	}

	return router.ScreenExit, nil
}

func transitionGameOptions(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.GameOptionsOutput)
	if r.Config != nil {
		ctx.state.Config = r.Config
	}

	if r.Action == ui.GameOptionsActionShowQR {
		ctx.stack.Push(ScreenGameOptions, ui.GameOptionsInput{
			Config:      ctx.state.Config,
			Host:        r.Host,
			Game:        r.Game,
			SlotNames:   r.SlotNames,
			SlotsLoaded: r.SlotsLoaded,
		}, nil)
		return ScreenGameQR, ui.GameQRInput{
			Host: r.Host,
			Game: r.Game,
		}
	}

	if r.Action == ui.GameOptionsActionSyncNow {
		ctx.stack.Push(ScreenGameOptions, ui.GameOptionsInput{
			Config: ctx.state.Config,
			Host:   r.Host,
			Game:   r.Game,
		}, nil)
		syncInput := ui.SaveSyncInput{
			Config: ctx.state.Config,
			Host:   r.Host,
		}
		if r.NewSlotName != "" {
			syncInput.NewSlotName = r.NewSlotName
			syncInput.NewSlotRomID = r.Game.ID
		}
		return ScreenSaveSync, syncInput
	}

	return popOrExit(ctx.stack)
}

func transitionCollectionList(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.CollectionSelectionOutput)

	pushInput := ui.CollectionSelectionInput{
		Config:       ctx.state.Config,
		Host:         ctx.state.Host,
		SearchFilter: r.SearchFilter,
	}

	switch r.Action {
	case ui.CollectionListActionSelected:
		ctx.stack.Push(ScreenCollectionList, pushInput, r)
		return ScreenCollectionPlatformSelection, ui.CollectionPlatformSelectionInput{
			Config:     ctx.state.Config,
			Host:       ctx.state.Host,
			Collection: r.SelectedCollection,
		}

	case ui.CollectionListActionSearch:
		ctx.stack.Push(ScreenCollectionList, pushInput, r)
		return ScreenSearch, ui.SearchInput{
			InitialText: r.SearchFilter,
		}

	case ui.CollectionListActionClearSearch:
		return ScreenCollectionList, ui.CollectionSelectionInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.CollectionListActionBack:
		return popOrExit(ctx.stack)
	}

	return router.ScreenExit, nil
}

func transitionCollectionPlatformSelection(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.CollectionPlatformSelectionOutput)

	switch r.Action {
	case ui.CollectionPlatformSelectionActionSelected:
		games := r.AllGames

		// In unified mode (ID=0), the platform selection screen was skipped,
		// so don't push it to the stack - back should go to collection list
		if r.SelectedPlatform.ID != 0 {
			ctx.stack.Push(ScreenCollectionPlatformSelection, ui.CollectionPlatformSelectionInput{
				Config:      ctx.state.Config,
				Host:        ctx.state.Host,
				Collection:  r.Collection,
				CachedGames: r.AllGames,
			}, r)
			games = filterGamesByPlatform(r.AllGames, r.SelectedPlatform.ID)
		}

		return ScreenGameList, ui.GameListInput{
			Config:     ctx.state.Config,
			Host:       ctx.state.Host,
			Platform:   r.SelectedPlatform,
			Collection: r.Collection,
			Games:      games,
		}

	case ui.CollectionPlatformSelectionActionBack:
		return popOrExit(ctx.stack)
	}

	return router.ScreenExit, nil
}

func transitionSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.SettingsOutput)

	if r.Config != nil {
		ctx.state.Config = r.Config
		settings.SaveConfig(ctx.state.Config)
		ui.ApplyRuntimeSettings(ctx.state.Config)
	}

	pushInput := ui.SettingsInput{Config: ctx.state.Config, CFW: ctx.state.CFW, Host: ctx.state.Host}

	switch r.Action {
	case ui.SettingsActionGeneral:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenGeneralSettings, ui.GeneralSettingsInput{Config: ctx.state.Config}

	case ui.SettingsActionCollections:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenCollectionsSettings, ui.CollectionsSettingsInput{Config: ctx.state.Config}

	case ui.SettingsActionTools:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenToolsSettings, ui.ToolsSettingsInput{Config: ctx.state.Config, Host: ctx.state.Host}

	case ui.SettingsActionAdvanced:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenAdvancedSettings, ui.AdvancedSettingsInput{Config: ctx.state.Config, Host: ctx.state.Host}

	case ui.SettingsActionPlatformMapping:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenPlatformMapping, ui.PlatformMappingInput{
			Host:             ctx.state.Host,
			ApiTimeout:       ctx.state.Config.ApiTimeout.Duration(),
			CFW:              ctx.state.CFW,
			RomDirectory:     cfw.GetRomDirectory(),
			ExistingMappings: ctx.state.Config.DirectoryMappings,
			PlatformsBinding: ctx.state.Config.PlatformsBinding,
		}

	case ui.SettingsActionInfo:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenInfo, buildInfoInput(ctx.state)

	case ui.SettingsActionCheckUpdate:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenUpdateCheck, ui.UpdateInput{
			CFW:            ctx.state.CFW,
			ReleaseChannel: ctx.state.Config.ReleaseChannel,
			Host:           &ctx.state.Host,
		}

	case ui.SettingsActionSaveSync:
		ctx.stack.Push(ScreenSettings, pushInput, r)
		return ScreenSaveSyncSettings, buildSaveSyncSettingsInput(ctx.state)

	case ui.SettingsActionSaved, ui.SettingsActionBack:
		ctx.showCollections = catalog.ShowCollections(*ctx.state.Config, ctx.state.Host)
		return popOrExitWithCollections(ctx.stack, ctx.showCollections, ctx.state.Host.DeviceID != "")
	}

	return router.ScreenExit, nil
}

func transitionGeneralSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.GeneralSettingsOutput)
	if r.Config != nil {
		ctx.state.Config = r.Config
	}
	return popOrExit(ctx.stack)
}

func transitionCollectionsSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.CollectionsSettingsOutput)
	if r.SyncNeeded {
		if cm := cache.GetCacheManager(); cm != nil {
			cm.ClearCollections()
			cm.SetMetadata(cache.MetaKeyCollectionsRefreshedAt, "")

			gaba.ProcessMessage(
				i18n.Localize(&goi18n.Message{ID: "collections_syncing", Other: "Syncing collections..."}, nil),
				gaba.ProcessMessageOptions{ShowThemeBackground: true},
				func() (any, error) {
					cm.SyncCollectionsOnly()
					return nil, nil
				},
			)
		}
		ctx.showCollections = true
	} else {
		ctx.showCollections = catalog.ShowCollections(*ctx.state.Config, ctx.state.Host)
	}
	return popOrExit(ctx.stack)
}

func transitionToolsSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.ToolsSettingsOutput)

	pushInput := ui.ToolsSettingsInput{Config: ctx.state.Config, Host: ctx.state.Host}

	switch r.Action {
	case ui.ToolsSettingsActionSyncLocalArtwork:
		ctx.stack.Push(ScreenToolsSettings, pushInput, r)
		return ScreenArtworkSync, ui.ArtworkSyncInput{
			Config:         *ctx.state.Config,
			Host:           ctx.state.Host,
			DownloadedOnly: true,
		}

	case ui.ToolsSettingsActionSyncMetadata:
		ctx.stack.Push(ScreenToolsSettings, pushInput, r)
		return ScreenMetadataSync, ui.MetadataSyncInput{
			Config: *ctx.state.Config,
			Host:   ctx.state.Host,
		}

	default:
		return popOrExit(ctx.stack)
	}
}

func transitionAdvancedSettings(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.AdvancedSettingsOutput)

	pushInput := ui.AdvancedSettingsInput{Config: ctx.state.Config, Host: ctx.state.Host}

	switch r.Action {
	case ui.AdvancedSettingsActionRebuildCache:
		ctx.stack.Push(ScreenAdvancedSettings, pushInput, r)
		return ScreenRebuildCache, ui.RebuildCacheInput{
			Host:   ctx.state.Host,
			Config: ctx.state.Config,
		}

	case ui.AdvancedSettingsActionSyncArtwork:
		ctx.stack.Push(ScreenAdvancedSettings, pushInput, r)
		return ScreenArtworkSync, ui.ArtworkSyncInput{
			Config: *ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.AdvancedSettingsActionServerAddress:
		ctx.stack.Push(ScreenAdvancedSettings, pushInput, r)
		return ScreenServerAddress, ui.ServerAddressInput{
			Config: ctx.state.Config,
			Host:   ctx.state.Host,
		}

	case ui.AdvancedSettingsActionInputMapping:
		ctx.stack.Push(ScreenAdvancedSettings, pushInput, r)
		return ScreenInputMapping, nil

	case ui.AdvancedSettingsActionResetInputMapping:
		// The toolkit reads the mapping once at startup, so the reset only
		// takes effect on the next run. The screen has already said so.
		os.Exit(0)
		return popOrExit(ctx.stack)

	default:
		if ctx.state.AutoUpdate != nil {
			ctx.state.AutoUpdate.Recheck(ctx.state.Config.ReleaseChannel)
		}
		return popOrExit(ctx.stack)
	}
}

func transitionServerAddress(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.ServerAddressOutput)

	if r.Action == ui.ServerAddressActionSaved {
		ctx.state.Host = r.Host
		ctx.state.Config.Hosts[0] = r.Host
		if err := settings.SaveConfig(ctx.state.Config); err != nil {
			ui.ApplyRuntimeSettings(ctx.state.Config)
			gaba.GetLogger().Error("Failed to save config after server address change", "error", err)
		}
	}

	return popOrExit(ctx.stack)
}

func transitionPlatformMapping(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.PlatformMappingOutput)
	if r.Action == ui.PlatformMappingActionSaved {
		handlePlatformMappingUpdateUI(ctx.state, r)
	}
	return popOrExit(ctx.stack)
}

// buildSaveSyncSettingsInput hands the screen which moments the firmware can
// sync at without grout, so the screen never asks the device itself.
func buildSaveSyncSettingsInput(state *AppState) ui.SaveSyncSettingsInput {
	return ui.SaveSyncSettingsInput{
		Config:    state.Config,
		Host:      state.Host,
		SyncHooks: cfw.ActiveFirmware().SyncHooks(),
	}
}

func buildInfoInput(state *AppState) ui.InfoInput {
	var rommVersion string
	if v, ok := state.RommVersion.Load().(string); ok {
		rommVersion = v
	}
	return ui.InfoInput{
		Host:        state.Host,
		CFW:         state.CFW,
		RommVersion: rommVersion,
	}
}

func transitionInfo(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.InfoOutput)
	if r.Action == ui.InfoActionLogout {
		ctx.stack.Push(ScreenInfo, buildInfoInput(ctx.state), nil)
		return ScreenLogoutConfirmation, nil
	}
	return popOrExit(ctx.stack)
}

func transitionLogoutConfirmation(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.LogoutConfirmationOutput)
	if r.Action == ui.LogoutConfirmationActionConfirm {
		handleLogout(ctx.state)
		ctx.stack.Clear()
		return ScreenPlatformSelection, ui.PlatformSelectionInput{
			Platforms:       &ctx.state.Platforms,
			QuitOnBack:      ctx.quitOnBack,
			ShowCollections: catalog.ShowCollections(*ctx.state.Config, ctx.state.Host),
			ShowSaveSync:    ctx.state.Host.DeviceID != "",
		}
	}
	return popOrExit(ctx.stack)
}

func transitionRebuildCache(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.RebuildCacheOutput)
	if len(r.UpdatedPlatforms) > 0 {
		ctx.state.Platforms = r.UpdatedPlatforms
	}
	return popOrExit(ctx.stack)
}

func transitionUpdateCheck(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.UpdateOutput)
	if r.UpdatePerformed {
		os.Exit(0)
	}
	return popOrExit(ctx.stack)
}

func transitionGameFilters(ctx *transitionContext, result any) (router.Screen, any) {
	r := result.(ui.GameFiltersOutput)

	entry := ctx.stack.Pop()
	if entry == nil {
		return router.ScreenExit, nil
	}

	prevInput := entry.Input.(ui.GameListInput)

	switch r.Action {
	case ui.GameFiltersActionApply:
		return ScreenGameList, ui.GameListInput{
			Config:       prevInput.Config,
			Host:         prevInput.Host,
			Platform:     r.Platform,
			Collection:   prevInput.Collection,
			Games:        prevInput.Games,
			HasBIOS:      prevInput.HasBIOS,
			SearchFilter: prevInput.SearchFilter,
			GameFilter:   r.Filters,
			LastApplied:  ui.GameListAppliedFilters,
		}

	case ui.GameFiltersActionCancel:
		prevInput.GameFilter = cache.GameFilter{}
		if prevInput.SearchFilter != "" {
			prevInput.LastApplied = ui.GameListAppliedSearch
		} else {
			prevInput.LastApplied = ui.GameListAppliedNone
		}
		if entry.Resume != nil {
			prevResume := entry.Resume.(ui.GameListOutput)
			prevInput.LastSelectedIndex = prevResume.LastSelectedIndex
			prevInput.LastSelectedPosition = prevResume.LastSelectedPosition
		}
		return entry.Screen, prevInput
	}

	return popOrExit(ctx.stack)
}

func popOrExitWithCollections(stack *router.Stack, showCollections bool, showSaveSync ...bool) (router.Screen, any) {
	screen, input := popOrExit(stack)
	if psInput, ok := input.(ui.PlatformSelectionInput); ok {
		psInput.ShowCollections = showCollections
		if len(showSaveSync) > 0 {
			psInput.ShowSaveSync = showSaveSync[0]
		}
		return screen, psInput
	}
	return screen, input
}

func popOrExit(stack *router.Stack) (router.Screen, any) {
	entry := stack.Pop()
	if entry == nil {
		return router.ScreenExit, nil
	}

	switch input := entry.Input.(type) {
	case ui.PlatformSelectionInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.PlatformSelectionOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastSelectedPosition = output.LastSelectedPosition
		}
		return entry.Screen, input

	case ui.GameListInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.GameListOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastSelectedPosition = output.LastSelectedPosition
		}
		return entry.Screen, input

	case ui.CollectionSelectionInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.CollectionSelectionOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastSelectedPosition = output.LastSelectedPosition
		}
		return entry.Screen, input

	case ui.CollectionPlatformSelectionInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.CollectionPlatformSelectionOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastSelectedPosition = output.LastSelectedPosition
		}
		return entry.Screen, input

	case ui.SettingsInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.SettingsOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastVisibleStartIndex = output.LastVisibleStartIndex
		}
		return entry.Screen, input

	case ui.AdvancedSettingsInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.AdvancedSettingsOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastVisibleStartIndex = output.LastVisibleStartIndex
		}
		return entry.Screen, input

	case ui.SyncMenuInput:
		if entry.Resume != nil {
			output := entry.Resume.(ui.SyncMenuOutput)
			input.LastSelectedIndex = output.LastSelectedIndex
			input.LastVisibleStartIndex = output.LastVisibleStartIndex
		}
		return entry.Screen, input

	default:
		return entry.Screen, entry.Input
	}
}
