package ui

import (
	"errors"
	"slices"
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
	return s.runSyncThen(opts, message, false)
}

func (s *screens) runSyncThen(opts grout.SyncOptions, message string, openEmpty bool) (any, error) {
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
		s.forgetLegacy(opts.GameID)
	}
	if res.value.RunID != "" && (openEmpty || len(runItems(res.value.Lines)) > 0) {
		return Outcome{Kind: OutcomeOpenRun, RunID: res.value.RunID, FromSync: true}, nil
	}
	showSyncMessage(noRunMessage(res.value))
	return s.afterSync(res.value.Lines), nil
}

func (s *screens) forgetLegacy(gameID int) {
	if gameID == 0 {
		s.legacy = nil
		return
	}
	s.legacy = slices.DeleteFunc(s.legacy, func(g engine.LegacyGame) bool { return g.GameID == gameID })
}

func noRunMessage(r engine.Report) string {
	if len(runItems(r.Lines)) > 0 {
		return runCounts(r.Lines, r.Stopped)
	}
	return noRowsMessage(r.Stopped)
}

func (s *screens) syncFailed(err error, what string) Outcome {
	if grout.CodeOf(err) == grout.CodeUnauthorized {
		return Outcome{Kind: OutcomeSignedOut}
	}
	gaba.GetLogger().Error(what, "error", err)
	showSyncMessage(flowErrorMessage(err, s.hostURL()))
	return Outcome{Kind: OutcomeBack}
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
