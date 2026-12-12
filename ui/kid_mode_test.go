package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"go.uber.org/atomic"
)

type toastCall struct {
	message string
	opts    gaba.ToastOptions
}

func recordToasts(t *testing.T) *[]toastCall {
	t.Helper()
	var calls []toastCall
	previous := showToast
	showToast = func(message string, opts gaba.ToastOptions) {
		calls = append(calls, toastCall{message: message, opts: opts})
	}
	t.Cleanup(func() { showToast = previous })
	return &calls
}

func TestUnlockChord(t *testing.T) {
	want := []icons.VirtualButton{icons.VirtualButtonL1, icons.VirtualButtonR1, icons.VirtualButtonSelect}
	if got := unlockChord(); !slices.Equal(got, want) {
		t.Errorf("unlockChord = %v, want %v", got, want)
	}
}

func TestUnlockOptions(t *testing.T) {
	triggered := 0
	opts := unlockOptions(func() { triggered++ })
	if opts.Window != 1500*time.Millisecond {
		t.Errorf("Window = %v", opts.Window)
	}
	if opts.Hold != 5*time.Second {
		t.Errorf("Hold = %v", opts.Hold)
	}
	if !opts.Strict {
		t.Error("Strict = false")
	}
	if opts.OnRelease != nil {
		t.Error("OnRelease is set")
	}
	if opts.OnTrigger == nil {
		t.Fatal("OnTrigger is nil")
	}
	opts.OnTrigger()
	if triggered != 1 {
		t.Errorf("OnTrigger ran the callback %d times", triggered)
	}
}

func TestKidModeUnlockClearsFlagAndToasts(t *testing.T) {
	calls := recordToasts(t)
	s := &screens{}
	s.kidMode.Store(true)
	s.unlockKidMode()
	if s.kidMode.Load() {
		t.Error("kid mode is still on")
	}
	want := []toastCall{{message: "Kid Mode unlocked"}}
	if !slices.Equal(*calls, want) {
		t.Errorf("toasts = %+v, want %+v", *calls, want)
	}
}

func TestKidModeUnlockWhenOffDoesNothing(t *testing.T) {
	calls := recordToasts(t)
	s := &screens{}
	s.unlockKidMode()
	if s.kidMode.Load() {
		t.Error("kid mode turned on")
	}
	if len(*calls) != 0 {
		t.Errorf("toasts = %+v", *calls)
	}
}

func footerPairs(items []gaba.FooterHelpItem) []string {
	pairs := make([]string, len(items))
	for i, item := range items {
		pairs[i] = item.ButtonName + " " + item.HelpText
	}
	return pairs
}

