package ui

import (
	"context"
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
)

func (s *screens) codeEntry(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	typed, err := gaba.Keyboard("", localize("help_exit_text", "Press any button to close help"))
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if err != nil {
		return nil, err
	}
	code := strings.TrimSpace(typed.Text)
	if code == "" {
		showMessage(localize("login_error_no_code", "Enter the pairing code from your RomM profile."))
		return Outcome{Kind: OutcomeRetry, DeviceName: name}, nil
	}
	res := process(s.ctx, localize("login_validating", "Logging in..."), gaba.ProcessMessageOptions{},
		func(ctx context.Context) (grout.LoginResult, error) {
			return s.g.ExchangeCode(ctx, code)
		})
	if !res.done || s.cancelledCall(res.err) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if res.err != nil {
		return s.exchangeFailed(res.err, name)
	}
	if res.value.DeviceID == "" {
		return Outcome{Kind: OutcomeNeedsRegistration, DeviceName: name}, nil
	}
	return Outcome{Kind: OutcomeSignedIn, DeviceName: name}, nil
}

func (s *screens) exchangeFailed(err error, name string) (any, error) {
	if s.stopped() {
		return nil, err
	}
	switch grout.CodeOf(err) {
	case grout.CodeServerUnreachable:
		return Outcome{Kind: OutcomeUnreachable, Err: err, DeviceName: name}, nil
	case grout.CodeInvalidCode:
		showMessage(localize("login_error_invalid_code", "Invalid or expired pairing code.\nPlease try again."))
	case grout.CodeRateLimited:
		showMessage(localize("login_error_rate_limited", "Too many attempts!\nPlease wait a moment and try again."))
	default:
		gaba.GetLogger().Error("pairing code sign-in failed", "error", err)
		showMessage(exchangeFailureMessage(err, s.hostURL()))
	}
	return Outcome{Kind: OutcomeRetry, DeviceName: name}, nil
}

func exchangeFailureMessage(err error, host string) string {
	if grout.CodeOf(err) == grout.CodeForbidden {
		return causeMessage(romm.CauseForbidden, host)
	}
	return unexpectedMessage()
}
