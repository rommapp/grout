package ui

import (
	"testing"

	"github.com/rommapp/grout"
)

func TestSignedOutMessageOnlyForStoredToken(t *testing.T) {
	const invalid = "Your API token is invalid or expired.\nPlease set up a new one."
	want := map[grout.SignedOutReason]string{
		grout.SignedOutNoToken:  "",
		grout.SignedOutExpired:  invalid,
		grout.SignedOutRejected: invalid,
	}
	for _, r := range grout.SignedOutReasons() {
		if got := signedOutMessage(r); got != want[r] {
			t.Errorf("%s: got %q want %q", r, got, want[r])
		}
	}
}
