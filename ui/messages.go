package ui

import (
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
)

func causeMessage(c romm.Cause, host string) string {
	data := map[string]any{"Host": host}
	switch c {
	case romm.CauseNoNetwork:
		return localizeWith("startup_cause_no_network",
			"No network connection to reach {{.Host}}!\nPlease check that Wi-Fi is on and connected.", data)
	case romm.CauseUnresolved:
		return localizeWith("startup_cause_unresolved",
			"Could not resolve {{.Host}}!\nPlease check the address is correct.", data)
	case romm.CauseRefused:
		return localizeWith("startup_cause_refused",
			"Could not connect to {{.Host}}!\nPlease check the server is running and the port is correct.", data)
	case romm.CauseTimeout:
		return localizeWith("startup_cause_timeout",
			"Connection to {{.Host}} timed out!\nPlease check your network connection.", data)
	case romm.CauseCertificate:
		return localizeWith("startup_cause_certificate",
			"The certificate for {{.Host}} could not be verified.\nTurn on Skip certificate verification on the server form to connect anyway.", data)
	case romm.CauseNotRomm:
		return localizeWith("startup_cause_not_romm",
			"{{.Host}} answered, but it is not RomM.\nPlease check the address and protocol.", data)
	case romm.CauseServerError:
		return localizeWith("startup_cause_server_error",
			"RomM at {{.Host}} had a server error!\nPlease check the RomM server logs.", data)
	case romm.CauseForbidden:
		return localize("startup_error_forbidden", "Access forbidden!\nCheck your server permissions.")
	}
	return localizeWith("startup_cause_unknown", "Could not reach RomM at {{.Host}}", data)
}

func tooOldMessage(found string) string {
	return localizeWith("startup_error_too_old",
		"This RomM server is version {{.Version}}.\nGrout v3 needs a RomM server with save channels.",
		map[string]any{"Version": found})
}

func unexpectedMessage() string {
	return localize("login_error_unexpected", "Something unexpected happened!\nCheck the logs for more info.")
}

func (s *screens) unreachable(input any) (any, error) {
	in := outcomeOf(input)
	cause, host := in.Startup.Cause, in.Startup.Host
	if in.Err != nil {
		cause = grout.CauseOf(in.Err)
		host = ""
	}
	if host == "" {
		host = s.hostURL()
	}
	kind, err := choose(causeMessage(cause, host), []choice{
		{label: localize("startup_error_action_retry", "Retry Connection"), kind: OutcomeRetry},
		{label: localize("login_change_server", "Change Server Address"), kind: OutcomeChangeServer},
		{label: localize("button_quit", "Quit"), kind: OutcomeQuit},
	}, OutcomeQuit)
	if err != nil {
		return nil, err
	}
	return Outcome{Kind: kind, DeviceName: in.DeviceName}, nil
}

func (s *screens) tooOld(input any) (any, error) {
	found := outcomeOf(input).Startup.ServerVersion
	_, err := gaba.ConfirmationMessage(tooOldMessage(found),
		[]gaba.FooterHelpItem{footerItem("A", "button_quit", "Quit")}, gaba.MessageOptions{})
	if err != nil && !errors.Is(err, gaba.ErrCancelled) {
		return nil, err
	}
	return Outcome{Kind: OutcomeQuit}, nil
}

type choice struct {
	label string
	kind  OutcomeKind
}

func choose(message string, choices []choice, back OutcomeKind) (OutcomeKind, error) {
	options := make([]gaba.SelectionOption, len(choices))
	for i, c := range choices {
		options[i] = gaba.SelectionOption{DisplayName: c.label, Value: c.kind}
	}
	res, err := gaba.SelectionMessage(message, options, []gaba.FooterHelpItem{footerSelect()}, gaba.SelectionMessageSettings{})
	if errors.Is(err, gaba.ErrCancelled) {
		return back, nil
	}
	if err != nil {
		return "", err
	}
	kind, _ := res.SelectedValue.(OutcomeKind)
	if kind == "" {
		return back, nil
	}
	return kind, nil
}

func countLine(id, fallback string, n int) string {
	return localizeWith(id, fallback, map[string]any{"Count": n})
}

func resultMessage(lines []string, failed int) string {
	if failed > 0 {
		lines = append(lines,
			countLine("result_failed", "{{.Count}} failed", failed),
			localize("result_check_logs", "Check the logs for more info."))
	}
	return strings.Join(lines, "\n")
}
