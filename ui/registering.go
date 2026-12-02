package ui

import (
	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
)

type registerResult struct {
	err error
}

func (s *screens) registering(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	res, err := gaba.ProcessMessage(localize("login_registering", "Registering this device..."), gaba.ProcessMessageOptions{},
		func() (registerResult, error) {
			_, err := s.g.RegisterDevice(s.ctx, name)
			return registerResult{err: err}, nil
		})
	if err != nil {
		return nil, err
	}
	if res.err != nil {
		if s.stopped() {
			return nil, res.err
		}
		gaba.GetLogger().Error("device registration failed", "error", res.err)
		return Outcome{Kind: OutcomeFailed, Err: res.err, DeviceName: name}, nil
	}
	return Outcome{Kind: OutcomeRegistered, DeviceName: name}, nil
}

func (s *screens) registerFailed(input any) (any, error) {
	in := outcomeOf(input)
	kind, err := choose(causeMessage(grout.CauseOf(in.Err), s.hostURL()), []choice{
		{label: localize("button_retry", "Retry"), kind: OutcomeRetry},
		{label: localize("button_back", "Back"), kind: OutcomeCancelled},
	}, OutcomeCancelled)
	if err != nil {
		return nil, err
	}
	return Outcome{Kind: kind, DeviceName: in.DeviceName}, nil
}
