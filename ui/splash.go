package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/resources"
)

const (
	splashWidth  = 768
	splashHeight = 540
)

type startupResult struct {
	startup grout.Startup
	err     error
}

func (s *screens) splash(any) (any, error) {
	splash, _ := resources.GetSplashImageBytes()
	res, err := gaba.ProcessMessage("", gaba.ProcessMessageOptions{
		ImageBytes:  splash,
		ImageWidth:  splashWidth,
		ImageHeight: splashHeight,
	}, func() (startupResult, error) {
		st, err := s.g.Startup(s.ctx)
		return startupResult{startup: st, err: err}, nil
	})
	if err != nil {
		return nil, err
	}
	if res.err != nil {
		return nil, res.err
	}
	return Outcome{Kind: outcomeForStartup(res.startup.State), Startup: res.startup}, nil
}
