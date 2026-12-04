package ui

import (
	"errors"
	"strings"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

type drawCall struct {
	title    string
	settings gaba.OptionListSettings
	items    []gaba.ItemWithOptions
}

type drawStep func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error)

func stubDrawTable(t *testing.T, steps ...drawStep) *[]drawCall {
	t.Helper()
	calls := &[]drawCall{}
	previous := drawTable
	drawTable = func(title string, settings gaba.OptionListSettings, items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		copied := make([]gaba.ItemWithOptions, len(items))
		copy(copied, items)
		*calls = append(*calls, drawCall{title: title, settings: settings, items: copied})
		if len(*calls) > len(steps) {
			t.Fatalf("drawTable called %d times, scripted %d", len(*calls), len(steps))
		}
		return steps[len(*calls)-1](items)
	}
	t.Cleanup(func() { drawTable = previous })
	return calls
}

type saveCall struct {
	patch grout.SettingsPatch
}

func stubUpdateSettings(t *testing.T, results ...error) *[]saveCall {
	t.Helper()
	calls := &[]saveCall{}
	previous := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		*calls = append(*calls, saveCall{patch: p})
		if i := len(*calls) - 1; i < len(results) && results[i] != nil {
			return config.Config{}, results[i]
		}
		cfg := g.Settings()
		if p.ShowBoxArt != nil {
			cfg.ShowBoxArt = *p.ShowBoxArt
		}
		if p.KidMode != nil {
			cfg.KidMode = *p.KidMode
		}
		return cfg, nil
	}
	t.Cleanup(func() { updateSettings = previous })
	return calls
}

func stubSaveMessage(t *testing.T) *[]string {
	t.Helper()
	shown := &[]string{}
	previous := showSaveFailure
	showSaveFailure = func(message string) { *shown = append(*shown, message) }
	t.Cleanup(func() { showSaveFailure = previous })
	return shown
}

func boxArtRow() settingRow {
	return settingRow{
		key:     settingKeyBoxArt,
		label:   "Box Art",
		options: showHide(),
		get:     func(c config.Config) any { return c.ShowBoxArt },
		set: func(p *grout.SettingsPatch, v any) {
			if b, ok := v.(bool); ok {
				p.ShowBoxArt = &b
			}
		},
	}
}

func kidModeRow() settingRow {
	return settingRow{
		key:     settingKeyKidMode,
		label:   "Kid Mode",
		options: enabledDisabled(),
		get:     func(c config.Config) any { return c.KidMode },
		set: func(p *grout.SettingsPatch, v any) {
			if b, ok := v.(bool); ok {
				p.KidMode = &b
			}
		},
	}
}

func rebuildRow() settingRow {
	return settingRow{key: settingKeyRebuildCache, label: "Rebuild Cache"}
}

func testTable() settingsTable {
	return settingsTable{title: "Tools", footer: settingsFooter(), rows: []settingRow{boxArtRow(), rebuildRow(), kidModeRow()}}
}

func pick(items []gaba.ItemWithOptions, key settingKey, index int) {
	for i := range items {
		if items[i].Item.Metadata == key {
			items[i].SelectedOption = index
		}
	}
}

func selectedOf(items []gaba.ItemWithOptions, key settingKey) int {
	for _, item := range items {
		if item.Item.Metadata == key {
			return item.SelectedOption
		}
	}
	return -1
}

func TestSettingItemsUsesStoredThenDefault(t *testing.T) {
	art := []gaba.Option{{DisplayName: "A", Value: config.ArtKind("a")}, {DisplayName: "B", Value: config.ArtKind("b")}, {DisplayName: "C", Value: config.ArtKind("c")}}
	rows := []settingRow{
		{key: settingKeyBoxArt, options: showHide(), get: func(c config.Config) any { return c.ShowBoxArt }},
		{key: settingKeyArtKind, options: art, get: func(c config.Config) any { return c.ArtKind }, def: config.ArtKind("c")},
		{key: settingKeySplashArt, options: art, get: func(c config.Config) any { return c.DownloadSplashArt }},
	}
	items := settingItems(rows, config.Config{ShowBoxArt: false, DownloadSplashArt: "zzz"}, nil)
	if got := selectedOf(items, settingKeyBoxArt); got != 1 {
		t.Errorf("stored value index = %d, want 1", got)
	}
	if got := selectedOf(items, settingKeyArtKind); got != 2 {
		t.Errorf("absent value index = %d, want def 2", got)
	}
	if got := selectedOf(items, settingKeySplashArt); got != 0 {
		t.Errorf("unknown value index = %d, want 0", got)
	}
	for _, item := range items {
		if _, ok := item.Item.Metadata.(settingKey); !ok {
			t.Errorf("item %q metadata %T, want settingKey", item.Item.Text, item.Item.Metadata)
		}
	}
}

