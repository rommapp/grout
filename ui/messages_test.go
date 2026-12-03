package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/i18n"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/resources"
)

func TestMain(m *testing.M) {
	files, err := resources.GetLocaleMessageFiles()
	if err != nil {
		panic(err)
	}
	if err := i18n.InitI18NFromBytes(files); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func TestCauseMessages(t *testing.T) {
	host := "https://romm.example"
	seen := map[string]romm.Cause{}
	for _, c := range romm.Causes() {
		msg := causeMessage(c, host)
		if msg == "" {
			t.Errorf("%s: empty message", c)
		}
		if c != romm.CauseForbidden && !strings.Contains(msg, host) {
			t.Errorf("%s: %q does not name %s", c, msg, host)
		}
		if other, ok := seen[msg]; ok {
			t.Errorf("%s and %s share the message %q", c, other, msg)
		}
		seen[msg] = c
	}
	if msg := causeMessage(romm.CauseCertificate, host); !strings.Contains(msg, "Skip certificate verification") {
		t.Errorf("certificate message %q does not mention Skip certificate verification", msg)
	}
}

func TestForbiddenCauseMessage(t *testing.T) {
	want := "Access forbidden!\nCheck your server permissions."
	if got := causeMessage(romm.CauseForbidden, "h"); got != want {
		t.Errorf("message = %q", got)
	}
}

func TestTooOldMessage(t *testing.T) {
	if msg := tooOldMessage("4.9.2"); !strings.Contains(msg, "4.9.2") {
		t.Errorf("%q does not name 4.9.2", msg)
	}
}
