package ui

import (
	"context"
	"sync"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/library"
	uatomic "go.uber.org/atomic"
)

func toolsRows(fw *firmware.Firmware) []settingRow {
	rows := []settingRow{
		{key: settingKeyDownloadMissingArt, label: localize("settings_sync_local_artwork", "Download Missing Art")},
	}
	if fw.GamelistFormat() != firmware.FormatNone {
		rows = append(rows, settingRow{key: settingKeyUpdateMetadata, label: localize("settings_sync_metadata", "Update Metadata")})
	}
	return append(rows, settingRow{
		key: settingKeyKidMode, label: localize("settings_kid_mode", "Kid Mode"),
		options: enabledDisabled(),
		get:     func(c config.Config) any { return c.KidMode },
		set:     func(p *grout.SettingsPatch, v any) { b := v.(bool); p.KidMode = &b },
	})
}

func applyKidModeSave(before, after config.Config, live *atomic.Bool) {
	if before.KidMode != after.KidMode {
		live.Store(after.KidMode)
	}
}

func (s *screens) tools(any) (any, error) {
	table := settingsTable{
		title:  localize("settings_tools", "Tools"),
		footer: settingsFooter(),
		rows:   toolsRows(s.g.Firmware()),
	}
	var draft settingsDraft
	var cursor tableCursor
	for {
		res, err := s.runTable(table, draft, cursor)
		if err != nil {
			return nil, err
		}
		switch res.action {
		case tableSaved:
			applyKidModeSave(res.before, res.after, &s.kidMode)
			return Outcome{Kind: OutcomeBack}, nil
		case tableOpen:
			if s.runTool(res.key) == OutcomeSignedOut {
				return Outcome{Kind: OutcomeSignedOut}, nil
			}
			draft, cursor = res.draft, res.cursor
		default:
			return Outcome{Kind: OutcomeBack}, nil
		}
	}
}

func (s *screens) runTool(key settingKey) OutcomeKind {
	switch key {
	case settingKeyDownloadMissingArt:
		return s.downloadMissingArt()
	case settingKeyUpdateMetadata:
		return s.updateMetadata()
	}
	return ""
}

func onCard(games []library.Game) []library.Game {
	var kept []library.Game
	for _, g := range games {
		if g.State == library.Downloaded || g.State == library.Partial {
			kept = append(kept, g)
		}
	}
	return kept
}

func (s *screens) scanDownloaded() ([]pickedPlatform, bool) {
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := process(s.ctx, localize("tools_scanning", "Scanning..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
	}, func(ctx context.Context) ([]pickedPlatform, error) {
		_, err := s.g.Scan(ctx, func(p library.Progress) {
			if p.Total > 0 {
				progress.Store(float64(min(max(p.Done, 0), p.Total)) / float64(p.Total))
			}
		})
		if err != nil {
			return nil, err
		}
		platforms, err := s.g.Platforms(ctx, false)
		if err != nil {
			return nil, err
		}
		var found []pickedPlatform
		for _, p := range platforms {
			games, err := s.g.Games(ctx, library.Query{PlatformID: p.ID})
			if err != nil {
				return nil, err
			}
			if kept := onCard(games); len(kept) > 0 {
				found = append(found, pickedPlatform{platform: p, games: kept})
			}
		}
		return found, nil
	})
	if !res.done || s.stopped() {
		return nil, false
	}
	if res.err != nil {
		gaba.GetLogger().Error("tools scan failed", "error", res.err)
		showMessage(loadErrorMessage(res.err, s.hostURL()))
		return nil, false
	}
	if len(res.value) == 0 {
		showMessage(localize("metadata_sync_no_games", "No downloaded games found."))
		return nil, false
	}
	return res.value, true
}

func (s *screens) pick(found []pickedPlatform, confirm string) ([]pickedPlatform, bool) {
	picked, ok, err := pickPlatforms(found, confirm)
	if err != nil {
		gaba.GetLogger().Error("platform picker failed", "error", err)
		showMessage(unexpectedMessage())
		return nil, false
	}
	return picked, ok
}

type artResults struct {
	mu      sync.Mutex
	results map[int]grout.FetchArtResult
	errs    map[int]error
}

func newArtResults() *artResults {
	return &artResults{results: map[int]grout.FetchArtResult{}, errs: map[int]error{}}
}

func (r *artResults) record(gameID int, res grout.FetchArtResult, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case err == nil:
		r.results[gameID] = res
	case grout.CodeOf(err) != grout.CodeCancelled:
		r.errs[gameID] = err
	}
}

