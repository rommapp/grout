package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
)

const iconRefreshing = "\U000F0CFF"

func (s *screens) statusBar() gaba.StatusBarOptions {
	return gaba.StatusBarOptions{
		Enabled:    true,
		ShowTime:   true,
		TimeFormat: gaba.TimeFormat24Hour,
		Icons:      []gaba.StatusBarIcon{{Dynamic: s.refreshIcon}},
	}
}

type backgroundRefresh struct {
	started bool
	cancel  context.CancelFunc
	done    chan struct{}
}

func (b *backgroundRefresh) start(ctx context.Context, run func(context.Context) error) bool {
	if b.started {
		return false
	}
	b.started = true
	ctx, b.cancel = context.WithCancel(ctx)
	done := make(chan struct{})
	b.done = done
	go func() {
		defer close(done)
		_ = run(ctx)
	}()
	return true
}

func (b *backgroundRefresh) skip() {
	b.started = true
}

func (b *backgroundRefresh) stop() {
	if b.cancel != nil {
		b.cancel()
		b.cancel = nil
	}
	b.started = false
}

func (b *backgroundRefresh) stopAndWait() {
	done := b.done
	b.stop()
	if done != nil {
		<-done
	}
	b.done = nil
}

func (b *backgroundRefresh) running() bool {
	if b.done == nil {
		return false
	}
	select {
	case <-b.done:
		return false
	default:
		return true
	}
}

func (b *backgroundRefresh) yield() bool {
	if !b.running() {
		return false
	}
	b.stopAndWait()
	return true
}

func (s *screens) startBackgroundRefresh() {
	if s.background.started {
		return
	}
	icon := s.refreshIcon
	icon.SetText(iconRefreshing)
	s.background.start(s.ctx, func(ctx context.Context) error {
		res, err := s.g.Refresh(ctx, grout.RefreshOptions{Scan: true}, nil)
		if ctx.Err() == nil {
			icon.SetText("")
		}
		logRefresh("background refresh", res, err)
		return err
	})
}

func (s *screens) stopBackgroundRefresh() {
	s.background.stop()
	s.refreshIcon.SetText("")
}

func (s *screens) pauseBackgroundRefresh() {
	s.background.stopAndWait()
	s.refreshIcon.SetText("")
}

func (s *screens) yieldBackgroundRefresh() {
	if s.background.yield() {
		s.refreshIcon.SetText("")
	}
}

func logRefresh(what string, res *grout.RefreshResult, err error) {
	logger := gaba.GetLogger()
	if err != nil {
		if code := grout.CodeOf(err); code == grout.CodeBusy || code == grout.CodeCancelled {
			logger.Debug(what+" stopped", "error", err)
		} else {
			logger.Error(what+" failed", "error", err)
		}
		return
	}
	if res == nil {
		return
	}
	if failed := res.Refresh.FailedPlatforms; len(failed) > 0 {
		logger.Warn(what+" skipped platforms", "platforms", failed)
	}
	if failed := res.Refresh.CollectionErrors; len(failed) > 0 {
		logger.Warn(what+" skipped collections", "errors", failed)
	}
	if res.Refresh.PurgeError != "" {
		logger.Warn(what+" could not purge removed games", "error", res.Refresh.PurgeError)
	}
}
