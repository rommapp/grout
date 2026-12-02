package ui

import (
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

func (s *screens) signIn(input any) (any, error) {
	name := s.deviceName(outcomeOf(input))
	items := []gaba.ItemWithOptions{
		{
			Item: gaba.MenuItem{Text: localize("login_auth_method", "Auth Method")},
			Options: []gaba.Option{
				{DisplayName: localize("login_auth_device_pairing", "Pair with Another Device"), Value: OutcomePair},
				{DisplayName: localize("login_auth_pairing_code", "Pairing Code"), Value: OutcomeCode},
			},
		},
		{
			Item: gaba.MenuItem{Text: localize("login_device_name", "Device Name")},
			Options: []gaba.Option{
				{
					Type:           gaba.OptionTypeKeyboard,
					DisplayName:    name,
					KeyboardPrompt: name,
					Value:          name,
				},
			},
		},
		{
			Item: gaba.MenuItem{Text: localize("login_change_server", "Change Server Address")},
			Options: []gaba.Option{
				{Type: gaba.OptionTypeClickable, Value: OutcomeChangeServer},
			},
		},
	}
	result, err := gaba.OptionsList(localize("login_auth_title", "Authentication"), gaba.OptionListSettings{
		FooterHelpItems: []gaba.FooterHelpItem{
			footerBack(),
			footerCycle(),
			footerItem(icons.Start, "button_login", "Login"),
		},
	}, items)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeCancelled, DeviceName: name}, nil
	}
	if err != nil {
		return nil, err
	}
	fields := result.Items
	if typed, _ := fields[1].Options[0].Value.(string); strings.TrimSpace(typed) != "" {
		name = strings.TrimSpace(typed)
	}
	if result.Action == gaba.ListActionSelected {
		return Outcome{Kind: OutcomeChangeServer, DeviceName: name}, nil
	}
	kind, _ := fields[0].Options[fields[0].SelectedOption].Value.(OutcomeKind)
	if kind == "" {
		kind = OutcomePair
	}
	return Outcome{Kind: kind, DeviceName: name}, nil
}
