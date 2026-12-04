package ui

import (
	"context"
	"errors"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
)

type addressHarness struct {
	forms  []config.Host
	checks []config.Host
	moved  []config.Host
	set    []config.Host
	shown  []string
}

func stubAddress(t *testing.T, edits []config.Host, check grout.HostCheck, checkErr error, formErr error) *addressHarness {
	t.Helper()
	h := &addressHarness{}
	prevForm, prevCheck, prevMove, prevSet, prevShow, prevValidate := drawServerFormFn, checkHost, moveHost, setHost, showAdvancedMessage, validateHost
	t.Cleanup(func() {
		drawServerFormFn, checkHost, moveHost, setHost, showAdvancedMessage, validateHost = prevForm, prevCheck, prevMove, prevSet, prevShow, prevValidate
	})
	validateHost = func(s *screens, host config.Host) processed[grout.HostCheck] {
		value, err := checkHost(s.g, context.Background(), host)
		return processed[grout.HostCheck]{value: value, err: err, done: true}
	}
	drawServerFormFn = func(host config.Host, root bool) (config.Host, error) {
		h.forms = append(h.forms, host)
		if root {
			t.Error("form drawn as root")
		}
		if formErr != nil {
			return host, formErr
		}
		i := len(h.forms) - 1
		if i >= len(edits) {
			return host, gaba.ErrCancelled
		}
		return edits[i], nil
	}
	checkHost = func(g *grout.Grout, ctx context.Context, host config.Host) (grout.HostCheck, error) {
		h.checks = append(h.checks, host)
		return check, checkErr
	}
	moveHost = func(g *grout.Grout, host config.Host) error {
		h.moved = append(h.moved, host)
		return nil
	}
	setHost = func(g *grout.Grout, host config.Host) error {
		h.set = append(h.set, host)
		return nil
	}
	showAdvancedMessage = func(text string, _ gaba.FooterHelpItem) { h.shown = append(h.shown, text) }
	return h
}

var editedHost = config.Host{RootURI: "https://new.example", Port: 8443}

func TestServerAddressKeepsSignIn(t *testing.T) {
	s := testScreens(t)
	h := stubAddress(t, []config.Host{editedHost}, grout.HostCheck{SignInAccepted: true}, nil, nil)
	kind, err := s.changeServerAddress()
	if err != nil || kind != "" {
		t.Fatalf("kind = %q err = %v", kind, err)
	}
	if len(h.moved) != 1 || h.moved[0] != editedHost || len(h.set) != 0 {
		t.Errorf("moved = %v set = %v", h.moved, h.set)
	}
}

func TestServerAddressNewSignIn(t *testing.T) {
	s := testScreens(t)
	h := stubAddress(t, []config.Host{editedHost}, grout.HostCheck{}, nil, nil)
	kind, err := s.changeServerAddress()
	if err != nil || kind != OutcomeSignedOut {
		t.Fatalf("kind = %q err = %v", kind, err)
	}
	if len(h.set) != 1 || h.set[0] != editedHost || len(h.moved) != 0 {
		t.Errorf("moved = %v set = %v", h.moved, h.set)
	}
}

func TestServerAddressFailedCheckSavesNothing(t *testing.T) {
	s := testScreens(t)
	failure := &grout.Error{Code: grout.CodeServerUnreachable, Cause: romm.CauseRefused, Err: errors.New("refused")}
	h := stubAddress(t, []config.Host{editedHost}, grout.HostCheck{}, failure, nil)
	kind, err := s.changeServerAddress()
	if err != nil || kind != "" {
		t.Fatalf("kind = %q err = %v", kind, err)
	}
	if len(h.moved) != 0 || len(h.set) != 0 {
		t.Errorf("moved = %v set = %v", h.moved, h.set)
	}
	want := causeMessage(romm.CauseRefused, editedHost.URL())
	if len(h.shown) != 1 || h.shown[0] != want {
		t.Errorf("shown = %q, want %q", h.shown, want)
	}
	if len(h.forms) != 2 || h.forms[1] != editedHost {
		t.Errorf("forms = %v", h.forms)
	}
}

func TestServerAddressCancel(t *testing.T) {
	s := testScreens(t)
	h := stubAddress(t, nil, grout.HostCheck{}, nil, gaba.ErrCancelled)
	kind, err := s.changeServerAddress()
	if err != nil || kind != "" {
		t.Fatalf("kind = %q err = %v", kind, err)
	}
	if len(h.checks) != 0 || len(h.moved) != 0 || len(h.set) != 0 {
		t.Errorf("checks = %v moved = %v set = %v", h.checks, h.moved, h.set)
	}
}

func TestHostCheckMessage(t *testing.T) {
	host := "https://new.example"
	badRequest := &grout.Error{Code: grout.CodeBadRequest, Err: errors.New("x")}
	cases := map[string]struct {
		err  error
		want string
	}{
		"unreachable": {&grout.Error{Code: grout.CodeServerUnreachable, Cause: romm.CauseTimeout, Err: errors.New("x")}, causeMessage(romm.CauseTimeout, host)},
		"forbidden":   {&grout.Error{Code: grout.CodeForbidden, Err: errors.New("x")}, causeMessage(romm.CauseForbidden, host)},
		"too old":     {&grout.Error{Code: grout.CodeServerTooOld, Err: errors.New("x")}, tooOldMessage("4.0.0")},
		"bad request": {badRequest, setHostMessage(badRequest)},
		"other":       {errors.New("x"), unexpectedMessage()},
	}
	for name, c := range cases {
		if got := hostCheckMessage(c.err, host, "4.0.0"); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestServerAddressRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenSettings}, stack)
	tbl.transition(ScreenSettings, Outcome{Kind: OutcomeOpenAdvanced}, stack)
	next, _ := tbl.transition(ScreenAdvanced, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}

func TestSignedOutOn(t *testing.T) {
	s := testScreens(t)
	if s.signedOutOn(&grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}) != OutcomeSignedOut {
		t.Error("401 should sign out")
	}
	for _, err := range []error{nil, &grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")}} {
		if s.signedOutOn(err) != "" {
			t.Errorf("%v should not sign out", err)
		}
	}
}

func TestAdvancedFlowsSignOutOn401(t *testing.T) {
	unauthorized := &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}
	s := testScreens(t)
	shown := stubConfirm(t)
	if s.finishPreload(grout.CoverSyncResult{}, unauthorized) != OutcomeSignedOut {
		t.Error("preload should sign out")
	}
	if s.finishRebuild(cacheScopeAll, unauthorized) != OutcomeSignedOut {
		t.Error("rebuild should sign out")
	}
	if len(*shown) != 0 {
		t.Errorf("shown = %+v", *shown)
	}
}