func TestKidModePlatformsFooter(t *testing.T) {
	if got, want := footerPairs(platformsFooter(true, false)), []string{"B Quit", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("kid footer = %v, want %v", got, want)
	}
	if got, want := footerPairs(platformsFooter(false, false)), []string{"X Settings", "A Select"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
}

func TestKidModeNoPlatformsFooter(t *testing.T) {
	if got, want := footerPairs(noPlatformsFooter(true)), []string{"B Quit"}; !slices.Equal(got, want) {
		t.Errorf("kid footer = %v, want %v", got, want)
	}
	hint := "Check your directory mappings in Settings."
	if got := noPlatformsMessage(true); strings.Contains(got, hint) || !strings.Contains(got, "None of your mapped platforms") {
		t.Errorf("kid message = %q", got)
	}
	if got := noPlatformsMessage(false); !strings.Contains(got, hint) {
		t.Errorf("message = %q", got)
	}
}

func TestKidModeNoPlatformsConfirm(t *testing.T) {
	if got := noPlatformsConfirmed(true); got.Kind != OutcomeRetry {
		t.Errorf("kid confirm = %v, want OutcomeRetry", got.Kind)
	}
	if got := noPlatformsConfirmed(false); got.Kind != OutcomeOpenSettings {
		t.Errorf("confirm = %v, want OutcomeOpenSettings", got.Kind)
	}
}

func TestKidModeDetailsFooter(t *testing.T) {
	legend := atomic.NewString("Download")
	if got, want := footerPairs(detailsFooter(true, "A", legend)), []string{"B Back", "A Download"}; !slices.Equal(got, want) {
		t.Errorf("kid footer = %v, want %v", got, want)
	}
	footer := detailsFooter(false, "X", legend)
	if got, want := footerPairs(footer), []string{"B Back", "Y Options", "X Download"}; !slices.Equal(got, want) {
		t.Errorf("footer = %v, want %v", got, want)
	}
	if footer[2].HelpTextDynamic != legend {
		t.Error("download legend is not dynamic")
	}
}

func TestKidModeListOptions(t *testing.T) {
	unassigned := icons.VirtualButtonUnassigned
	kid := platformsListOptions(true, false, nil)
	if kid.ActionButton != unassigned || kid.ReorderButton != unassigned {
		t.Errorf("kid platforms action %v reorder %v", kid.ActionButton, kid.ReorderButton)
	}
	if got, want := footerPairs(kid.FooterHelpItems), footerPairs(platformsFooter(true, false)); !slices.Equal(got, want) {
		t.Errorf("kid platforms footer = %v", got)
	}
	adult := platformsListOptions(false, false, nil)
	if adult.ActionButton != icons.VirtualButtonX || adult.ReorderButton != icons.VirtualButtonSelect {
		t.Errorf("platforms action %v reorder %v", adult.ActionButton, adult.ReorderButton)
	}
	if got, want := footerPairs(adult.FooterHelpItems), footerPairs(platformsFooter(false, false)); !slices.Equal(got, want) {
		t.Errorf("platforms footer = %v", got)
	}

	games := gamesListOptions(true, "Games", nil, true, "Menu")
	if games.MultiSelectButton != unassigned || games.SelectAllButton != unassigned ||
		games.DeselectAllButton != unassigned || games.TertiaryActionButton != unassigned {
		t.Errorf("kid games multi %v all %v none %v bios %v",
			games.MultiSelectButton, games.SelectAllButton, games.DeselectAllButton, games.TertiaryActionButton)
	}
	if games.ActionButton != icons.VirtualButtonX || games.SecondaryActionButton != icons.VirtualButtonY {
		t.Errorf("kid games search %v filters %v", games.ActionButton, games.SecondaryActionButton)
	}
	if games.OnL1 == nil || games.OnR1 == nil {
		t.Error("kid games lost the letter jumps")
	}
	if got, want := footerPairs(games.FooterHelpItems), footerPairs(gamesFooter(false, "Menu")); !slices.Equal(got, want) {
		t.Errorf("kid games footer = %v", got)
	}

	full := gamesListOptions(false, "Games", nil, true, "Menu")
	if full.MultiSelectButton != icons.VirtualButtonSelect || full.SelectAllButton != icons.VirtualButtonR1 ||
		full.DeselectAllButton != icons.VirtualButtonL1 || full.TertiaryActionButton != icons.VirtualButtonMenu {
		t.Errorf("games multi %v all %v none %v bios %v",
			full.MultiSelectButton, full.SelectAllButton, full.DeselectAllButton, full.TertiaryActionButton)
	}
	if full.ActionButton != icons.VirtualButtonX || full.SecondaryActionButton != icons.VirtualButtonY || full.OnL1 == nil || full.OnR1 == nil {
		t.Error("games lost search, filters or the letter jumps")
	}
	if got, want := footerPairs(full.FooterHelpItems), footerPairs(gamesFooter(true, "Menu")); !slices.Equal(got, want) {
		t.Errorf("games footer = %v", got)
	}
	if !full.UseSmallTitle {
		t.Error("games title is not small")
	}

	noBios := gamesListOptions(false, "Games", nil, false, "Menu")
	if noBios.TertiaryActionButton != unassigned {
		t.Errorf("games without bios tertiary %v", noBios.TertiaryActionButton)
	}
}
