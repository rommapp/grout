package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
)

func (s *screens) registering(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	res := process(s.ctx, localize("login_registering", "Registering this device..."), gaba.ProcessMessageOptions{},
		func(ctx context.Context) (grout.DeviceInfo, error) {
			return s.g.RegisterDevice(ctx, name)
		})
	if !res.done || s.cancelledCall(res.err) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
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
