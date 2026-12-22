package ui

import (
	"context"
	"errors"
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
)

type signInHarness struct {
	drawn      []signInForm
	exchanged  []string
	registered []string
	shown      []string
}

type signInStub struct {
	forms       []signInForm
	exchange    []grout.LoginResult
	exchangeErr []error
	registerErr []error
	ready       bool
	mapped      bool
}

func stubSignIn(t *testing.T, st signInStub) *signInHarness {
	t.Helper()
	h := &signInHarness{}
	prevDraw, prevExchange, prevRegister, prevReady, prevMapped, prevNotify, prevRun := drawSignInFn, exchangeCode, registerDevice, libraryReady, hasMappings, notify, runSignIn
	t.Cleanup(func() {
		drawSignInFn, exchangeCode, registerDevice, libraryReady, hasMappings, notify, runSignIn = prevDraw, prevExchange, prevRegister, prevReady, prevMapped, prevNotify, prevRun
	})
	drawSignInFn = func(f signInForm) (signInForm, error) {
		h.drawn = append(h.drawn, f)
		i := len(h.drawn) - 1
		if i >= len(st.forms) {
			return f, gaba.ErrCancelled
		}
		return st.forms[i], nil
	}
	exchangeCode = func(_ *grout.Grout, _ context.Context, code string) (grout.LoginResult, error) {
		h.exchanged = append(h.exchanged, code)
		i := len(h.exchanged) - 1
		var res grout.LoginResult
		if i < len(st.exchange) {
			res = st.exchange[i]
		}
		if i < len(st.exchangeErr) {
			return res, st.exchangeErr[i]
		}
		return res, nil
	}
	registerDevice = func(_ *grout.Grout, _ context.Context, name string) (grout.DeviceInfo, error) {
		h.registered = append(h.registered, name)
		i := len(h.registered) - 1
		if i < len(st.registerErr) {
			return grout.DeviceInfo{}, st.registerErr[i]
		}
		return grout.DeviceInfo{}, nil
	}
	libraryReady = func(*grout.Grout, context.Context) (bool, error) { return st.ready, nil }
	hasMappings = func(*grout.Grout) bool { return st.mapped }
	notify = func(text string) { h.shown = append(h.shown, text) }
	runSignIn = func(s *screens, call func(context.Context) (OutcomeKind, error)) processed[OutcomeKind] {
		kind, err := call(context.Background())
		return processed[OutcomeKind]{value: kind, err: err, done: true}
	}
	return h
}

func codeForm(code string) signInForm {
	return signInForm{Method: authMethodCode, DeviceName: "Handheld", Code: code}
}

func TestSignInCodeLoginRegistersWhenNoDevice(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{forms: []signInForm{codeForm("ABCD")}, ready: true, mapped: true})
	out, err := s.signIn(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeReady {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(h.exchanged, []string{"ABCD"}) || !reflect.DeepEqual(h.registered, []string{"Handheld"}) {
		t.Errorf("exchanged %v registered %v", h.exchanged, h.registered)
	}
}

func TestSignInCodeLoginSkipsRegistrationWithDevice(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{
		forms:    []signInForm{codeForm("ABCD")},
		exchange: []grout.LoginResult{{DeviceID: "d1"}},
		ready:    true, mapped: true,
	})
	if _, err := s.signIn(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if len(h.registered) != 0 {
		t.Errorf("registered %v", h.registered)
	}
}

func TestSignInNextStep(t *testing.T) {
	cases := []struct {
		mapped, ready bool
		want          OutcomeKind
	}{
		{false, false, OutcomeNeedsMapping},
		{false, true, OutcomeNeedsMapping},
		{true, false, OutcomeNeedsRefresh},
		{true, true, OutcomeReady},
	}
	for _, c := range cases {
		s := testScreens(t)
		stubSignIn(t, signInStub{
			forms:    []signInForm{codeForm("ABCD")},
			exchange: []grout.LoginResult{{DeviceID: "d1"}},
			ready:    c.ready, mapped: c.mapped,
		})
		out, err := s.signIn(Outcome{})
		if err != nil {
			t.Fatal(err)
		}
		if out.(Outcome).Kind != c.want {
			t.Errorf("mapped=%v ready=%v outcome = %v, want %s", c.mapped, c.ready, out, c.want)
		}
	}
}

func TestSignInEmptyCodeStaysOnForm(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{forms: []signInForm{codeForm("  ")}})
	if _, err := s.signIn(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.shown, []string{"Enter the pairing code from your RomM profile."}) {
		t.Errorf("shown %v", h.shown)
	}
	if len(h.exchanged) != 0 || len(h.drawn) != 2 || h.drawn[1] != codeForm("  ") {
		t.Errorf("exchanged %v drawn %+v", h.exchanged, h.drawn)
	}
}

