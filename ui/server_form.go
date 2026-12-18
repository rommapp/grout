package ui

import (
	"errors"
	"strconv"
	"strings"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

const (
	schemeHTTP  = "http://"
	schemeHTTPS = "https://"
)

var notify = showMessage

func (s *screens) serverForm(input any) (any, error) {
	in := outcomeOf(input)
	root := serverFormIsRoot(in)
	if in.Kind == OutcomeApplied {
		gaba.GetLogger().Debug("No RomM Host Configured, starting login flow")
	}
	var host config.Host
	if cfg := s.g.Settings(); len(cfg.Hosts) > 0 {
		host = cfg.Hosts[0]
	}
	for {
		edited, err := drawServerFormFn(host, root)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeCancelled}, nil
		}
		if err != nil {
			return nil, err
		}
		host = edited
		res := validateHost(s, edited)
		if s.stopped() {
			return nil, s.ctx.Err()
		}
		if !res.done {
			return Outcome{Kind: OutcomeQuit}, nil
		}
		if res.err != nil {
			gaba.GetLogger().Error("server check failed", "error", res.err)
			notify(hostCheckMessage(res.err, edited.URL(), res.value.ServerVersion))
			continue
		}
		if res.value.SignInAccepted {
			if err := moveHost(s.g, edited); err != nil {
				notify(flowErrorMessage(err, edited.URL()))
				continue
			}
			return Outcome{Kind: OutcomeRetry}, nil
		}
		if err := setHost(s.g, edited); err != nil {
			notify(setHostMessage(err))
			continue
		}
		return Outcome{Kind: OutcomeSaved}, nil
	}
}

func drawServerForm(host config.Host, root bool) (config.Host, error) {
	usesHTTPS := strings.HasPrefix(host.RootURI, schemeHTTPS)
	skipVisible := &atomic.Bool{}
	skipVisible.Store(usesHTTPS)
	hostname := removeScheme(host.RootURI)
	port := ""
	if host.Port != 0 {
		port = strconv.Itoa(host.Port)
	}
	items := []gaba.ItemWithOptions{
		{
			Item: gaba.MenuItem{Text: localize("login_protocol", "Protocol")},
			Options: []gaba.Option{
				{
					DisplayName: localize("login_protocol_http", "HTTP"),
					Value:       schemeHTTP,
					OnUpdate:    func(any) { skipVisible.Store(false) },
				},
				{
					DisplayName: localize("login_protocol_https", "HTTPS"),
					Value:       schemeHTTPS,
					OnUpdate:    func(any) { skipVisible.Store(true) },
				},
			},
			SelectedOption: boolIndex(usesHTTPS),
		},
		{
			Item: gaba.MenuItem{Text: localize("login_hostname", "Hostname")},
			Options: []gaba.Option{
				{
					Type:           gaba.OptionTypeKeyboard,
					KeyboardLayout: gaba.KeyboardLayoutURL,
					URLShortcuts: []gaba.URLShortcut{
						{Value: "romm.", SymbolValue: "romm."},
						{Value: ".com", SymbolValue: ".com"},
						{Value: ".org", SymbolValue: ".org"},
						{Value: ".net", SymbolValue: ".net"},
						{Value: ".local", SymbolValue: ".ts.net"},
					},
					DisplayName:    hostname,
					KeyboardPrompt: hostname,
					Value:          hostname,
				},
			},
		},
		{
			Item: gaba.MenuItem{Text: localize("login_port", "Port (optional)")},
			Options: []gaba.Option{
				{
					Type:           gaba.OptionTypeKeyboard,
					KeyboardLayout: gaba.KeyboardLayoutNumeric,
					DisplayName:    port,
					KeyboardPrompt: port,
					Value:          port,
				},
			},
		},
		{
			Item: gaba.MenuItem{Text: localize("login_ssl_certificates", "SSL Certificates")},
			Options: []gaba.Option{
				{DisplayName: localize("login_ssl_verify", "Verify"), Value: false},
				{DisplayName: localize("login_ssl_skip", "Skip Verification"), Value: true},
			},
			SelectedOption: boolIndex(host.InsecureSkipVerify),
			VisibleWhen:    skipVisible,
		},
	}
	result, err := gaba.OptionsList(localize("login_server_title", "Server"), gaba.OptionListSettings{
		FooterHelpItems: serverFormFooter(root),
	}, items)
	if err != nil {
		return host, err
	}
	fields := result.Items
	scheme, _ := fields[0].Options[fields[0].SelectedOption].Value.(string)
	typed, _ := fields[1].Options[fields[1].SelectedOption].Value.(string)
	portText, _ := fields[2].Options[fields[2].SelectedOption].Value.(string)
	skip, _ := fields[3].Options[fields[3].SelectedOption].Value.(bool)
	updated := host
	updated.RootURI = scheme + removeScheme(strings.TrimSpace(typed))
	updated.Port, _ = strconv.Atoi(strings.TrimSpace(portText))
	updated.InsecureSkipVerify = scheme == schemeHTTPS && skip
	return updated, nil
}

func serverFormFooter(root bool) []gaba.FooterHelpItem {
	leave := footerBack()
	if root {
		leave = footerItem("B", "button_quit", "Quit")
	}
	return []gaba.FooterHelpItem{leave, footerCycle(), footerItem(icons.Start, "button_continue", "Continue")}
}

func setHostMessage(err error) string {
	if grout.CodeOf(err) == grout.CodeBadRequest {
		return localize("login_error_bad_address", "That is not a valid server address.\nPlease check the hostname is correct.")
	}
	return unexpectedMessage()
}

func removeScheme(raw string) string {
	if after, ok := strings.CutPrefix(raw, schemeHTTPS); ok {
		return after
	}
	if after, ok := strings.CutPrefix(raw, schemeHTTP); ok {
		return after
	}
	return raw
}

func boolIndex(b bool) int {
	if b {
		return 1
	}
	return 0
}

func serverFormIsRoot(in Outcome) bool {
	return in.Kind == OutcomeCancelled
}
