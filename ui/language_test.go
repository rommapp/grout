package ui

import (
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

type languageHarness struct {
	drawn   []config.Language
	saved   []config.Language
	applied []config.Language
}

func stubLanguage(t *testing.T, pick config.Language, drawErr error) *languageHarness {
	t.Helper()
	h := &languageHarness{}
	prevDraw, prevSave, prevSet := drawLanguageFn, saveLanguage, setLanguage
	t.Cleanup(func() { drawLanguageFn, saveLanguage, setLanguage = prevDraw, prevSave, prevSet })
	drawLanguageFn = func(current config.Language) (config.Language, error) {
		h.drawn = append(h.drawn, current)
		return pick, drawErr
	}
	saveLanguage = func(_ *grout.Grout, l config.Language) error {
		h.saved = append(h.saved, l)
		return nil
	}
	setLanguage = func(l config.Language) error {
		h.applied = append(h.applied, l)
		return nil
	}
	return h
}

func TestLanguagePickSavesAndApplies(t *testing.T) {
	s := testScreens(t)
	h := stubLanguage(t, config.LanguageGerman, nil)
	out, err := s.language(Outcome{Kind: OutcomeNoServer})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeApplied {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(h.drawn, []config.Language{config.LanguageEnglish}) {
		t.Errorf("drawn with %v", h.drawn)
	}
	if !reflect.DeepEqual(h.saved, []config.Language{config.LanguageGerman}) || !reflect.DeepEqual(h.applied, []config.Language{config.LanguageGerman}) {
		t.Errorf("saved %v applied %v", h.saved, h.applied)
	}
}

func TestLanguageCancelQuits(t *testing.T) {
	s := testScreens(t)
	h := stubLanguage(t, "", gaba.ErrCancelled)
	out, err := s.language(Outcome{Kind: OutcomeNoServer})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeQuit {
		t.Errorf("outcome = %v", out)
	}
	if len(h.saved) != 0 || len(h.applied) != 0 {
		t.Errorf("saved %v applied %v", h.saved, h.applied)
	}
}

func TestLanguageOptionsMatchLanguages(t *testing.T) {
	options := languageSelections()
	greetings := []string{
		"Welcome to Grout!", "Willkommen bei Grout!", "¡Bienvenido a Grout!", "Bienvenue sur Grout!",
		"Benvenuto su Grout!", "Bem-vindo ao Grout!", "Добро пожаловать в Grout!", "Groutへようこそ！",
	}
	names := []string{"English", "Deutsch", "Español", "Français", "Italiano", "Português", "Русский", "日本語"}
	if len(options) != len(config.Languages()) {
		t.Fatalf("options = %d", len(options))
	}
	for i, l := range config.Languages() {
		if options[i].Value != l || options[i].Description != greetings[i] || options[i].DisplayName != names[i] {
			t.Errorf("option %d = %+v", i, options[i])
		}
	}
}

func TestLanguageInitialSelection(t *testing.T) {
	if got := languageIndex(config.LanguageRussian); got != 6 {
		t.Errorf("index = %d", got)
	}
	if got := languageIndex("xx"); got != 0 {
		t.Errorf("unknown index = %d", got)
	}
}