func TestSettingItemsDraftWins(t *testing.T) {
	items := settingItems([]settingRow{boxArtRow()}, config.Config{ShowBoxArt: true}, settingsDraft{settingKeyBoxArt: 1})
	if got := selectedOf(items, settingKeyBoxArt); got != 1 {
		t.Errorf("index = %d, want draft 1", got)
	}
}

func TestSettingItemsLeadsSomewhereIsClickable(t *testing.T) {
	items := settingItems([]settingRow{rebuildRow()}, config.Config{}, nil)
	if len(items[0].Options) != 1 || items[0].Options[0].Type != gaba.OptionTypeClickable {
		t.Errorf("options = %+v, want one clickable", items[0].Options)
	}
}

func TestPatchOfOnlySetRows(t *testing.T) {
	rows := []settingRow{boxArtRow(), rebuildRow(), kidModeRow()}
	items := settingItems(rows, config.Config{ShowBoxArt: true, KidMode: false}, nil)
	pick(items, settingKeyBoxArt, 1)
	pick(items, settingKeyKidMode, 1)
	patch := patchOf(rows, items)
	want := grout.SettingsPatch{ShowBoxArt: patch.ShowBoxArt, KidMode: patch.KidMode}
	if patch.ShowBoxArt == nil || *patch.ShowBoxArt != false {
		t.Errorf("ShowBoxArt = %v, want false", patch.ShowBoxArt)
	}
	if patch.KidMode == nil || *patch.KidMode != true {
		t.Errorf("KidMode = %v, want true", patch.KidMode)
	}
	if patch != want {
		t.Errorf("patch carries more than the two fields: %+v", patch)
	}
}

func TestTableKeepsDraftAcrossFlow(t *testing.T) {
	s := testScreens(t)
	stubUpdateSettings(t)
	calls := stubDrawTable(t,
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			pick(items, settingKeyBoxArt, 1)
			return &gaba.OptionsListResult{Items: items, Selected: 1, VisibleStartIndex: 1, Action: gaba.ListActionSelected}, nil
		},
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			return nil, gaba.ErrCancelled
		},
	)
	table := testTable()
	res, err := s.runTable(table, nil, tableCursor{})
	if err != nil {
		t.Fatal(err)
	}
	if res.action != tableOpen || res.key != settingKeyRebuildCache {
		t.Fatalf("result = %v %q, want tableOpen %q", res.action, res.key, settingKeyRebuildCache)
	}
	if res.draft[settingKeyBoxArt] != 1 {
		t.Errorf("draft = %v, want box art 1", res.draft)
	}
	if res.cursor != (tableCursor{selected: 1, start: 1}) {
		t.Errorf("cursor = %+v, want {1 1}", res.cursor)
	}
	if _, err := s.runTable(table, res.draft, res.cursor); err != nil {
		t.Fatal(err)
	}
	second := (*calls)[1]
	if got := selectedOf(second.items, settingKeyBoxArt); got != 1 {
		t.Errorf("redraw box art = %d, want 1", got)
	}
	if second.settings.InitialSelectedIndex != 1 || second.settings.VisibleStartIndex != 1 {
		t.Errorf("redraw cursor = %d/%d, want 1/1", second.settings.InitialSelectedIndex, second.settings.VisibleStartIndex)
	}
	first := (*calls)[0]
	if first.title != "Tools" || !first.settings.UseSmallTitle || first.settings.ListPickerButton != icons.VirtualButtonA || len(first.settings.FooterHelpItems) != 3 || !first.settings.StatusBar.Enabled {
		t.Errorf("draw settings = %+v", first.settings)
	}
}

func TestTableBackDiscards(t *testing.T) {
	s := testScreens(t)
	saves := stubUpdateSettings(t)
	stubDrawTable(t, func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) { return nil, gaba.ErrCancelled })
	res, err := s.runTable(testTable(), nil, tableCursor{})
	if err != nil {
		t.Fatal(err)
	}
	if res.action != tableBack {
		t.Errorf("action = %v, want tableBack", res.action)
	}
	if len(*saves) != 0 {
		t.Errorf("saved %d times, want 0", len(*saves))
	}
}

