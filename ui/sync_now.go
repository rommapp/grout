package ui

import (
	"errors"
	"slices"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
	uatomic "go.uber.org/atomic"
)

var runSync = (*grout.Grout).Sync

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
	return s.showSyncResults(res.value.Lines, res.value.Stopped)
}

func (s *screens) forgetLegacy(gameID int) {
	if gameID == 0 {
		s.legacy = nil
		return
	}
	s.legacy = slices.DeleteFunc(s.legacy, func(g engine.LegacyGame) bool { return g.GameID == gameID })
}

func (s *screens) syncFailed(err error, what string) Outcome {
	if grout.CodeOf(err) == grout.CodeUnauthorized {
		return Outcome{Kind: OutcomeSignedOut}
	}
	gaba.GetLogger().Error(what, "error", err)
	showSyncMessage(flowErrorMessage(err, s.hostURL()))
	return Outcome{Kind: OutcomeBack}
}
