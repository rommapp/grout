package ui

import (
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

var (
	drawLanguageFn = drawLanguage
	saveLanguage   = func(g *grout.Grout, l config.Language) error {
		_, err := updateSettings(g, grout.SettingsPatch{Language: &l})
		return err
	}
)

func languageGreeting(l config.Language) string {
	switch l {
	case config.LanguageGerman:
		return "Willkommen bei Grout!"
	case config.LanguageSpanish:
		return "¡Bienvenido a Grout!"
	case config.LanguageFrench:
		return "Bienvenue sur Grout!"
	case config.LanguageItalian:
		return "Benvenuto su Grout!"
	case config.LanguagePortuguese:
		return "Bem-vindo ao Grout!"
	case config.LanguageRussian:
		return "Добро пожаловать в Grout!"
	case config.LanguageJapanese:
		return "Groutへようこそ！"
	}
	return "Welcome to Grout!"
}

func languageNative(l config.Language) string {
	switch l {
	case config.LanguageGerman:
		return "Deutsch"
	case config.LanguageSpanish:
		return "Español"
	case config.LanguageFrench:
		return "Français"
	case config.LanguageItalian:
		return "Italiano"
	case config.LanguagePortuguese:
		return "Português"
	case config.LanguageRussian:
		return "Русский"
	case config.LanguageJapanese:
		return "日本語"
	}
	return "English"
}

func languageSelections() []gaba.SelectionOption {
	options := make([]gaba.SelectionOption, 0, len(config.Languages()))
	for _, l := range config.Languages() {
		options = append(options, gaba.SelectionOption{DisplayName: languageNative(l), Description: languageGreeting(l), Value: l})
	}
	return options
}

func languageIndex(l config.Language) int {
	for i, candidate := range config.Languages() {
		if candidate == l {
			return i
		}
	}
	return 0
}

func drawLanguage(current config.Language) (config.Language, error) {
	res, err := gaba.SelectionMessage("Welcome to Grout!", languageSelections(), []gaba.FooterHelpItem{
		{ButtonName: "B", HelpText: "Quit"},
		{ButtonName: icons.LeftRight, HelpText: "Select"},
		{ButtonName: "A", HelpText: "Confirm"},
	}, gaba.SelectionMessageSettings{InitialSelection: languageIndex(current)})
	if err != nil {
		return "", err
	}
	l, _ := res.SelectedValue.(config.Language)
	return l, nil
}

func (s *screens) language(any) (any, error) {
	logger := gaba.GetLogger()
	logger.Debug("First launch detected, showing language selection")
	picked, err := drawLanguageFn(s.g.Settings().Language)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeQuit}, nil
	}
	if err != nil {
		return nil, err
	}
	logger.Debug("Language selected", "language", string(picked))
	if err := setLanguage(picked); err != nil {
		logger.Error("unable to apply the language", "language", picked, "error", err)
	}
	if err := saveLanguage(s.g, picked); err != nil {
		logger.Error("unable to save the language", "language", picked, "error", err)
	}
	return Outcome{Kind: OutcomeApplied}, nil
}
