package ui

import (
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func rowByKey(rows []settingRow, key settingKey) settingRow {
	for _, r := range rows {
		if r.key == key {
			return r
		}
	}
	return settingRow{}
}

func TestGeneralRowsOrder(t *testing.T) {
	rows := generalRows(loadFirmware(t, "muos"), config.Config{})
	var labels []string
	for _, r := range rows {
		labels = append(labels, r.label)
	}
	want := []string{
		"Box Art", "File Tags in Game List", "Downloaded Games", "Archived Downloads", "Download Art", "Download Art Kind",
		"Download Screenshot Preview", "Download Splash Art", "Download Game Thumbnail", "Download Marquee Image",
		"Download Game Video", "Download Game Bezel", "Download Game Manual", "Download Game Box back",
		"Download Game Fan Art", "Region in Gamelist Names", "Language", "Swap Face Buttons",
	}
	if !reflect.DeepEqual(labels, want) {
		t.Errorf("labels = %v, want %v", labels, want)
	}
	games := rowByKey(rows, settingKeyDownloadedGames)
	if len(games.options) != 3 || games.def != config.DownloadedGamesModeDoNothing {
		t.Errorf("downloaded games options/def = %d/%v", len(games.options), games.def)
	}
	kind := rowByKey(rows, settingKeyArtKind)
	if len(kind.options) != 5 || kind.def != config.ArtKindDefault {
		t.Errorf("art kind options/def = %d/%v", len(kind.options), kind.def)
	}
	for _, key := range []settingKey{settingKeyThumbnail, settingKeyMarquee} {
		if r := rowByKey(rows, key); len(r.options) != 3 || r.def != config.ArtKindNone {
			t.Errorf("%s options/def = %d/%v", key, len(r.options), r.def)
		}
	}
	if r := rowByKey(rows, settingKeySplashArt); len(r.options) != 3 {
		t.Errorf("splash options = %d", len(r.options))
	}
}

func TestGeneralVisibility(t *testing.T) {
	cases := []struct {
		fw                       string
		art                      bool
		kind, preview, es, gamel bool
	}{
		{"muos", true, true, true, false, true},
		{"muos", false, false, false, false, true},
		{"knulli", true, true, false, true, true},
		{"knulli", false, false, false, false, true},
		{"nextui", true, true, false, false, false},
		{"nextui", false, false, false, false, false},
	}
	for _, c := range cases {
		rows := generalRows(loadFirmware(t, c.fw), config.Config{DownloadArt: c.art})
		check := func(key settingKey, want bool) {
			t.Helper()
			v := rowByKey(rows, key).visible
			if v == nil {
				if !want {
					t.Errorf("%s art=%v %s: always visible, want hidden", c.fw, c.art, key)
				}
				return
			}
			if v.Load() != want {
				t.Errorf("%s art=%v %s: visible = %v, want %v", c.fw, c.art, key, v.Load(), want)
			}
		}
		check(settingKeyArtKind, c.kind)
		check(settingKeyScreenshotPreview, c.preview)
		check(settingKeySplashArt, c.preview)
		for _, key := range []settingKey{settingKeyThumbnail, settingKeyMarquee, settingKeyVideo, settingKeyBezel, settingKeyManual, settingKeyBoxBack, settingKeyFanArt} {
			check(key, c.es)
		}
		check(settingKeyGamelistRegion, c.gamel)
	}
}

func TestGeneralVisibilityFollowsDownloadArt(t *testing.T) {
	rows := generalRows(loadFirmware(t, "knulli"), config.Config{DownloadArt: true})
	art := rowByKey(rows, settingKeyDownloadArt)
	for _, o := range art.options {
		if o.Value == false {
			o.OnUpdate(false)
		}
	}
	if rowByKey(rows, settingKeyArtKind).visible.Load() || rowByKey(rows, settingKeyThumbnail).visible.Load() {
		t.Error("dependent rows still visible after Download Art false")
	}
	for _, o := range art.options {
		if o.Value == true {
			o.OnUpdate(true)
		}
	}
	if !rowByKey(rows, settingKeyArtKind).visible.Load() || !rowByKey(rows, settingKeyThumbnail).visible.Load() {
		t.Error("dependent rows hidden after Download Art true")
	}
}

func patchFor(rows []settingRow, key settingKey, value any) grout.SettingsPatch {
	var p grout.SettingsPatch
	rowByKey(rows, key).set(&p, value)
	return p
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestGeneralPatch(t *testing.T) {
	rows := generalRows(loadFirmware(t, "knulli"), config.Config{})
	if p := patchFor(rows, settingKeyBoxArt, true); p.ShowBoxArt == nil || !*p.ShowBoxArt {
		t.Error("box art")
	}
	if p := patchFor(rows, settingKeyFileTags, true); p.ShowFileTags == nil || !*p.ShowFileTags {
		t.Error("file tags")
	}
	if p := patchFor(rows, settingKeySwapFaceButtons, true); p.SwapFaceButtons == nil || !*p.SwapFaceButtons {
		t.Error("swap face buttons")
	}
	if p := patchFor(rows, settingKeyDownloadedGames, config.DownloadedGamesModeMark); p.DownloadedGames == nil || *p.DownloadedGames != config.DownloadedGamesModeMark {
		t.Error("downloaded games")
	}
	if p := patchFor(rows, settingKeyArchivedDownloads, true); p.UnzipDownloads == nil || !*p.UnzipDownloads {
		t.Error("archived")
	}
	if p := patchFor(rows, settingKeyDownloadArt, true); p.DownloadArt == nil || !*p.DownloadArt {
		t.Error("download art")
	}
	if p := patchFor(rows, settingKeyArtKind, config.ArtKindBox3D); p.ArtKind == nil || *p.ArtKind != config.ArtKindBox3D {
		t.Error("art kind")
	}
	if p := patchFor(rows, settingKeyScreenshotPreview, true); p.DownloadArtScreenshotPreview == nil || !*p.DownloadArtScreenshotPreview {
		t.Error("preview")
	}
	if p := patchFor(rows, settingKeySplashArt, config.ArtKindTitle); p.DownloadSplashArt == nil || *p.DownloadSplashArt != config.ArtKindTitle {
		t.Error("splash")
	}
	if p := patchFor(rows, settingKeyGamelistRegion, true); p.GamelistOmitsRegion == nil || !*p.GamelistOmitsRegion {
		t.Error("region")
	}
	for _, c := range []struct {
		key   settingKey
		value any
		got   func(*grout.AdditionalDownloadsPatch) any
	}{
		{settingKeyThumbnail, config.ArtKindBox2D, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Thumbnail) }},
		{settingKeyMarquee, config.ArtKindLogo, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Marquee) }},
		{settingKeyVideo, true, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Video) }},
		{settingKeyBezel, true, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Bezel) }},
		{settingKeyManual, true, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Manual) }},
		{settingKeyBoxBack, true, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.BoxBack) }},
		{settingKeyFanArt, true, func(a *grout.AdditionalDownloadsPatch) any { return deref(a.Fanart) }},
	} {
		p := patchFor(rows, c.key, c.value)
		if p.AdditionalDownloads == nil || c.got(p.AdditionalDownloads) != c.value {
			t.Errorf("%s patch = %+v", c.key, p.AdditionalDownloads)
		}
	}
	var p grout.SettingsPatch
	rowByKey(rows, settingKeyVideo).set(&p, true)
	rowByKey(rows, settingKeyBezel).set(&p, true)
	if p.AdditionalDownloads.Video == nil || p.AdditionalDownloads.Bezel == nil || p.AdditionalDownloads.Manual != nil {
		t.Errorf("setters must set only their own field: %+v", p.AdditionalDownloads)
	}
}

