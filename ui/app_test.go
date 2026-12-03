package ui

import (
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

func TestProcessOptionsNoCancelByDefault(t *testing.T) {
	got := processOptions(gaba.ProcessMessageOptions{})
	if got.CancelButton != icons.VirtualButtonUnassigned || len(got.FooterHelpItems) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestProcessOptionsCancelWhenAsked(t *testing.T) {
	got := processOptions(gaba.ProcessMessageOptions{CancelButton: icons.VirtualButtonB})
	if got.CancelButton != icons.VirtualButtonB {
		t.Fatalf("cancel button %v", got.CancelButton)
	}
	if len(got.FooterHelpItems) != 1 || got.FooterHelpItems[0].ButtonName != "B" {
		t.Fatalf("got %+v", got.FooterHelpItems)
	}
}
