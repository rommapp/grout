package ui

import (
	"errors"
	"slices"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync/engine"
)

var legacyGames = (*grout.Grout).LegacyGames

var askMigrate = func(count int) (bool, error) {
	_, err := gaba.ConfirmationMessage(
		legacyPrompt(count),
		[]gaba.FooterHelpItem{
			footerItem("B", "button_not_now", "Not Now"),
			footerItem("A", "button_migrate", "Migrate"),
		},
		gaba.MessageOptions{},
	)
	if errors.Is(err, gaba.ErrCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

func (s *screens) legacyCheck(any) (any, error) {
	s.pauseBackgroundRefresh()
	res := untilDone(localize("legacy_checking", "Checking saves..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func() ([]engine.LegacyGame, error) {
			return legacyGames(s.g, s.ctx)
		})
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	s.legacy = nil
	if res.err != nil {
		if grout.CodeOf(res.err) == grout.CodeUnauthorized {
			return Outcome{Kind: OutcomeSignedOut}, nil
		}
		gaba.GetLogger().Error("unable to check for legacy saves", "error", res.err)
		return Outcome{Kind: OutcomeSkipped}, nil
	}
	s.legacy = res.value
	ids := legacyIDs(s.legacy)
	dismissed := s.g.Settings().LegacyPromptDismissed
	if !slices.ContainsFunc(ids, func(id int) bool { return !slices.Contains(dismissed, id) }) {
		return Outcome{Kind: OutcomeSkipped}, nil
	}
	migrate, err := askMigrate(len(s.legacy))
	if err != nil {
		return nil, err
	}
	if migrate {
		return Outcome{Kind: OutcomeMigrate}, nil
	}
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{LegacyPromptDismissed: &ids}); err != nil {
		gaba.GetLogger().Error("unable to store the dismissed legacy prompt", "error", err)
	}
	return Outcome{Kind: OutcomeSkipped}, nil
}

func legacyPrompt(count int) string {
	if count == 1 {
		return localize("legacy_prompt_one", "1 game has a legacy RomM save.\nIt needs to be migrated before\nit can sync to this device.")
	}
	return localizeWith("legacy_prompt", "{{.Count}} games have legacy RomM saves.\nThey need to be migrated before\nthey can sync to this device.", map[string]any{"Count": count})
}

func legacyIDs(games []engine.LegacyGame) []int {
	ids := make([]int, len(games))
	for i, g := range games {
		ids[i] = g.GameID
	}
	slices.Sort(ids)
	return ids
}
