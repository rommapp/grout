package ui

import (
	"context"
	"errors"
	"reflect"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func TestServerFormFooter(t *testing.T) {
	cases := []struct {
		name  string
		root  bool
		leave string
	}{
		{"root", true, "Quit"},
		{"not root", false, "Back"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := serverFormFooter(c.root)
			if len(got) != 3 {
				t.Fatalf("got %+v", got)
			}
			if got[0].ButtonName != "B" || got[0].HelpText != c.leave {
				t.Fatalf("first %+v", got[0])
			}
			if got[1].ButtonName != icons.LeftRight || got[1].HelpText != "Cycle" {
				t.Fatalf("second %+v", got[1])
			}
			if got[2].ButtonName != icons.Start || got[2].HelpText != "Continue" {
				t.Fatalf("third %+v", got[2])
			}
		})
	}
}

func TestServerFormIsRoot(t *testing.T) {
	cases := map[OutcomeKind]bool{
		OutcomeNoServer:     false,
		OutcomeApplied:      false,
		OutcomeCancelled:    true,
		OutcomeChangeServer: false,
	}
	for kind, want := range cases {
		if got := serverFormIsRoot(Outcome{Kind: kind}); got != want {
			t.Errorf("%s root = %v, want %v", kind, got, want)
		}
	}
}

type serverFormHarness struct {
	drawn  []config.Host
	roots  []bool
	checks []config.Host
	set    []config.Host
	moved  []config.Host
	shown  []string
}

func stubServerForm(t *testing.T, edits []config.Host, check grout.HostCheck, checkErrs []error) *serverFormHarness {
	t.Helper()
	h := &serverFormHarness{}
	prevForm, prevCheck, prevSet, prevMove, prevNotify, prevValidate := drawServerFormFn, checkHost, setHost, moveHost, notify, validateHost
	t.Cleanup(func() {
		drawServerFormFn, checkHost, setHost, moveHost, notify, validateHost = prevForm, prevCheck, prevSet, prevMove, prevNotify, prevValidate
	})
	moveHost = func(_ *grout.Grout, host config.Host) error {
		h.moved = append(h.moved, host)
		return nil
	}
	validateHost = func(s *screens, host config.Host) processed[grout.HostCheck] {
		value, err := checkHost(s.g, context.Background(), host)
		return processed[grout.HostCheck]{value: value, err: err, done: true}
	}
	drawServerFormFn = func(host config.Host, root bool) (config.Host, error) {
		h.drawn = append(h.drawn, host)
		h.roots = append(h.roots, root)
		i := len(h.drawn) - 1
		if i >= len(edits) {
			return host, gaba.ErrCancelled
		}
		return edits[i], nil
	}
	checkHost = func(_ *grout.Grout, _ context.Context, host config.Host) (grout.HostCheck, error) {
		h.checks = append(h.checks, host)
		i := len(h.checks) - 1
		if i < len(checkErrs) {
			return check, checkErrs[i]
		}
		return check, nil
	}
	setHost = func(_ *grout.Grout, host config.Host) error {
		h.set = append(h.set, host)
		return nil
	}
	notify = func(text string) { h.shown = append(h.shown, text) }
	return h
}

func TestServerFormFailedCheckStaysOnForm(t *testing.T) {
	s := testScreens(t)
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("down")}
	h := stubServerForm(t, []config.Host{editedHost}, grout.HostCheck{}, []error{unreachable})
	out, err := s.serverForm(Outcome{Kind: OutcomeApplied})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeCancelled {
		t.Errorf("outcome = %v", out)
	}
	if len(h.shown) != 1 || len(h.set) != 0 {
		t.Fatalf("shown %v set %v", h.shown, h.set)
	}
	if len(h.drawn) != 2 || !reflect.DeepEqual(h.drawn[1], editedHost) {
		t.Errorf("drawn %+v", h.drawn)
	}
}

func TestServerFormTooOldMessage(t *testing.T) {
	s := testScreens(t)
	tooOld := &grout.Error{Code: grout.CodeServerTooOld, Err: errors.New("old")}
	h := stubServerForm(t, []config.Host{editedHost}, grout.HostCheck{ServerVersion: "4.0.0"}, []error{tooOld})
	if _, err := s.serverForm(Outcome{Kind: OutcomeApplied}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.shown, []string{tooOldMessage("4.0.0")}) {
		t.Errorf("shown %v", h.shown)
	}
}

func TestServerFormSavesAfterCheck(t *testing.T) {
	s := testScreens(t)
	h := stubServerForm(t, []config.Host{editedHost}, grout.HostCheck{}, nil)
	out, err := s.serverForm(Outcome{Kind: OutcomeApplied})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeSaved {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(h.set, []config.Host{editedHost}) || len(h.shown) != 0 {
		t.Errorf("set %v shown %v", h.set, h.shown)
	}
	if !reflect.DeepEqual(h.roots, []bool{false}) {
		t.Errorf("roots %v", h.roots)
	}
}

func TestServerFormRootFromCancelled(t *testing.T) {
	s := testScreens(t)
	h := stubServerForm(t, nil, grout.HostCheck{}, nil)
	if _, err := s.serverForm(Outcome{Kind: OutcomeCancelled}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.roots, []bool{true}) {
		t.Errorf("roots %v", h.roots)
	}
}

func TestServerFormStopsWhenAppStops(t *testing.T) {
	s := testScreens(t)
	ctx, cancel := context.WithCancel(context.Background())
	s.ctx = ctx
	h := stubServerForm(t, []config.Host{editedHost, editedHost}, grout.HostCheck{}, nil)
	validateHost = func(*screens, config.Host) processed[grout.HostCheck] {
		cancel()
		return processed[grout.HostCheck]{}
	}
	if _, err := s.serverForm(Outcome{Kind: OutcomeApplied}); err == nil {
		t.Fatal("want an error once the app stops")
	}
	if len(h.drawn) != 1 || len(h.set) != 0 {
		t.Errorf("drawn %d set %d", len(h.drawn), len(h.set))
	}
}

func TestServerFormKeepsAcceptedSignIn(t *testing.T) {
	s := testScreens(t)
	h := stubServerForm(t, []config.Host{editedHost}, grout.HostCheck{SignInAccepted: true}, nil)
	out, err := s.serverForm(Outcome{Kind: OutcomeChangeServer})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeRetry {
		t.Errorf("outcome = %v", out)
	}
	if !reflect.DeepEqual(h.moved, []config.Host{editedHost}) || len(h.set) != 0 {
		t.Errorf("moved %v set %v", h.moved, h.set)
	}
}

func TestServerFormQuitDuringCheckQuits(t *testing.T) {
	s := testScreens(t)
	stubServerForm(t, []config.Host{editedHost, editedHost}, grout.HostCheck{}, nil)
	validateHost = func(*screens, config.Host) processed[grout.HostCheck] {
		return processed[grout.HostCheck]{}
	}
	out, err := s.serverForm(Outcome{Kind: OutcomeApplied})
	if err != nil {
		t.Fatal(err)
	}
	if out.(Outcome).Kind != OutcomeQuit {
		t.Errorf("outcome = %v", out)
	}
}