func TestSignInExchangeErrorsStayOnForm(t *testing.T) {
	cases := map[grout.Code]func(s *screens) string{
		grout.CodeInvalidCode:       func(*screens) string { return "Invalid or expired pairing code.\nPlease try again." },
		grout.CodeRateLimited:       func(*screens) string { return "Too many attempts!\nPlease wait a moment and try again." },
		grout.CodeServerUnreachable: func(s *screens) string { return causeMessage(romm.CauseRefused, s.hostURL()) },
		grout.CodeForbidden:         func(s *screens) string { return causeMessage(romm.CauseForbidden, s.hostURL()) },
	}
	for code, want := range cases {
		t.Run(string(code), func(t *testing.T) {
			s := testScreens(t)
			h := stubSignIn(t, signInStub{
				forms:       []signInForm{codeForm("ABCD")},
				exchangeErr: []error{&grout.Error{Code: code, Err: errors.New("x"), Cause: romm.CauseRefused}},
			})
			out, err := s.signIn(Outcome{})
			if err != nil {
				t.Fatal(err)
			}
			if out.(Outcome).Kind != OutcomeCancelled {
				t.Errorf("outcome = %v", out)
			}
			if !reflect.DeepEqual(h.shown, []string{want(s)}) {
				t.Errorf("shown %q", h.shown)
			}
			if len(h.drawn) != 2 || h.drawn[1] != codeForm("ABCD") {
				t.Errorf("drawn %+v", h.drawn)
			}
		})
	}
}

