package ui

import (
	"context"
	"slices"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"go.uber.org/atomic"
)

func (s *screens) refreshing(any) (any, error) {
	res := s.refreshWithProgress(grout.RefreshOptions{Scan: true})
	switch {
	case !res.done && res.cancelled:
		return Outcome{Kind: OutcomeCancelled}, nil
	case !res.done:
		return Outcome{Kind: OutcomeQuit}, nil
	case s.cancelledCall(res.err):
		return Outcome{Kind: OutcomeCancelled}, nil
	case res.err != nil:
		if s.stopped() {
			return nil, res.err
		}
		logRefresh("first refresh", res.value, res.err)
		return Outcome{Kind: OutcomeFailed, Err: res.err}, nil
	}
	logRefresh("first refresh", res.value, nil)
	s.background.skip()
	return Outcome{Kind: OutcomeRefreshed}, nil
}

func buildingCache[T any](s *screens, call func(context.Context, *atomic.Float64) (T, error)) processed[T] {
	progress := atomic.NewFloat64(0)
	return process(s.ctx, localize("cache_building", "Building cache..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
		ShowProgressBar:     true,
		Progress:            progress,
	}, func(ctx context.Context) (T, error) { return call(ctx, progress) })
}

func (s *screens) refreshWithProgress(opts grout.RefreshOptions) processed[*grout.RefreshResult] {
	return buildingCache(s, func(ctx context.Context, progress *atomic.Float64) (*grout.RefreshResult, error) {
		return s.g.Refresh(ctx, opts, func(p library.Progress) {
			if f, ok := refreshProgress(p); ok {
				progress.Store(f)
			}
		})
	})
}

func refreshStages() []library.Stage {
	return []library.Stage{
		library.StagePlatforms,
		library.StageGames,
		library.StagePurge,
		library.StageCollections,
		library.StageScan,
	}
}

func refreshProgress(p library.Progress) (float64, bool) {
	stages := refreshStages()
	i := slices.Index(stages, p.Stage)
	if i < 0 {
		return 0, false
	}
	part := 0.0
	if p.Total > 0 {
		part = float64(min(max(p.Done, 0), p.Total)) / float64(p.Total)
	}
	return (float64(i) + part) / float64(len(stages)), true
}
