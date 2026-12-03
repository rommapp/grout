package ui

import (
	"testing"

	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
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
		OutcomeNoServer:     true,
		OutcomeCancelled:    true,
		OutcomeChangeServer: false,
	}
	for kind, want := range cases {
		if got := serverFormIsRoot(Outcome{Kind: kind}); got != want {
			t.Errorf("%s root = %v, want %v", kind, got, want)
		}
	}
}
