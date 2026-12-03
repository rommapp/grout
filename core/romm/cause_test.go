package romm

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestCauseUnresolved(t *testing.T) {
	_, err := New(Options{BaseURL: "http://grout-test.invalid"}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseUnresolved {
		t.Fatalf("cause = %q err=%v", got, err)
	}
}

func TestCauseRefused(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()
	_, err = New(Options{BaseURL: "http://" + addr}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseRefused {
		t.Fatalf("cause = %q err=%v", got, err)
	}
}

func TestCauseTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL, Timeout: 20 * time.Millisecond}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseTimeout {
		t.Fatalf("cause = %q err=%v", got, err)
	}
}

func TestCauseCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.1.0"}}`))
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseCertificate {
		t.Fatalf("cause = %q err=%v", got, err)
	}
}

func TestCauseNotRommHTML(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html>NAS login</html>`))
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseNotRomm {
		t.Fatalf("cause = %q err=%v", got, err)
	}
	if !errors.Is(err, ErrNotRomm) {
		t.Fatalf("err = %v", err)
	}
}

func TestCauseNotRommEmptyVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{}}`))
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if got := CauseOf(err); got != CauseNotRomm {
		t.Fatalf("cause = %q err=%v", got, err)
	}
}

func TestCauseServerError(t *testing.T) {
	for _, code := range []int{500, 502, 503} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
		srv.Close()
		if got := CauseOf(err); got != CauseServerError {
			t.Fatalf("code %d: cause = %q err=%v", code, got, err)
		}
	}
}

func dialError(errno syscall.Errno) error {
	return &url.Error{Op: "Get", URL: "http://x", Err: &net.OpError{Op: "dial", Err: os.NewSyscallError("connect", errno)}}
}

func TestCauseNoNetwork(t *testing.T) {
	if got := CauseOf(dialError(syscall.ENETUNREACH)); got != CauseNoNetwork {
		t.Fatalf("cause = %q", got)
	}
}

func TestCauseUnknown(t *testing.T) {
	if got := CauseOf(errors.New("x")); got != CauseUnknown {
		t.Fatalf("cause = %q", got)
	}
	if got := CauseOf(nil); got != CauseUnknown {
		t.Fatalf("cause = %q", got)
	}
}

func TestCauseHostUnreachableIsRefused(t *testing.T) {
	if got := CauseOf(dialError(syscall.EHOSTUNREACH)); got != CauseRefused {
		t.Fatalf("cause = %q", got)
	}
}

func TestCauseNotRommClientError(t *testing.T) {
	for _, code := range []int{401, 403, 404} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(code)
		}))
		_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
		srv.Close()
		if got := CauseOf(err); got != CauseNotRomm {
			t.Fatalf("code %d: cause = %q err=%v", code, got, err)
		}
		if !errors.Is(err, ErrNotRomm) {
			t.Fatalf("code %d: err = %v", code, err)
		}
		if IsUnauthorized(err) {
			t.Fatalf("code %d: reported as unauthorized", code)
		}
	}
}

func TestCausesListsEveryCause(t *testing.T) {
	want := []Cause{CauseUnknown, CauseNoNetwork, CauseUnresolved, CauseRefused, CauseTimeout, CauseCertificate, CauseNotRomm, CauseServerError, CauseForbidden}
	got := Causes()
	if len(got) != len(want) {
		t.Fatalf("causes = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("causes = %v", got)
		}
	}
}

func TestCauseDNSErrors(t *testing.T) {
	cases := []struct {
		dns  *net.DNSError
		want Cause
	}{
		{&net.DNSError{Name: "romm.home", IsNotFound: true}, CauseUnresolved},
		{&net.DNSError{Name: "romm.home", IsTimeout: true}, CauseTimeout},
		{&net.DNSError{Name: "romm.home", IsTemporary: true}, CauseNoNetwork},
		{&net.DNSError{Name: "romm.home"}, CauseNoNetwork},
	}
	for _, c := range cases {
		err := &url.Error{Op: "Get", URL: "http://romm.home", Err: &net.OpError{Op: "dial", Err: c.dns}}
		if got := CauseOf(err); got != c.want {
			t.Errorf("%+v: cause = %q, want %q", *c.dns, got, c.want)
		}
	}
}

func heartbeatStatus(t *testing.T, code int) error {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(code)
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	return err
}

func TestHeartbeatRateLimitedIsNotNotRomm(t *testing.T) {
	err := heartbeatStatus(t, http.StatusTooManyRequests)
	if errors.Is(err, ErrNotRomm) || CauseOf(err) == CauseNotRomm {
		t.Fatalf("err = %v", err)
	}
	if !IsRateLimited(err) {
		t.Fatalf("not rate limited: %v", err)
	}
}

func TestHeartbeatRequestTimeoutIsNotNotRomm(t *testing.T) {
	err := heartbeatStatus(t, http.StatusRequestTimeout)
	if err == nil || errors.Is(err, ErrNotRomm) || CauseOf(err) == CauseNotRomm {
		t.Fatalf("err = %v", err)
	}
	var se *StatusError
	if !errors.As(err, &se) || se.Code != http.StatusRequestTimeout {
		t.Fatalf("err = %v", err)
	}
}

func TestCauseOfForbidden(t *testing.T) {
	if got := CauseOf(&StatusError{Code: 403}); got != CauseForbidden {
		t.Fatalf("cause = %q", got)
	}
}
