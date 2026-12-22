package ui

import (
	"errors"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

type settingKey string

const (
	settingKeyBoxArt            settingKey = "box_art"
	settingKeyFileTags          settingKey = "file_tags"
	settingKeyDownloadedGames   settingKey = "downloaded_games"
	settingKeyArchivedDownloads settingKey = "archived_downloads"
	settingKeyDownloadArt       settingKey = "download_art"
	settingKeyArtKind           settingKey = "art_kind"
	settingKeyScreenshotPreview settingKey = "screenshot_preview"
	settingKeySplashArt         settingKey = "splash_art"
	settingKeyThumbnail         settingKey = "thumbnail"
	settingKeyMarquee           settingKey = "marquee"
	settingKeyVideo             settingKey = "video"
	settingKeyBezel             settingKey = "bezel"
	settingKeyManual            settingKey = "manual"
	settingKeyBoxBack           settingKey = "box_back"
	settingKeyFanArt            settingKey = "fan_art"
	settingKeyGamelistRegion    settingKey = "gamelist_region"
	settingKeySwapFaceButtons   settingKey = "swap_face_buttons"
	settingKeyLanguage          settingKey = "language"

	settingKeyCollections        settingKey = "collections"
	settingKeySmartCollections   settingKey = "smart_collections"
	settingKeyVirtualCollections settingKey = "virtual_collections"
	settingKeyCollectionView     settingKey = "collection_view"

	settingKeyDownloadMissingArt settingKey = "download_missing_art"
	settingKeyUpdateMetadata     settingKey = "update_metadata"
	settingKeyKidMode            settingKey = "kid_mode"

	settingKeyPreloadArtwork    settingKey = "preload_artwork"
	settingKeyRebuildCache      settingKey = "rebuild_cache"
	settingKeyDownloadTimeout   settingKey = "download_timeout"
	settingKeyAPITimeout        settingKey = "api_timeout"
	settingKeyServerAddress     settingKey = "server_address"
	settingKeyLogLevel          settingKey = "log_level"
	settingKeyInputMapping      settingKey = "input_mapping"
	settingKeyRomStorage        settingKey = "rom_storage"
	settingKeyResetInputMapping settingKey = "reset_input_mapping"

	settingKeyDeviceName  settingKey = "device_name"
	settingKeySaveBackups settingKey = "save_backups"
)

type settingRow struct {
	key     settingKey
	label   string
	options []gaba.Option
	get     func(config.Config) any
	set     func(*grout.SettingsPatch, any)
	def     any
	visible *atomic.Bool
}

func (r settingRow) leadsSomewhere() bool { return r.options == nil }

type settingsDraft map[settingKey]int

type tableCursor struct {
	selected, start int
}

type settingsTable struct {
	title      string
	footer     []gaba.FooterHelpItem
	rows       []settingRow
	beforeSave func(grout.SettingsPatch)
}

type tableAction int

const (
	tableBack tableAction = iota
	tableSaved
	tableOpen
)

type tableResult struct {
	action        tableAction
	key           settingKey
	draft         settingsDraft
	cursor        tableCursor
	patch         grout.SettingsPatch
	before, after config.Config
}

var drawTable = gaba.OptionsList

var updateSettings = (*grout.Grout).UpdateSettings

var showSaveFailure = showMessage

func storedIndex(row settingRow, cfg config.Config) int {
	if row.get != nil {
		value := row.get(cfg)
		for i, o := range row.options {
			if o.Value == value {
				return i
			}
		}
	}
	if row.def != nil {
		for i, o := range row.options {
			if o.Value == row.def {
				return i
			}
		}
	}
	return 0
}

func settingItems(rows []settingRow, cfg config.Config, draft settingsDraft) []gaba.ItemWithOptions {
	items := make([]gaba.ItemWithOptions, 0, len(rows))
	for _, row := range rows {
		item := gaba.ItemWithOptions{
			Item:        gaba.MenuItem{Text: row.label, Metadata: row.key},
			VisibleWhen: row.visible,
		}
		if row.leadsSomewhere() {
			item.Options = []gaba.Option{{Type: gaba.OptionTypeClickable}}
		} else {
			item.Options = row.options
			item.SelectedOption = storedIndex(row, cfg)
			if i, ok := draft[row.key]; ok && i >= 0 && i < len(row.options) {
				item.SelectedOption = i
			}
		}
		items = append(items, item)
	}
	return items
}

func isClickable(item gaba.ItemWithOptions) bool {
	return len(item.Options) == 1 && item.Options[0].Type == gaba.OptionTypeClickable
}

func draftOf(items []gaba.ItemWithOptions) settingsDraft {
	draft := settingsDraft{}
	for _, item := range items {
		key, ok := item.Item.Metadata.(settingKey)
		if !ok || isClickable(item) {
			continue
		}
		draft[key] = item.SelectedOption
	}
	return draft
}

func patchOf(rows []settingRow, items []gaba.ItemWithOptions) grout.SettingsPatch {
	byKey := make(map[settingKey]settingRow, len(rows))
	for _, row := range rows {
		byKey[row.key] = row
	}
	var patch grout.SettingsPatch
	for _, item := range items {
		key, _ := item.Item.Metadata.(settingKey)
		row, ok := byKey[key]
		if !ok || row.set == nil {
			continue
		}
		if item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			continue
		}
		row.set(&patch, item.Options[item.SelectedOption].Value)
	}
	return patch
}