func TestLoopTableOpensFlowThenRedrawsOrLeaves(t *testing.T) {
	s := testScreens(t)
	stubUpdateSettings(t)
	open := func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeyBoxArt, 1)
		return &gaba.OptionsListResult{Items: items, Selected: 1, VisibleStartIndex: 1, Action: gaba.ListActionSelected}, nil
	}
	calls := stubDrawTable(t, open, open)
	var opened []settingKey
	flows := []OutcomeKind{"", OutcomeExit}
	out, err := s.loopTable(testTable(), nil, func(key settingKey) OutcomeKind {
		opened = append(opened, key)
		return flows[len(opened)-1]
	})
	if err != nil {
		t.Fatal(err)
	}
	if o, _ := out.(Outcome); o.Kind != OutcomeExit {
		t.Errorf("outcome = %+v, want exit", out)
	}
	if len(opened) != 2 || opened[0] != settingKeyRebuildCache {
		t.Errorf("opened = %v", opened)
	}
	second := (*calls)[1]
	if got := selectedOf(second.items, settingKeyBoxArt); got != 1 {
		t.Errorf("redraw box art = %d, want 1", got)
	}
	if second.settings.InitialSelectedIndex != 1 || second.settings.VisibleStartIndex != 1 {
		t.Errorf("redraw cursor = %d/%d, want 1/1", second.settings.InitialSelectedIndex, second.settings.VisibleStartIndex)
	}
}

func TestLoopTableSavedAndBack(t *testing.T) {
	s := testScreens(t)
	stubUpdateSettings(t)
	stubDrawTable(t,
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
		},
		func([]gaba.ItemWithOptions) (*gaba.OptionsListResult, error) { return nil, gaba.ErrCancelled },
	)
	saved := 0
	onSaved := func(tableResult) OutcomeKind { saved++; return "" }
	onOpen := func(settingKey) OutcomeKind {
		t.Fatal("no row should open")
		return ""
	}
	for range 2 {
		out, err := s.loopTable(testTable(), onSaved, onOpen)
		if err != nil {
			t.Fatal(err)
		}
		if o, _ := out.(Outcome); o.Kind != OutcomeBack {
			t.Errorf("outcome = %+v, want back", out)
		}
	}
	if saved != 1 {
		t.Errorf("saved = %d, want 1", saved)
	}
}

func TestFlowErrorMessage(t *testing.T) {
	busy := &grout.Error{Code: grout.CodeBusy, Err: errors.New("busy")}
	if got := flowErrorMessage(busy, "h"); got != "Grout is busy, try again." {
		t.Errorf("busy = %q", got)
	}
	forbidden := &grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")}
	if got, want := flowErrorMessage(forbidden, "h"), loadErrorMessage(forbidden, "h"); got != want {
		t.Errorf("forbidden = %q, want %q", got, want)
	}
	if got := flowErrorMessage(errors.New("boom"), "h"); got != unexpectedMessage() {
		t.Errorf("other = %q", got)
	}
}

func TestTableStartWritesOnePatch(t *testing.T) {
	s := testScreens(t)
	saves := stubUpdateSettings(t)
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeyBoxArt, 0)
		pick(items, settingKeyKidMode, 1)
		return &gaba.OptionsListResult{Items: items, Selected: 0, Action: gaba.ListActionConfirmed}, nil
	})
	before := s.g.Settings()
	res, err := s.runTable(testTable(), nil, tableCursor{})
	if err != nil {
		t.Fatal(err)
	}
	if res.action != tableSaved {
		t.Fatalf("action = %v, want tableSaved", res.action)
	}
	if len(*saves) != 1 {
		t.Fatalf("saved %d times, want 1", len(*saves))
	}
	p := (*saves)[0].patch
	if p.ShowBoxArt == nil || !*p.ShowBoxArt || p.KidMode == nil || !*p.KidMode {
		t.Errorf("patch = %+v, want box art true and kid mode true", p)
	}
	if res.patch.ShowBoxArt != p.ShowBoxArt || res.patch.KidMode != p.KidMode {
		t.Errorf("result patch differs from the saved one")
	}
	if res.before.KidMode != before.KidMode || !res.after.KidMode || !res.after.ShowBoxArt {
		t.Errorf("before/after = %v/%v, want kid mode %v then true", res.before.KidMode, res.after.KidMode, before.KidMode)
	}
}