func artJob(g *grout.Grout, game library.Game, into *artResults) downloadJob {
	return downloadJob{
		name: game.Name,
		run: func(ctx context.Context, progress func(library.Progress)) error {
			res, err := g.FetchArt(ctx, game.ID, progress)
			into.record(game.ID, res, err)
			return err
		},
	}
}

type artTally struct {
	written, present, failed int
}

func tallyArt(results map[int]grout.FetchArtResult, errs map[int]error) artTally {
	var t artTally
	for id, res := range results {
		if _, errored := errs[id]; errored {
			continue
		}
		switch {
		case len(res.Failed) > 0:
			t.failed++
		case len(res.Written) > 0:
			t.written++
		default:
			t.present++
		}
	}
	t.failed += len(errs)
	return t
}

func artResultMessage(t artTally) string {
	message := localizeWith("art_missing_complete", "Art written for {{.Written}} games, {{.Present}} already had it.",
		map[string]any{"Written": t.written, "Present": t.present})
	if t.failed > 0 {
		message += "\n" + localizeWith("art_missing_failed", "{{.Failed}} failed. Check the logs for more info.",
			map[string]any{"Failed": t.failed})
	}
	return message
}

func (s *screens) downloadMissingArt() OutcomeKind {
	found, ok := s.scanDownloaded()
	if !ok {
		return ""
	}
	picked, ok := s.pick(found, localize("button_download", "Download"))
	if !ok {
		return ""
	}
	results := newArtResults()
	var jobs []downloadJob
	for _, p := range picked {
		for _, game := range p.games {
			jobs = append(jobs, artJob(s.g, game, results))
		}
	}
	report, err := s.runDownloadsAuto(jobs, false)
	if err != nil {
		gaba.GetLogger().Error("art download failed", "error", err)
		showMessage(unexpectedMessage())
		return ""
	}
	if report.cancelled {
		return ""
	}
	if s.afterDownloads(report) == OutcomeSignedOut {
		return OutcomeSignedOut
	}
	results.mu.Lock()
	tally := tallyArt(results.results, results.errs)
	results.mu.Unlock()
	showMessage(artResultMessage(tally))
	return ""
}

type metadataTally struct {
	updated, failed int
	errored         bool
}

func metadataResultMessage(t metadataTally) string {
	switch {
	case t.updated == 0 && t.errored:
		return localize("metadata_sync_failed", "Could not update the metadata.\nCheck the logs for more info.")
	case t.failed > 0:
		return localizeWith("metadata_update_partial", "Updated metadata for {{.Updated}} games, {{.Failed}} failed.\nCheck the logs for more info.",
			map[string]any{"Updated": t.updated, "Failed": t.failed})
	}
	return localizeWith("metadata_update_complete", "Updated metadata for {{.Updated}} games.",
		map[string]any{"Updated": t.updated})
}

var gamelistRefresh = (*grout.Grout).GamelistRefresh

func refreshGamelists(ctx context.Context, g *grout.Grout, picked []pickedPlatform, progress func(float64)) (metadataTally, error) {
	var t metadataTally
	for i, p := range picked {
		out, err := gamelistRefresh(g, ctx, p.platform.ID)
		if err != nil {
			if ctx.Err() != nil || grout.CodeOf(err) == grout.CodeUnauthorized {
				return t, err
			}
			gaba.GetLogger().Error("metadata update failed", "platform", p.platform.Name, "error", err)
			t.errored = true
			t.failed += len(p.games)
		} else {
			t.updated += max(out.Games-len(out.Failed), 0)
			t.failed += len(out.Failed)
		}
		progress(float64(i+1) / float64(len(picked)))
	}
	return t, nil
}

func (s *screens) updateMetadata() OutcomeKind {
	found, ok := s.scanDownloaded()
	if !ok {
		return ""
	}
	picked, ok := s.pick(found, localize("button_update", "Update"))
	if !ok {
		return ""
	}
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := process(s.ctx, localize("metadata_sync_updating", "Updating metadata..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
	}, func(ctx context.Context) (metadataTally, error) {
		return refreshGamelists(ctx, s.g, picked, progress.Store)
	})
	if !res.done || s.stopped() {
		return ""
	}
	if grout.CodeOf(res.err) == grout.CodeUnauthorized {
		return OutcomeSignedOut
	}
	if res.err != nil {
		gaba.GetLogger().Error("metadata update failed", "error", res.err)
		showMessage(loadErrorMessage(res.err, s.hostURL()))
		return ""
	}
	gaba.GetLogger().Info("metadata update complete", "updated", res.value.updated, "failed", res.value.failed)
	showMessage(metadataResultMessage(res.value))
	return ""
}
