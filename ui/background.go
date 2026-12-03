package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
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

func (s *screens) startBackgroundRefresh() {
	if s.refreshed {
		return
	}
	s.refreshed = true
	s.refreshIcon.SetText(iconRefreshing)
	go func() {
		defer s.refreshIcon.SetText("")
		res, err := s.g.Refresh(s.ctx, grout.RefreshOptions{Scan: true}, nil)
		logRefresh("background refresh", res, err)
	}()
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