func TestTableCallsBeforeSave(t *testing.T) {
	s := testScreens(t)
	var order []string
	var seen []grout.SettingsPatch
	previous := updateSettings
	updateSettings = func(g *grout.Grout, p grout.SettingsPatch) (config.Config, error) {
		order = append(order, "save")
		return g.Settings(), nil
	}
	t.Cleanup(func() { updateSettings = previous })
	stubDrawTable(t, func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
		pick(items, settingKeyKidMode, 1)
		return &gaba.OptionsListResult{Items: items, Action: gaba.ListActionConfirmed}, nil
	})
	table := testTable()
	table.beforeSave = func(p grout.SettingsPatch) {
		order = append(order, "before")
		seen = append(seen, p)
	}
	if _, err := s.runTable(table, nil, tableCursor{}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(order, ",") != "before,save" {
		t.Errorf("order = %v, want before,save", order)
	}
	if len(seen) != 1 || seen[0].KidMode == nil || !*seen[0].KidMode {
		t.Errorf("beforeSave saw %+v, want one patch with kid mode true", seen)
	}
}

func TestTableSaveFailureKeepsDraft(t *testing.T) {
	s := testScreens(t)
	saves := stubUpdateSettings(t, &grout.Error{Code: grout.CodeBusy, Err: errors.New("busy")})
	shown := stubSaveMessage(t)
	calls := stubDrawTable(t,
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			pick(items, settingKeyKidMode, 1)
			return &gaba.OptionsListResult{Items: items, Selected: 2, VisibleStartIndex: 1, Action: gaba.ListActionConfirmed}, nil
		},
		func(items []gaba.ItemWithOptions) (*gaba.OptionsListResult, error) {
			return &gaba.OptionsListResult{Items: items, Selected: 2, VisibleStartIndex: 1, Action: gaba.ListActionConfirmed}, nil
		},
	)
	res, err := s.runTable(testTable(), nil, tableCursor{})
	if err != nil {
		t.Fatal(err)
	}
	if len(*shown) != 1 || !strings.Contains(strings.ToLower((*shown)[0]), "busy") {
		t.Errorf("messages = %q, want one naming busy", *shown)
	}
	if len(*calls) != 2 {
		t.Fatalf("drew %d times, want 2", len(*calls))
	}
	redraw := (*calls)[1]
	if got := selectedOf(redraw.items, settingKeyKidMode); got != 1 {
		t.Errorf("redraw kid mode = %d, want draft 1", got)
	}
	if redraw.settings.InitialSelectedIndex != 2 || redraw.settings.VisibleStartIndex != 1 {
		t.Errorf("redraw cursor = %d/%d, want 2/1", redraw.settings.InitialSelectedIndex, redraw.settings.VisibleStartIndex)
	}
	if len(*saves) != 2 || res.action != tableSaved {
		t.Errorf("saves = %d action = %v, want 2 and tableSaved", len(*saves), res.action)
	}
}

func TestSettingsSaveMessage(t *testing.T) {
	if got := settingsSaveMessage(&grout.Error{Code: grout.CodeBusy, Err: errors.New("x")}); got != "Grout is busy, try again." {
		t.Errorf("busy message = %q", got)
	}
	if got := settingsSaveMessage(errors.New("x")); got != unexpectedMessage() {
		t.Errorf("other message = %q, want unexpected", got)
	}
}

func TestSettingsFooters(t *testing.T) {
	check := func(name string, got []gaba.FooterHelpItem, want [][2]string) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s footer = %+v", name, got)
		}
		for i, w := range want {
			if got[i].ButtonName != w[0] || got[i].HelpText != w[1] {
				t.Errorf("%s footer[%d] = %q %q, want %q %q", name, i, got[i].ButtonName, got[i].HelpText, w[0], w[1])
			}
		}
	}
	check("settings", settingsFooter(), [][2]string{{"B", "Back"}, {icons.LeftRight, "Cycle"}, {icons.Start, "Save"}})
	check("general", generalFooter(), [][2]string{{"B", "Cancel"}, {icons.LeftRight, "Cycle"}, {icons.Start, "Save"}})
}

func TestOptionLists(t *testing.T) {
	values := func(options []gaba.Option) []any {
		var out []any
		for _, o := range options {
			out = append(out, o.Value)
		}
		return out
	}
	cases := []struct {
		name    string
		options []gaba.Option
		names   []string
		values  []any
	}{
		{"trueFalse", trueFalse(), []string{"True", "False"}, []any{true, false}},
		{"showHide", showHide(), []string{"Show", "Hide"}, []any{true, false}},
		{"enabledDisabled", enabledDisabled(), []string{"Disabled", "Enabled"}, []any{false, true}},
	}
	for _, c := range cases {
		got := values(c.options)
		for i := range c.values {
			if got[i] != c.values[i] || c.options[i].DisplayName != c.names[i] {
				t.Errorf("%s[%d] = %q %v, want %q %v", c.name, i, c.options[i].DisplayName, got[i], c.names[i], c.values[i])
			}
		}
	}
}
