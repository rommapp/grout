package ui

import (
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	buttons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

func (s *screens) home(any) (any, error) {
	username := ""
	if cfg := s.g.Settings(); len(cfg.Hosts) > 0 {
		username = cfg.Hosts[0].Username
	}
	message := localizeWith("home_signed_in", "Signed in to {{.Host}}", map[string]any{"Host": s.hostURL()})
	if username != "" {
		message = localizeWith("home_signed_in_as", "Signed in as {{.User}}\non {{.Host}}",
			map[string]any{"User": username, "Host": s.hostURL()})
	}
	kind, err := choose(message, []choice{
		{label: localize("button_sign_out", "Sign out"), kind: OutcomeSignOut},
		{label: localize("button_quit", "Quit"), kind: OutcomeQuit},
	}, OutcomeQuit)
	if err != nil {
		return nil, err
	}
	return Outcome{Kind: kind}, nil
}

func (s *screens) signOutConfirm(any) (any, error) {
	_, err := gaba.ConfirmationMessage(
		localize("sign_out_confirm_message", "Are you sure you want to sign out?"),
		[]gaba.FooterHelpItem{
			footerCancel(),
			footerItem("X", "button_confirm", "Confirm"),
		},
		gaba.MessageOptions{ConfirmButton: buttons.VirtualButtonX},
	)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeCancelled}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.g.Logout(); err != nil {
		gaba.GetLogger().Error("sign out failed", "error", err)
		showMessage(unexpectedMessage())
		return Outcome{Kind: OutcomeCancelled}, nil
	}
	return Outcome{Kind: OutcomeConfirmed}, nil
}
