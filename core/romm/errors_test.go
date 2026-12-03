package romm

import "testing"

func TestIsUnauthorizedOnly401(t *testing.T) {
	if !IsUnauthorized(&StatusError{Code: 401}) || IsUnauthorized(&StatusError{Code: 403}) {
		t.Fatal("401 must be unauthorized, 403 must not")
	}
	if !IsForbidden(&StatusError{Code: 403}) || IsForbidden(&StatusError{Code: 401}) {
		t.Fatal("403 must be forbidden, 401 must not")
	}
}
