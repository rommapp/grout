package ui

import (
	"errors"
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func TestLaunchOutcome(t *testing.T) {
	rows := []struct {
		state  grout.StartupState
		ready  bool
		mapped bool
		want   OutcomeKind
	}{
		{grout.StartupReady, false, false, OutcomeNeedsMapping},
		{grout.StartupReady, false, true, OutcomeNeedsRefresh},
		{grout.StartupReady, true, true, OutcomeReady},
		{grout.StartupReady, true, false, OutcomeNeedsMapping},
		{grout.StartupSignedOut, false, false, OutcomeSignedOut},
		{grout.StartupSignedOut, true, true, OutcomeSignedOut},
		{grout.StartupUnreachable, false, false, OutcomeUnreachable},
	}
	for _, r := range rows {
		if got := launchOutcome(r.state, r.ready, r.mapped); got != r.want {
			t.Errorf("%s ready=%v mapped=%v = %s, want %s", r.state, r.ready, r.mapped, got, r.want)
		}
	}
}

func sampleChoices() []grout.MappingChoice {
	options := func() []grout.MappingOption {
		return []grout.MappingOption{
			{Kind: grout.MappingSkip},
			{Kind: grout.MappingFolder, RelativePath: "GBA"},
			{Kind: grout.MappingCustom},
		}
	}
	return []grout.MappingChoice{
		{FSSlug: "gba", Slug: "gba", Name: "Game Boy Advance", RomCount: 4, Options: options(), Selected: 1},
		{FSSlug: "snes", Slug: "snes", Name: "Super Nintendo", RomCount: 2, Options: options(), Selected: 0},
		{FSSlug: "n64", Slug: "n64", Name: "Nintendo 64", RomCount: 0, Options: options(), Selected: 0},
	}
}

func slugs(cs []grout.MappingChoice) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.FSSlug
	}
	return out
}

func TestVisibleMappings(t *testing.T) {
	all := sampleChoices()
	rows := []struct {
		filter mappingFilter
		want   []string
	}{
		{mappingFilter{Status: mappingStatusAll}, []string{"gba", "snes", "n64"}},
		{mappingFilter{Status: mappingStatusMapped}, []string{"gba"}},
		{mappingFilter{Status: mappingStatusUnmapped, WithGames: true}, []string{"snes"}},
		{mappingFilter{Status: mappingStatusUnmapped}, []string{"snes", "n64"}},
		{mappingFilter{Status: mappingStatusAll, WithGames: true}, []string{"gba", "snes"}},
	}
	for _, r := range rows {
		if got := slugs(visibleMappings(all, r.filter)); !reflect.DeepEqual(got, r.want) {
			t.Errorf("%+v = %v, want %v", r.filter, got, r.want)
		}
	}
}

func TestMappingOptionLabel(t *testing.T) {
	rows := []struct {
		option grout.MappingOption
		want   string
	}{
		{grout.MappingOption{Kind: grout.MappingSkip}, "Skip"},
		{grout.MappingOption{Kind: grout.MappingFolder, RelativePath: "GBA"}, "/GBA"},
		{grout.MappingOption{Kind: grout.MappingCreate, RelativePath: "Sony/PSX"}, "Create 'PSX'"},
		{grout.MappingOption{Kind: grout.MappingCustom}, "Custom..."},
		{grout.MappingOption{Kind: grout.MappingCustom, RelativePath: "My/Path"}, "My/Path"},
	}
	for _, r := range rows {
		if got := mappingOptionLabel(r.option); got != r.want {
			t.Errorf("%+v = %q, want %q", r.option, got, r.want)
		}
	}
}

