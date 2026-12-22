package ui

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
)

type authMethod string

const (
	authMethodPair authMethod = "pair"
	authMethodCode authMethod = "code"
)

func authMethods() []authMethod {
	return []authMethod{authMethodPair, authMethodCode}
}

type signInForm struct {
	Method     authMethod
	DeviceName string
	Code       string
}

var (
	drawSignInFn   = drawSignIn
	exchangeCode   = (*grout.Grout).ExchangeCode
	registerDevice = (*grout.Grout).RegisterDevice
	libraryReady   = (*grout.Grout).LibraryReady
	hasMappings    = func(g *grout.Grout) bool { return len(g.Settings().DirectoryMappings) > 0 }
	runSignIn      = (*screens).runSignIn
)

func (s *screens) runSignIn(call func(context.Context) (OutcomeKind, error)) processed[OutcomeKind] {
	return process(s.ctx, localize("login_validating", "Logging in..."), gaba.ProcessMessageOptions{}, call)
}

func signInItems(form signInForm) []gaba.ItemWithOptions {
	pairing := form.Method != authMethodCode
	deviceVisible := &atomic.Bool{}
	deviceVisible.Store(pairing)
	codeVisible := &atomic.Bool{}
	codeVisible.Store(!pairing)
	return []gaba.ItemWithOptions{
		{
			Item: gaba.MenuItem{Text: localize("login_auth_method", "Auth Method")},
			Options: []gaba.Option{
				{
					DisplayName: localize("login_auth_device_pairing", "Pair with Another Device"),
					Value:       authMethodPair,
					OnUpdate: func(any) {
						deviceVisible.Store(true)
						codeVisible.Store(false)
					},
				},
				{
					DisplayName: localize("login_auth_pairing_code", "Pairing Code"),
					Value:       authMethodCode,
					OnUpdate: func(any) {
						deviceVisible.Store(false)
						codeVisible.Store(true)
					},
				},
			},
			SelectedOption: boolIndex(!pairing),
		},
		{
			Item: gaba.MenuItem{Text: localize("login_device_name", "Device Name")},
			Options: []gaba.Option{
				{
					Type:           gaba.OptionTypeKeyboard,
					DisplayName:    form.DeviceName,
					KeyboardPrompt: form.DeviceName,
					Value:          form.DeviceName,
				},
			},
			VisibleWhen: deviceVisible,
		},
		{
			Item: gaba.MenuItem{Text: localize("login_pairing_code", "Pairing Code")},
			Options: []gaba.Option{
				{
					Type:           gaba.OptionTypeKeyboard,
					DisplayName:    form.Code,
					KeyboardPrompt: form.Code,
					Value:          form.Code,
				},
			},
			VisibleWhen: codeVisible,
		},
	}
}

func signInFooter(items []gaba.ItemWithOptions, _ int) []gaba.FooterHelpItem {
	footer := []gaba.FooterHelpItem{footerBack(), footerCycle()}
	method, _ := items[0].Options[items[0].SelectedOption].Value.(authMethod)
	code, _ := items[2].Options[0].Value.(string)
	if method != authMethodCode || strings.TrimSpace(code) != "" {
		footer = append(footer, footerItem(icons.Start, "button_login", "Login"))
	}
	return footer
}

func drawSignIn(form signInForm) (signInForm, error) {
	items := signInItems(form)
	result, err := gaba.OptionsList(localize("login_auth_title", "Authentication"), gaba.OptionListSettings{
		FooterHelpItems: signInFooter(items, 0),
		FooterFor:       signInFooter,
	}, items)
	if err != nil {
		return form, err
	}
	fields := result.Items
	out := form
	if m, ok := fields[0].Options[fields[0].SelectedOption].Value.(authMethod); ok {
		out.Method = m
	}
	out.DeviceName, _ = fields[1].Options[0].Value.(string)
	out.Code, _ = fields[2].Options[0].Value.(string)
	return out, nil
}

func (s *screens) signIn(input any) (any, error) {
	in := outcomeOf(input)
	form := signInForm{Method: authMethodPair, DeviceName: s.deviceName(in)}
	if in.Kind == OutcomeNeedsRegistration {
		name := form.DeviceName
		res := runSignIn(s, func(ctx context.Context) (OutcomeKind, error) {
			return s.finishSignIn(ctx, "", name)
		})
		if out, done, err := s.signInResult(res, name); done {
			return out, err
		}
	}
	exchanged := ""
	for {
		edited, err := drawSignInFn(form)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeCancelled, DeviceName: form.DeviceName}, nil
		}
		if err != nil {
			return nil, err
		}
		form = edited
		name := strings.TrimSpace(form.DeviceName)
		if name == "" {
			name = s.g.DefaultDeviceName()
		}
		if form.Method != authMethodCode {
			return Outcome{Kind: OutcomePair, DeviceName: name}, nil
		}
		code := strings.TrimSpace(form.Code)
		if code == "" {
			notify(localize("login_error_no_code", "Enter the pairing code from your RomM profile."))
			continue
		}
		res := runSignIn(s, func(ctx context.Context) (OutcomeKind, error) {
			if code == exchanged {
				return s.finishSignIn(ctx, "", name)
			}
			login, err := exchangeCode(s.g, ctx, code)
			if err != nil {
				return "", err
			}
			exchanged = code
			return s.finishSignIn(ctx, login.DeviceID, name)
		})
		if out, done, err := s.signInResult(res, name); done {
			return out, err
		}
	}
}

func (s *screens) signInResult(res processed[OutcomeKind], name string) (any, bool, error) {
	switch {
	case s.stopped():
		return nil, true, s.ctx.Err()
	case !res.done:
		return Outcome{Kind: OutcomeQuit}, true, nil
	case s.cancelledCall(res.err):
		return nil, false, nil
	case res.err != nil:
		gaba.GetLogger().Error("sign-in failed", "error", res.err)
		notify(signInFailureMessage(res.err, s.hostURL()))
		return nil, false, nil
	}
	return Outcome{Kind: res.value, DeviceName: name}, true, nil
}

func (s *screens) finishSignIn(ctx context.Context, deviceID, name string) (OutcomeKind, error) {
	if deviceID == "" {
		if _, err := registerDevice(s.g, ctx, name); err != nil {
			return "", err
		}
	}
	return s.nextAfterSignIn(ctx)
}

func (s *screens) nextAfterSignIn(ctx context.Context) (OutcomeKind, error) {
	mapped := hasMappings(s.g)
	if !mapped {
		return OutcomeNeedsMapping, nil
	}
	ready, err := libraryReady(s.g, ctx)
	if err != nil {
		return "", err
	}
	return launchOutcome(grout.StartupReady, ready, mapped), nil
}

func signInFailureMessage(err error, host string) string {
	switch grout.CodeOf(err) {
	case grout.CodeInvalidCode:
		return localize("login_error_invalid_code", "Invalid or expired pairing code.\nPlease try again.")
	case grout.CodeRateLimited:
		return localize("login_error_rate_limited", "Too many attempts!\nPlease wait a moment and try again.")
	case grout.CodeServerUnreachable:
		return causeMessage(grout.CauseOf(err), host)
	case grout.CodeForbidden:
		return causeMessage(romm.CauseForbidden, host)
	}
	return unexpectedMessage()
}
