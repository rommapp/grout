package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/resources"
)

const (
	splashWidth  = 768
	splashHeight = 540
)

type launch struct {
	startup grout.Startup
	ready   bool
	mapped  bool
}

func (s *screens) splash(any) (any, error) {
	splash, _ := resources.GetSplashImageBytes()
	res := process(s.ctx, "", gaba.ProcessMessageOptions{
		ImageBytes:  splash,
		ImageWidth:  splashWidth,
		ImageHeight: splashHeight,
	}, s.launch)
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
	kind := launchOutcome(res.value.startup.State, res.value.ready, res.value.mapped)
	if kind == OutcomeSignedOut {
		if message := signedOutMessage(res.value.startup.SignedOut); message != "" {
			showMessage(message)
		}
	}
	return Outcome{Kind: kind, Startup: res.value.startup}, nil
}

func signedOutMessage(r grout.SignedOutReason) string {
	if r == grout.SignedOutNoToken {
		return ""
	}
	return localize("startup_error_token_invalid", "Your API token is invalid or expired.\nPlease set up a new one.")
}

func (s *screens) launch(ctx context.Context) (launch, error) {
	st, err := s.g.Startup(ctx)
	if err != nil || st.State != grout.StartupReady {
		return launch{startup: st}, err
	}
	ready, err := s.g.LibraryReady(ctx)
	mapped := len(s.g.Settings().DirectoryMappings) > 0
	return launch{startup: st, ready: ready, mapped: mapped}, err
}