func TestMappingPicksSkipsSkip(t *testing.T) {
	all := sampleChoices()[:2]
	got := mappingPicks(all)
	want := []grout.MappingPick{{FSSlug: "gba", Slug: "gba", RelativePath: "GBA"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("picks = %+v, want %+v", got, want)
	}
}

func TestMappingPicksSkipEmptyCustom(t *testing.T) {
	all := sampleChoices()[:2]
	all[1].Selected = 2
	got := mappingPicks(all)
	want := []grout.MappingPick{{FSSlug: "gba", Slug: "gba", RelativePath: "GBA"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("picks = %+v, want %+v", got, want)
	}
	all[1].Options[2].RelativePath = "My/SNES"
	got = mappingPicks(all)
	if len(got) != 2 || got[1].RelativePath != "My/SNES" {
		t.Errorf("picks = %+v", got)
	}
}

func TestVisibleMappingsEmptyCustomIsUnmapped(t *testing.T) {
	all := sampleChoices()
	all[1].Selected = 2
	if got := slugs(visibleMappings(all, mappingFilter{Status: mappingStatusMapped})); !reflect.DeepEqual(got, []string{"gba"}) {
		t.Errorf("mapped = %v", got)
	}
	if got := slugs(visibleMappings(all, mappingFilter{Status: mappingStatusUnmapped})); !reflect.DeepEqual(got, []string{"snes", "n64"}) {
		t.Errorf("unmapped = %v", got)
	}
}

func TestMappingRomsMissingSkips(t *testing.T) {
	stack := router.NewStack()
	stack.Push(ScreenSignIn, nil, nil)
	next, _ := newTable().transition(ScreenMapping, Outcome{Kind: OutcomeSkipped}, stack)
	if next != ScreenPlatforms || !stack.IsEmpty() {
		t.Errorf("next = %d len = %d", next, stack.Len())
	}
}

func TestMappingSavedClearsStack(t *testing.T) {
	stack := router.NewStack()
	stack.Push(ScreenSignIn, nil, nil)
	next, _ := newTable().transition(ScreenMapping, Outcome{Kind: OutcomeSaved}, stack)
	if next != ScreenRefreshing || !stack.IsEmpty() {
		t.Errorf("next = %d len = %d", next, stack.Len())
	}
}

func TestMappingIsTransient(t *testing.T) {
	stack := router.NewStack()
	tbl := newTable()
	tbl.transition(ScreenSplash, Outcome{Kind: OutcomeNeedsMapping}, stack)
	if !stack.IsEmpty() {
		t.Errorf("stack len = %d, want 0", stack.Len())
	}
	if !isTransient(ScreenMapping) {
		t.Error("mapping is not transient")
	}
}

func TestMappingItems(t *testing.T) {
	all := sampleChoices()
	all[1].Options[2].RelativePath = "Custom/SNES"
	items := mappingItems(all)
	if len(items) != 3 {
		t.Fatalf("items = %d", len(items))
	}
	gba := items[0]
	if gba.Item.Text != "Game Boy Advance" || gba.Item.Metadata != "gba" || gba.SelectedOption != 1 {
		t.Errorf("gba item = %+v", gba.Item)
	}
	labels := []string{gba.Options[0].DisplayName, gba.Options[1].DisplayName, gba.Options[2].DisplayName}
	if !reflect.DeepEqual(labels, []string{"Skip", "/GBA", "Custom..."}) {
		t.Errorf("labels = %v", labels)
	}
	if gba.Options[2].Type != gaba.OptionTypeKeyboard || gba.Options[1].Type != gaba.OptionTypeStandard {
		t.Errorf("option types = %v %v", gba.Options[1].Type, gba.Options[2].Type)
	}
	custom := items[1].Options[2]
	if custom.DisplayName != "Custom/SNES" || custom.KeyboardPrompt != "Custom/SNES" || custom.Value != "Custom/SNES" {
		t.Errorf("custom = %+v", custom)
	}
}

func TestMappingItemsEmpty(t *testing.T) {
	items := mappingItems(nil)
	if len(items) != 1 || items[0].Item.Text != "No matching platforms found. Press Y to filter." {
		t.Fatalf("items = %+v", items)
	}
	all := sampleChoices()
	applyMappingItems(all, items)
	if !reflect.DeepEqual(all, sampleChoices()) {
		t.Errorf("placeholder changed choices: %+v", all)
	}
}

func TestApplyMappingItems(t *testing.T) {
	all := sampleChoices()
	items := mappingItems(visibleMappings(all, mappingFilter{Status: mappingStatusUnmapped}))
	items[0].SelectedOption = 2
	items[0].Options[2] = gaba.Option{DisplayName: "Typed/Dir", Value: "Typed/Dir", Type: gaba.OptionTypeKeyboard}
	items[1].SelectedOption = 1
	applyMappingItems(all, items)
	if all[1].Selected != 2 || all[1].Options[2].RelativePath != "Typed/Dir" {
		t.Errorf("snes = %+v", all[1])
	}
	if all[2].Selected != 1 {
		t.Errorf("n64 = %+v", all[2])
	}
	if all[0].Selected != 1 {
		t.Errorf("gba = %+v", all[0])
	}
	picks := mappingPicks(all)
	if len(picks) != 3 || picks[1].RelativePath != "Typed/Dir" {
		t.Errorf("picks = %+v", picks)
	}
}

func TestMappingCursor(t *testing.T) {
	all := sampleChoices()
	visible := visibleMappings(all, mappingFilter{Status: mappingStatusUnmapped})
	if got := mappingCursor(visible, "n64"); got != 1 {
		t.Errorf("n64 cursor = %d", got)
	}
	if got := mappingCursor(visible, "gba"); got != 0 {
		t.Errorf("gba cursor = %d", got)
	}
	if got := mappingCursor(visible, ""); got != 0 {
		t.Errorf("empty cursor = %d", got)
	}
}

func TestMappingFilterRoundTrip(t *testing.T) {
	f := mappingFilter{Status: mappingStatusUnmapped, WithGames: true}
	items := mappingFilterItems(f)
	if len(items) != 2 || items[0].Item.Text != "Mapping Status" || items[1].Item.Text != "Only Platforms with Games" {
		t.Fatalf("items = %+v", items)
	}
	if got := mappingFilterFrom(items); got != f {
		t.Errorf("round trip = %+v, want %+v", got, f)
	}
	items[0].SelectedOption = 1
	items[1].SelectedOption = 0
	if got := mappingFilterFrom(items); got != (mappingFilter{Status: mappingStatusMapped}) {
		t.Errorf("changed = %+v", got)
	}
	if got := mappingFilterFrom(mappingFilterItems(mappingFilter{})); got != (mappingFilter{Status: mappingStatusAll}) {
		t.Errorf("zero = %+v", got)
	}
}

func TestWithoutAutoPicks(t *testing.T) {
	all := sampleChoices()
	all[1].Selected = 1
	mapped := map[string]config.DirectoryMapping{"gba": {RelativePath: "GBA"}}
	got := withoutAutoPicks(all, mapped)
	if got[0].Selected != 1 {
		t.Errorf("mapped gba selected = %d, want 1", got[0].Selected)
	}
	if got[1].Selected != 0 || got[1].Options[got[1].Selected].Kind != grout.MappingSkip {
		t.Errorf("unmapped snes selected = %d, want skip", got[1].Selected)
	}
	if all[1].Selected != 1 {
		t.Errorf("input mutated")
	}
}

func TestMappingFooterFromSettings(t *testing.T) {
	first := mappingFooter(false)
	if len(first) != 4 || first[0].ButtonName != icons.LeftRight {
		t.Errorf("first run footer = %+v", first)
	}
	got := mappingFooter(true)
	if len(got) != 5 || got[0].ButtonName != "B" || got[0].HelpText != "Cancel" {
		t.Fatalf("settings footer = %+v", got)
	}
	if !reflect.DeepEqual(got[1:], first) {
		t.Errorf("settings footer tail = %+v, want %+v", got[1:], first)
	}
}

func TestMappingFromSettingsRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenSettings}, stack)
	step(t, tbl, stack, ScreenSettings, OutcomeOpenMappings, ScreenMapping)
	step(t, tbl, stack, ScreenMapping, OutcomeBack, ScreenSettings)
	tbl.transition(ScreenSettings, Outcome{Kind: OutcomeOpenMappings}, stack)
	next, _ := tbl.transition(ScreenMapping, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
	step(t, tbl, router.NewStack(), ScreenMapping, OutcomeSaved, ScreenRefreshing)
	step(t, tbl, router.NewStack(), ScreenMapping, OutcomeSkipped, ScreenPlatforms)
}

func TestMappingSaveFailure(t *testing.T) {
	s := testScreens(t)
	shown := stubSaveMessage(t)
	out, leave := s.mappingSaveFailure(&grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")})
	if leave || out.Kind != "" || len(*shown) != 1 {
		t.Errorf("403 = %+v leave %v shown %v", out, leave, *shown)
	}
	out, leave = s.mappingSaveFailure(&grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")})
	if !leave || out.Kind != OutcomeSignedOut || len(*shown) != 1 {
		t.Errorf("401 = %+v leave %v shown %v", out, leave, *shown)
	}
}
