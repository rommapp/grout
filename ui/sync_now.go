package ui

import (
	"errors"
	"strconv"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
	uatomic "go.uber.org/atomic"
)

var runSync = (*grout.Grout).Sync

var pendingConflicts = (*grout.Grout).PendingConflicts

var showSyncMessage = showMessage

var waitForSync = func(message string, opts gaba.ProcessMessageOptions, finished <-chan struct{}) bool {
	_, err := gaba.ProcessMessage(message, processOptions(opts), func() (bool, error) {
		<-finished
		return true, nil
	})
	return errors.Is(err, gaba.ErrCancelled)
}

var showSyncSummary = func(r engine.Report) (bool, error) {
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = summarySections(r)
	options.ShowThemeBackground = false
	options.ConfirmButton = icons.VirtualButtonUnassigned
	if r.RunID != "" {
		options.ConfirmButton = icons.VirtualButtonA
	}
	res, err := gaba.DetailScreen(summaryTitle(r), options, summaryFooter(r))
	if errors.Is(err, gaba.ErrCancelled) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return res.Action == gaba.DetailActionConfirmed, nil
}

type stopResult[T any] struct {
	value T
	err   error
}

func untilStopped[T any](message, stopping string, opts gaba.ProcessMessageOptions, call func(stop func() bool) (T, error)) stopResult[T] {
	var flag atomic.Bool
	var res stopResult[T]
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		res.value, res.err = call(flag.Load)
	}()
	opts.CancelButton = icons.VirtualButtonB
	if waitForSync(message, opts, finished) {
		flag.Store(true)
		waitForSync(stopping, gaba.ProcessMessageOptions{ShowThemeBackground: opts.ShowThemeBackground}, finished)
	}
	<-finished
	return res
}

func untilDone[T any](message string, opts gaba.ProcessMessageOptions, call func() (T, error)) stopResult[T] {
	var res stopResult[T]
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		res.value, res.err = call()
	}()
	waitForSync(message, opts, finished)
	<-finished
	return res
}

func syncProgress(progress *uatomic.Float64) func(library.Progress) {
	return func(p library.Progress) {
		if p.Stage == library.StageSync && p.Total > 0 {
			progress.Store(float64(min(max(p.Done, 0), p.Total)) / float64(p.Total))
		}
	}
}

func (s *screens) syncNow(any) (any, error) {
	return s.runSyncScreen(grout.SyncOptions{Source: history.SourceUI}, localize("save_sync_syncing", "Syncing saves..."))
}

func (s *screens) migrateSaves(any) (any, error) {
	return s.runSyncScreen(grout.SyncOptions{Source: history.SourceUI, Migrate: true}, localize("legacy_migrating", "Migrating saves..."))
}

