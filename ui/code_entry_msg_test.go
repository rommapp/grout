package ui

import (
	"errors"
	"testing"

	"github.com/rommapp/grout"
)

func TestExchangeFailureMessageForbidden(t *testing.T) {
	err := &grout.Error{Code: grout.CodeForbidden, Err: errors.New("forbidden")}
	want := "Access forbidden!\nCheck your server permissions."
	if got := exchangeFailureMessage(err, "https://romm.example"); got != want {
		t.Errorf("message = %q, want %q", got, want)
	}
}
