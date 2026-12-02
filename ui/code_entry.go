package ui

import (
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
)

type exchangeResult struct {
	login grout.LoginResult
	err   error
}

func (s *screens) codeEntry(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	typed, err := gaba.Keyboard("", localize("login_pairing_code", "Pairing Code"))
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
	res, err := gaba.ProcessMessage(localize("login_validating", "Logging in..."), gaba.ProcessMessageOptions{},
		func() (exchangeResult, error) {
			login, err := s.g.ExchangeCode(s.ctx, code)
			return exchangeResult{login: login, err: err}, nil
		})
	if err != nil {
		return nil, err
	}
	if res.err != nil {
		return s.exchangeFailed(res.err, name)
	}
	if res.login.DeviceID == "" {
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
		showMessage(unexpectedMessage())
	}
	return Outcome{Kind: OutcomeRetry, DeviceName: name}, nil
}
