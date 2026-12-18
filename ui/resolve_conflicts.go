package ui

import (
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
	uatomic "go.uber.org/atomic"
)

var drawConflicts = gaba.OptionsList

var runResolve = (*grout.Grout).ResolveConflicts

func conflictRef(c grout.PendingConflict) grout.GameRef {
	if c.GameID != 0 {
		return grout.GameRef{ID: c.GameID}
	}
	return grout.GameRef{Path: c.RomPath}
}

func conflictLabel(c grout.PendingConflict) string {
	name := c.Game
	if name == "" {
		name = c.RomPath
	}
	if c.Reason == savesync.ReasonConflictHardcoreDowngrade {
		return localizeWith("save_conflict_hardcore_downgrade", "{{.Game}} (Hardcore Downgrade)", map[string]any{"Game": name})
	}
	return name
}

func conflictRows(conflicts []grout.PendingConflict) []gaba.ItemWithOptions {
	items := make([]gaba.ItemWithOptions, 0, len(conflicts))
	for _, c := range conflicts {
		items = append(items, gaba.ItemWithOptions{
			Item: gaba.MenuItem{Text: conflictLabel(c), Metadata: conflictRef(c)},
			Options: []gaba.Option{
				{DisplayName: localize("save_conflict_skip", "Skip")},
				{DisplayName: localize("save_conflict_keep_local", "Keep Local"), Value: engine.ChoiceKeepLocal},
				{DisplayName: localize("save_conflict_keep_remote", "Keep Remote"), Value: engine.ChoiceKeepServer},
			},
		})
	}
	return items
}

func conflictChoices(items []gaba.ItemWithOptions) []grout.ConflictChoice {
	var choices []grout.ConflictChoice
	for _, item := range items {
		ref, ok := item.Item.Metadata.(grout.GameRef)
		if !ok || item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			continue
		}
		if choice, ok := item.Options[item.SelectedOption].Value.(engine.Choice); ok {
			choices = append(choices, grout.ConflictChoice{Ref: ref, Choice: choice})
		}
	}
	return choices
}

func footerApply() gaba.FooterHelpItem { return footerItem(icons.Start, "button_apply", "Apply") }

func resolveFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerCancel(), footerCycle(), footerApply()}
}

func (s *screens) resolveConflicts(any) (any, error) {
	conflicts, err := pendingConflicts(s.g, s.ctx)
	if err != nil {
		return s.syncFailed(err, "unable to read the pending conflicts"), nil
	}
	if len(conflicts) == 0 {
		return Outcome{Kind: OutcomeBack}, nil
	}
	items := conflictRows(conflicts)
	selected := 0
	for {
		result, err := drawConflicts(localize("save_conflict_title", "Resolve Conflicts"), gaba.OptionListSettings{
			InitialSelectedIndex: selected,
			UseSmallTitle:        true,
			FooterHelpItems:      resolveFooter(),
			StatusBar:            s.statusBar(),
		}, items)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeBack}, nil
		}
		if err != nil {
			return nil, err
		}
		items, selected = result.Items, max(result.Selected, 0)
		if result.Action == gaba.ListActionConfirmed {
			break
		}
	}
	choices := conflictChoices(items)
	if len(choices) == 0 {
		return Outcome{Kind: OutcomeBack}, nil
	}
	progress := uatomic.NewFloat64(0)
	res := untilDone(localize("save_conflict_resolving", "Resolving conflicts..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true, ShowProgressBar: true, Progress: progress},
		func() (engine.Report, error) {
			return runResolve(s.g, s.ctx, grout.ResolveOptions{Choices: choices, Source: history.SourceUI}, syncProgress(progress))
		})
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if res.err != nil {
		return s.syncFailed(res.err, "unable to resolve the conflicts"), nil
	}
	if res.value.RunID != "" && len(runItems(res.value.Lines)) > 0 {
		return Outcome{Kind: OutcomeOpenRun, RunID: res.value.RunID}, nil
	}
	showSyncMessage(noRunMessage(res.value))
	return Outcome{Kind: OutcomeBack}, nil
}