func stubFlip(t *testing.T) *[]bool {
	t.Helper()
	calls := &[]bool{}
	previous := setFlipFaceButtons
	setFlipFaceButtons = func(v bool) { *calls = append(*calls, v) }
	t.Cleanup(func() { setFlipFaceButtons = previous })
	return calls
}

func stubSwapSave(t *testing.T) {
	t.Helper()
	previous := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		cfg := g.Settings()
		if p.SwapFaceButtons != nil {
			cfg.SwapFaceButtons = *p.SwapFaceButtons
		}
		return cfg, nil
	}
	t.Cleanup(func() { updateSettings = previous })
}

func TestGeneralSaveAppliesFaceButtons(t *testing.T) {
	s := testScreens(t)
	flips := stubFlip(t)
	stubSwapSave(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeySwapFaceButtons, 1)
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	out, err := s.generalSettings(nil)
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeBack {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(*flips, []bool{true}) {
		t.Errorf("flip calls = %v, want [true]", *flips)
	}
}

func TestGeneralSaveUnchangedFaceButtons(t *testing.T) {
	s := testScreens(t)
	flips := stubFlip(t)
	stubSwapSave(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	if _, err := s.generalSettings(nil); err != nil {
		t.Fatal(err)
	}
	if len(*flips) != 0 {
		t.Errorf("flip calls = %v, want none", *flips)
	}
}

func TestGeneralBackDoesNotFlip(t *testing.T) {
	s := testScreens(t)
	flips := stubFlip(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return nil, gaba.ErrCancelled
	})
	if _, err := s.generalSettings(nil); err != nil {
		t.Fatal(err)
	}
	if len(*flips) != 0 {
		t.Errorf("flip calls = %v", *flips)
	}
}

func TestGeneralFooter(t *testing.T) {
	got := generalFooter()
	if len(got) != 3 {
		t.Fatalf("footer = %v", got)
	}
	if !reflect.DeepEqual(got[0], footerCancel()) || !reflect.DeepEqual(got[2], footerSave()) {
		t.Errorf("footer = %v", got)
	}
}

func stubSetLanguage(t *testing.T) *[]config.Language {
	t.Helper()
	calls := &[]config.Language{}
	previous := setLanguage
	setLanguage = func(l config.Language) error {
		*calls = append(*calls, l)
		return nil
	}
	t.Cleanup(func() { setLanguage = previous })
	return calls
}

func stubLanguageSave(t *testing.T) {
	t.Helper()
	previous := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		cfg := g.Settings()
		if p.Language != nil {
			cfg.Language = *p.Language
		}
		return cfg, nil
	}
	t.Cleanup(func() { updateSettings = previous })
}

func TestGeneralSaveAppliesLanguage(t *testing.T) {
	s := testScreens(t)
	calls := stubSetLanguage(t)
	stubLanguageSave(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeyLanguage, 1)
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	if _, err := s.generalSettings(nil); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*calls, []config.Language{config.LanguageGerman}) {
		t.Errorf("language calls = %v, want [de]", *calls)
	}
}

func TestGeneralSaveUnchangedLanguage(t *testing.T) {
	s := testScreens(t)
	calls := stubSetLanguage(t)
	stubLanguageSave(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	if _, err := s.generalSettings(nil); err != nil {
		t.Fatal(err)
	}
	if len(*calls) != 0 {
		t.Errorf("language calls = %v, want none", *calls)
	}
}