func TestSignInRegisterFailureStaysOnForm(t *testing.T) {
	s := testScreens(t)
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down"), Cause: romm.CauseTimeout}
	h := stubSignIn(t, signInStub{
		forms:       []signInForm{codeForm("ABCD"), codeForm("ABCD")},
		registerErr: []error{unreachable},
		ready:       true, mapped: true,
	})
	out, err := s.signIn(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeReady {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(h.shown, []string{causeMessage(romm.CauseTimeout, s.hostURL())}) {
		t.Errorf("shown %q", h.shown)
	}
	if h.drawn[1] != codeForm("ABCD") {
		t.Errorf("redrawn with %+v", h.drawn[1])
	}
	if len(h.exchanged) != 1 || len(h.registered) != 2 {
		t.Errorf("exchanged %v registered %v", h.exchanged, h.registered)
	}
}

func TestSignInPairReturnsPair(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{forms: []signInForm{{Method: authMethodPair, DeviceName: "Handheld"}}})
	out, err := s.signIn(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(Outcome); got.Kind != OutcomePair || got.DeviceName != "Handheld" {
		t.Errorf("outcome = %+v", got)
	}
	if len(h.exchanged) != 0 {
		t.Errorf("exchanged %v", h.exchanged)
	}
}

func TestSignInBlankDeviceNameUsesDefault(t *testing.T) {
	s := testScreens(t)
	stubSignIn(t, signInStub{forms: []signInForm{{Method: authMethodPair, DeviceName: "  "}}})
	out, err := s.signIn(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if got := out.(Outcome).DeviceName; got != s.g.DefaultDeviceName() {
		t.Errorf("device name = %q", got)
	}
}

func TestSignInStartsFromIncomingDeviceName(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{})
	if _, err := s.signIn(Outcome{Kind: OutcomeFailed, DeviceName: "Kept"}); err != nil {
		t.Fatal(err)
	}
	if h.drawn[0].DeviceName != "Kept" || h.drawn[0].Method != authMethodPair {
		t.Errorf("first form %+v", h.drawn[0])
	}
}

func TestExchangeFailureMessageForbidden(t *testing.T) {
	err := &grout.Error{Code: grout.CodeForbidden, Err: errors.New("forbidden")}
	want := "Access forbidden!\nCheck your server permissions."
	if got := signInFailureMessage(err, "https://romm.example"); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}

func TestSignInNewCodeExchangesAgain(t *testing.T) {
	s := testScreens(t)
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down"), Cause: romm.CauseTimeout}
	h := stubSignIn(t, signInStub{
		forms:       []signInForm{codeForm("ABCD"), codeForm("WXYZ")},
		registerErr: []error{unreachable},
		ready:       true, mapped: true,
	})
	if _, err := s.signIn(Outcome{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.exchanged, []string{"ABCD", "WXYZ"}) {
		t.Errorf("exchanged %v", h.exchanged)
	}
}

func TestSignInRegistersBeforeFormWhenOnlyRegistrationIsMissing(t *testing.T) {
	s := testScreens(t)
	h := stubSignIn(t, signInStub{ready: true, mapped: true})
	out, err := s.signIn(Outcome{Kind: OutcomeNeedsRegistration})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeReady {
		t.Errorf("outcome = %v", out)
	}
	if len(h.drawn) != 0 || len(h.exchanged) != 0 || !reflect.DeepEqual(h.registered, []string{s.g.DefaultDeviceName()}) {
		t.Errorf("drawn %d exchanged %v registered %v", len(h.drawn), h.exchanged, h.registered)
	}
}

func TestSignInRegistrationOnlyFailureShowsForm(t *testing.T) {
	s := testScreens(t)
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down"), Cause: romm.CauseTimeout}
	h := stubSignIn(t, signInStub{registerErr: []error{unreachable}})
	out, err := s.signIn(Outcome{Kind: OutcomeNeedsRegistration})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeCancelled || len(h.drawn) != 1 || len(h.shown) != 1 {
		t.Errorf("outcome %v drawn %d shown %v", out, len(h.drawn), h.shown)
	}
}

func TestSignInQuitDuringSpinnerQuits(t *testing.T) {
	s := testScreens(t)
	stubSignIn(t, signInStub{forms: []signInForm{codeForm("ABCD"), codeForm("ABCD")}})
	runSignIn = func(*screens, func(context.Context) (OutcomeKind, error)) processed[OutcomeKind] {
		return processed[OutcomeKind]{}
	}
	out, err := s.signIn(Outcome{})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeQuit {
		t.Errorf("outcome = %v", out)
	}
}

func TestAuthMethods(t *testing.T) {
	if got := authMethods(); !reflect.DeepEqual(got, []authMethod{authMethodPair, authMethodCode}) {
		t.Errorf("methods = %v", got)
	}
}

func TestSignInFooterHidesLoginWithoutACode(t *testing.T) {
	help := func(form signInForm) []string {
		var out []string
		for _, f := range signInFooter(signInItems(form), 0) {
			out = append(out, f.HelpText)
		}
		return out
	}
	cases := []struct {
		name string
		form signInForm
		want []string
	}{
		{"pair", signInForm{Method: authMethodPair}, []string{"Back", "Cycle", "Login"}},
		{"code missing", signInForm{Method: authMethodCode}, []string{"Back", "Cycle"}},
		{"code blank", signInForm{Method: authMethodCode, Code: "   "}, []string{"Back", "Cycle"}},
		{"code entered", signInForm{Method: authMethodCode, Code: "ABCD"}, []string{"Back", "Cycle", "Login"}},
	}
	for _, c := range cases {
		if got := help(c.form); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: footer %v want %v", c.name, got, c.want)
		}
	}
	items := signInItems(signInForm{Method: authMethodPair})
	items[0].SelectedOption = 1
	if got := signInFooter(items, 0); len(got) != 2 {
		t.Errorf("switched to code without one: %d items", len(got))
	}
}
