package ui

import (
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/i18n"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
)

var setFlipFaceButtons = gaba.SetFlipFaceButtons

var setLanguage = func(l config.Language) error { return i18n.SetWithCode(string(l)) }

func languageName(l config.Language) string {
	switch l {
	case config.LanguageGerman:
		return localize("settings_language_german", "Deutsch")
	case config.LanguageSpanish:
		return localize("settings_language_spanish", "Español")
	case config.LanguageFrench:
		return localize("settings_language_french", "Français")
	case config.LanguageItalian:
		return localize("settings_language_italian", "Italiano")
	case config.LanguagePortuguese:
		return localize("settings_language_portuguese", "Português")
	case config.LanguageRussian:
		return localize("settings_language_russian", "Русский")
	case config.LanguageJapanese:
		return localize("settings_language_japanese", "日本語")
	}
	return localize("settings_language_english", "English")
}

func languageOptions() []gaba.Option {
	options := make([]gaba.Option, 0, len(config.Languages()))
	for _, l := range config.Languages() {
		options = append(options, gaba.Option{DisplayName: languageName(l), Value: l})
	}
	return options
}

func artKindOption(id, fallback string, kind config.ArtKind) gaba.Option {
	return gaba.Option{DisplayName: localize(id, fallback), Value: kind}
}

func additionalDownloads(p *grout.SettingsPatch) *grout.AdditionalDownloadsPatch {
	if p.AdditionalDownloads == nil {
		p.AdditionalDownloads = &grout.AdditionalDownloadsPatch{}
	}
	return p.AdditionalDownloads
}