func openedKey(rows []settingRow, items []gaba.ItemWithOptions, selected int) (settingKey, bool) {
	if selected < 0 || selected >= len(items) {
		return "", false
	}
	key, ok := items[selected].Item.Metadata.(settingKey)
	if !ok {
		return "", false
	}
	for _, row := range rows {
		if row.key == key && row.leadsSomewhere() {
			return key, true
		}
	}
	return "", false
}

func (s *screens) runTable(t settingsTable, draft settingsDraft, cursor tableCursor) (tableResult, error) {
	for {
		before := s.g.Settings()
		result, err := drawTable(t.title, gaba.OptionListSettings{
			InitialSelectedIndex: cursor.selected,
			VisibleStartIndex:    cursor.start,
			UseSmallTitle:        true,
			FooterHelpItems:      t.footer,
			StatusBar:            s.statusBar(),
			ListPickerButton:     icons.VirtualButtonA,
		}, settingItems(t.rows, before, draft))
		if errors.Is(err, gaba.ErrCancelled) {
			return tableResult{action: tableBack, draft: draft, cursor: cursor}, nil
		}
		if err != nil {
			return tableResult{}, err
		}
		draft = draftOf(result.Items)
		cursor = tableCursor{selected: max(result.Selected, 0), start: result.VisibleStartIndex}
		switch result.Action {
		case gaba.ListActionSelected:
			if key, ok := openedKey(t.rows, result.Items, result.Selected); ok {
				return tableResult{action: tableOpen, key: key, draft: draft, cursor: cursor}, nil
			}
		case gaba.ListActionConfirmed:
			patch := patchOf(t.rows, result.Items)
			if t.beforeSave != nil {
				t.beforeSave(patch)
			}
			after, err := updateSettings(s.g, patch)
			if err == nil {
				return tableResult{action: tableSaved, draft: draft, cursor: cursor, patch: patch, before: before, after: after}, nil
			}
			gaba.GetLogger().Error("unable to save settings", "error", err)
			showSaveFailure(settingsSaveMessage(err))
		}
	}
}

func (s *screens) loopTable(t settingsTable, onSaved func(tableResult) OutcomeKind, onOpen func(settingKey) OutcomeKind) (any, error) {
	var draft settingsDraft
	var cursor tableCursor
	for {
		res, err := s.runTable(t, draft, cursor)
		if err != nil {
			return nil, err
		}
		switch res.action {
		case tableSaved:
			if onSaved != nil {
				if kind := onSaved(res); kind != "" {
					return Outcome{Kind: kind}, nil
				}
			}
			return Outcome{Kind: OutcomeBack}, nil
		case tableOpen:
			if kind := onOpen(res.key); kind != "" {
				return Outcome{Kind: kind}, nil
			}
			draft, cursor = res.draft, res.cursor
		default:
			return Outcome{Kind: OutcomeBack}, nil
		}
	}
}

func busyMessage() string {
	return localize("settings_save_busy", "Grout is busy, try again.")
}

func settingsSaveMessage(err error) string {
	if grout.CodeOf(err) == grout.CodeBusy {
		return busyMessage()
	}
	return unexpectedMessage()
}

func flowErrorMessage(err error, host string) string {
	if grout.CodeOf(err) == grout.CodeBusy {
		return busyMessage()
	}
	return loadErrorMessage(err, host)
}

func footerSave() gaba.FooterHelpItem { return footerItem(icons.Start, "button_save", "Save") }

func settingsFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerBack(), footerCycle(), footerSave()}
}

func generalFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerCancel(), footerCycle(), footerSave()}
}

func trueFalse() []gaba.Option {
	return []gaba.Option{
		{DisplayName: localize("common_true", "True"), Value: true},
		{DisplayName: localize("common_false", "False"), Value: false},
	}
}

func showHide() []gaba.Option {
	return []gaba.Option{
		{DisplayName: localize("common_show", "Show"), Value: true},
		{DisplayName: localize("common_hide", "Hide"), Value: false},
	}
}

func enabledDisabled() []gaba.Option {
	return []gaba.Option{
		{DisplayName: localize("option_disabled", "Disabled"), Value: false},
		{DisplayName: localize("option_enabled", "Enabled"), Value: true},
	}
}