func (s *screens) runSyncScreen(opts grout.SyncOptions, message string) (any, error) {
	s.pauseBackgroundRefresh()
	progress := uatomic.NewFloat64(0)
	res := untilStopped(message, localize("save_sync_stopping", "Stopping..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true, ShowProgressBar: true, Progress: progress},
		func(stop func() bool) (engine.Report, error) {
			opts.Stop = stop
			return runSync(s.g, s.ctx, opts, syncProgress(progress))
		})
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if res.err != nil {
		return s.syncFailed(res.err, "sync failed"), nil
	}
	if opts.Migrate {
		s.legacy = nil
	}
	out, opened, err := s.showRunSummary(res.value)
	if err != nil {
		return nil, err
	}
	if opened {
		return out, nil
	}
	return s.afterSync(res.value.Lines), nil
}

func (s *screens) syncFailed(err error, what string) Outcome {
	if grout.CodeOf(err) == grout.CodeUnauthorized {
		return Outcome{Kind: OutcomeSignedOut}
	}
	gaba.GetLogger().Error(what, "error", err)
	showSyncMessage(flowErrorMessage(err, s.hostURL()))
	return Outcome{Kind: OutcomeBack}
}

func (s *screens) showRunSummary(r engine.Report) (Outcome, bool, error) {
	openRun, err := showSyncSummary(r)
	if err != nil {
		return Outcome{}, false, err
	}
	if openRun && r.RunID != "" {
		return Outcome{Kind: OutcomeOpenRun, RunID: r.RunID}, true, nil
	}
	return Outcome{Kind: OutcomeBack}, false, nil
}

func (s *screens) afterSync(lines []engine.Line) Outcome {
	conflicts, err := pendingConflicts(s.g, s.ctx)
	if err != nil {
		gaba.GetLogger().Error("unable to read the pending conflicts", "error", err)
	}
	if len(conflicts) > 0 {
		return Outcome{Kind: OutcomeResolve}
	}
	if ids := channelChoiceGames(lines); len(ids) > 0 {
		return Outcome{Kind: OutcomePickChannel, GameIDs: ids}
	}
	return Outcome{Kind: OutcomeBack}
}

func channelChoiceGames(lines []engine.Line) []int {
	var ids []int
	seen := map[int]bool{}
	for _, l := range lines {
		if l.Reason != savesync.ReasonNeedsChannelChoice || l.GameID == 0 || seen[l.GameID] {
			continue
		}
		seen[l.GameID] = true
		ids = append(ids, l.GameID)
	}
	return ids
}

type summaryRow struct {
	group grout.SyncGroup
	count int
}

func summaryRows(r engine.Report) ([]summaryRow, int) {
	counts := map[grout.SyncGroup]int{}
	for _, l := range r.Lines {
		counts[grout.GroupOf(l)]++
	}
	var rows []summaryRow
	for _, g := range grout.SyncGroups() {
		if g != grout.SyncGroupUpToDate && counts[g] > 0 {
			rows = append(rows, summaryRow{group: g, count: counts[g]})
		}
	}
	return rows, counts[grout.SyncGroupUpToDate]
}

func syncGroupLabel(g grout.SyncGroup) string {
	switch g {
	case grout.SyncGroupUploaded:
		return localize("save_sync_uploaded", "Uploaded")
	case grout.SyncGroupDownloaded:
		return localize("save_sync_downloaded", "Downloaded")
	case grout.SyncGroupConflict:
		return localize("save_sync_conflicts", "Conflicts")
	case grout.SyncGroupSkipped:
		return localize("save_sync_skipped", "Skipped")
	case grout.SyncGroupFailed:
		return localize("save_sync_failed", "Failed")
	case grout.SyncGroupUpToDate:
		return localize("save_sync_up_to_date_group", "Up to date")
	}
	return string(g)
}

func summaryTitle(r engine.Report) string {
	if r.Stopped {
		return localize("save_sync_stopped_title", "Sync Stopped")
	}
	return localize("save_sync_results_title", "Sync Complete")
}

func summarySections(r engine.Report) []gaba.Section {
	rows, upToDate := summaryRows(r)
	items := make([]gaba.MetadataItem, 0, len(rows)+1)
	for _, row := range rows {
		items = append(items, gaba.MetadataItem{Label: syncGroupLabel(row.group), Value: strconv.Itoa(row.count)})
	}
	if n := migratedCount(r); n > 0 {
		items = append(items, gaba.MetadataItem{Label: localize("save_sync_migrated", "Migrated"), Value: strconv.Itoa(n)})
	}
	if len(items) == 0 && r.Stopped {
		return []gaba.Section{gaba.NewDescriptionSection("", localize("save_sync_stopped", "Stopped before every game was checked."))}
	}
	if len(items) == 0 {
		return []gaba.Section{gaba.NewDescriptionSection("", localize("save_sync_everything_up_to_date", "Everything is up to date."))}
	}
	return []gaba.Section{
		gaba.NewInfoSection("", items),
		gaba.NewDescriptionSection("", localizeWith("save_sync_up_to_date", "Up to date: {{.Count}}", map[string]any{"Count": upToDate})),
	}
}

func migratedCount(r engine.Report) int {
	n := 0
	for _, l := range r.Lines {
		if l.MigratedFrom != nil {
			n++
		}
	}
	return n
}

func summaryFooter(r engine.Report) []gaba.FooterHelpItem {
	if r.RunID == "" {
		return []gaba.FooterHelpItem{footerBack()}
	}
	return []gaba.FooterHelpItem{footerBack(), footerSelect()}
}
