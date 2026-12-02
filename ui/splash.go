package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout/resources"
)

const (
	splashWidth  = 768
	splashHeight = 540
)

func (s *screens) splash(any) (any, error) {
	splash, _ := resources.GetSplashImageBytes()
	res := process(s.ctx, "", gaba.ProcessMessageOptions{
		ImageBytes:  splash,
		ImageWidth:  splashWidth,
		ImageHeight: splashHeight,
	}, s.g.Startup)
	switch {
	case !res.done && res.cancelled:
		return Outcome{Kind: OutcomeCancelled}, nil
	case !res.done:
		return Outcome{Kind: OutcomeQuit}, nil
	case s.cancelledCall(res.err):
		return Outcome{Kind: OutcomeCancelled}, nil
	case res.err != nil:
		return nil, res.err
	}
	return Outcome{Kind: outcomeForStartup(res.value.State), Startup: res.value}, nil
}