func generalRows(fw *firmware.Firmware, cfg config.Config) []settingRow {
	isMuOS := fw.Def.ID == "muos"
	format := fw.GamelistFormat()
	isEmulationStation := format == firmware.FormatEmulationStation

	downloadingArt := &atomic.Bool{}
	previewArt := &atomic.Bool{}
	emulationStationArt := &atomic.Bool{}
	gamelist := &atomic.Bool{}
	gamelist.Store(format != firmware.FormatNone)

	refresh := func(wanted bool) {
		downloadingArt.Store(wanted)
		previewArt.Store(wanted && isMuOS)
		emulationStationArt.Store(wanted && isEmulationStation)
	}
	refresh(cfg.DownloadArt)

	downloadArtOptions := trueFalse()
	for i := range downloadArtOptions {
		wanted := downloadArtOptions[i].Value.(bool)
		downloadArtOptions[i].OnUpdate = func(any) { refresh(wanted) }
	}

	return []settingRow{
		{
			key: settingKeyBoxArt, label: localize("settings_box_art", "Box Art"),
			options: showHide(),
			get:     func(c config.Config) any { return c.ShowBoxArt },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.ShowBoxArt = &b },
		},
		{
			key: settingKeyFileTags, label: localize("settings_file_tags", "File Tags in Game List"),
			options: showHide(),
			get:     func(c config.Config) any { return c.ShowFileTags },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.ShowFileTags = &b },
		},
		{
			key: settingKeyDownloadedGames, label: localize("settings_downloaded_games", "Downloaded Games"),
			options: []gaba.Option{
				{DisplayName: localize("downloaded_games_do_nothing", "Do Nothing"), Value: config.DownloadedGamesModeDoNothing},
				{DisplayName: localize("downloaded_games_mark", "Mark"), Value: config.DownloadedGamesModeMark},
				{DisplayName: localize("downloaded_games_filter", "Filter"), Value: config.DownloadedGamesModeFilter},
			},
			get: func(c config.Config) any { return c.DownloadedGames },
			set: func(p *grout.SettingsPatch, v any) { m := v.(config.DownloadedGamesMode); p.DownloadedGames = &m },
			def: config.DownloadedGamesModeDoNothing,
		},
		{
			key: settingKeyArchivedDownloads, label: localize("settings_compressed_downloads", "Archived Downloads"),
			options: []gaba.Option{
				{DisplayName: localize("settings_compressed_downloads_uncompress", "Uncompress"), Value: true},
				{DisplayName: localize("settings_compressed_downloads_do_nothing", "Do Nothing"), Value: false},
			},
			get: func(c config.Config) any { return c.UnzipDownloads },
			set: func(p *grout.SettingsPatch, v any) { b := v.(bool); p.UnzipDownloads = &b },
		},
		{
			key: settingKeyDownloadArt, label: localize("settings_download_art", "Download Art"),
			options: downloadArtOptions,
			get:     func(c config.Config) any { return c.DownloadArt },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.DownloadArt = &b },
		},
		{
			key: settingKeyArtKind, label: localize("settings_download_art_kind", "Download Art Kind"),
			options: []gaba.Option{
				artKindOption("settings_download_art_kind_default", "Default", config.ArtKindDefault),
				artKindOption("settings_download_art_kind_box2d", "Box2D", config.ArtKindBox2D),
				artKindOption("settings_download_art_kind_box3d", "Box3D", config.ArtKindBox3D),
				artKindOption("settings_download_art_kind_miximage", "MixImage", config.ArtKindMixImage),
				artKindOption("settings_download_art_kind_miximage_v2", "MixImage v2", config.ArtKindMixImageV2),
			},
			get:     func(c config.Config) any { return c.ArtKind },
			set:     func(p *grout.SettingsPatch, v any) { k := v.(config.ArtKind); p.ArtKind = &k },
			visible: downloadingArt,
			def:     config.ArtKindDefault,
		},
		{
			key: settingKeyScreenshotPreview, label: localize("settings_download_art_preview", "Download Screenshot Preview"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.DownloadArtScreenshotPreview },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.DownloadArtScreenshotPreview = &b },
			visible: previewArt,
		},
		{
			key: settingKeySplashArt, label: localize("settings_download_art_splash", "Download Splash Art"),
			options: []gaba.Option{
				artKindOption("settings_download_art_kind_none", "None", config.ArtKindNone),
				artKindOption("settings_download_art_kind_marquee", "Marquee", config.ArtKindMarquee),
				artKindOption("settings_download_art_kind_title", "Title", config.ArtKindTitle),
			},
			get:     func(c config.Config) any { return c.DownloadSplashArt },
			set:     func(p *grout.SettingsPatch, v any) { k := v.(config.ArtKind); p.DownloadSplashArt = &k },
			visible: previewArt,
		},
		{
			key: settingKeyThumbnail, label: localize("settings_download_emulationstation_art_thumbnail", "Download Game Thumbnail"),
			options: []gaba.Option{
				artKindOption("settings_download_art_kind_none", "None", config.ArtKindNone),
				artKindOption("settings_download_art_kind_box2d", "Box2D", config.ArtKindBox2D),
				artKindOption("settings_download_art_kind_box3d", "Box3D", config.ArtKindBox3D),
			},
			get:     func(c config.Config) any { return c.AdditionalDownloads.Thumbnail },
			set:     func(p *grout.SettingsPatch, v any) { k := v.(config.ArtKind); additionalDownloads(p).Thumbnail = &k },
			visible: emulationStationArt,
			def:     config.ArtKindNone,
		},
		{
			key: settingKeyMarquee, label: localize("settings_download_emulationstation_art_marquee", "Download Marquee Image"),
			options: []gaba.Option{
				artKindOption("settings_download_art_kind_none", "None", config.ArtKindNone),
				artKindOption("settings_download_art_kind_marquee", "Marquee", config.ArtKindMarquee),
				artKindOption("settings_download_art_kind_logo", "Logo", config.ArtKindLogo),
			},
			get:     func(c config.Config) any { return c.AdditionalDownloads.Marquee },
			set:     func(p *grout.SettingsPatch, v any) { k := v.(config.ArtKind); additionalDownloads(p).Marquee = &k },
			visible: emulationStationArt,
			def:     config.ArtKindNone,
		},
		{
			key: settingKeyVideo, label: localize("settings_download_emulationstation_art_video", "Download Game Video"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.AdditionalDownloads.Video },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); additionalDownloads(p).Video = &b },
			visible: emulationStationArt,
		},
		{
			key: settingKeyBezel, label: localize("settings_download_emulationstation_art_bezel", "Download Game Bezel"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.AdditionalDownloads.Bezel },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); additionalDownloads(p).Bezel = &b },
			visible: emulationStationArt,
		},
		{
			key: settingKeyManual, label: localize("settings_download_emulationstation_art_manual", "Download Game Manual"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.AdditionalDownloads.Manual },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); additionalDownloads(p).Manual = &b },
			visible: emulationStationArt,
		},
		{
			key: settingKeyBoxBack, label: localize("settings_download_emulationstation_art_boxback", "Download Game Box back"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.AdditionalDownloads.BoxBack },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); additionalDownloads(p).BoxBack = &b },
			visible: emulationStationArt,
		},
		{
			key: settingKeyFanArt, label: localize("settings_download_emulationstation_art_fanart", "Download Game Fan Art"),
			options: trueFalse(),
			get:     func(c config.Config) any { return c.AdditionalDownloads.Fanart },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); additionalDownloads(p).Fanart = &b },
			visible: emulationStationArt,
		},
		{
			key: settingKeyGamelistRegion, label: localize("settings_gamelist_region", "Region in Gamelist Names"),
			options: []gaba.Option{
				{DisplayName: localize("settings_gamelist_region_include", "Include"), Value: false},
				{DisplayName: localize("settings_gamelist_region_omit", "Omit"), Value: true},
			},
			get:     func(c config.Config) any { return c.GamelistOmitsRegion },
			set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.GamelistOmitsRegion = &b },
			visible: gamelist,
		},
		{
			key: settingKeyLanguage, label: localize("settings_language", "Language"),
			options: languageOptions(),
			get:     func(c config.Config) any { return c.Language },
			set:     func(p *grout.SettingsPatch, v any) { l := v.(config.Language); p.Language = &l },
			def:     config.LanguageEnglish,
		},
		{
			key: settingKeySwapFaceButtons, label: localize("settings_swap_face_buttons", "Swap Face Buttons"),
			options: []gaba.Option{
				{DisplayName: localize("common_false", "False"), Value: false},
				{DisplayName: localize("common_true", "True"), Value: true},
			},
			get: func(c config.Config) any { return c.SwapFaceButtons },
			set: func(p *grout.SettingsPatch, v any) { b := v.(bool); p.SwapFaceButtons = &b },
		},
	}
}

func (s *screens) generalSettings(any) (any, error) {
	table := settingsTable{
		title:  localize("settings_general", "General"),
		footer: generalFooter(),
		rows:   generalRows(s.g.Firmware(), s.g.Settings()),
	}
	res, err := s.runTable(table, nil, tableCursor{})
	if err != nil {
		return nil, err
	}
	if res.action == tableSaved && res.before.SwapFaceButtons != res.after.SwapFaceButtons {
		setFlipFaceButtons(res.after.SwapFaceButtons)
	}
	if res.action == tableSaved && res.before.Language != res.after.Language {
		if err := setLanguage(res.after.Language); err != nil {
			gaba.GetLogger().Error("unable to apply the language", "language", res.after.Language, "error", err)
		}
	}
	return Outcome{Kind: OutcomeBack}, nil
}
