package grout

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func startupHost(t *testing.T, srv *fakeromm.Server, mutate func(*config.Host)) *Grout {
	t.Helper()
	g := openTest(t)
	h := signedInHost(srv.URL())
	if mutate != nil {
		mutate(&h)
	}
	if err := g.SetHost(h); err != nil {
		t.Fatal(err)
	}
	return g
}

func TestStartupNoServer(t *testing.T) {
	g := openTest(t)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupNoServer {
		t.Fatalf("state = %q", st.State)
	}
}

func TestStartupUnreachable(t *testing.T) {
	srv := fakeromm.New(t)
	g := startupHost(t, srv, nil)
	srv.Close()
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupUnreachable || st.Cause != romm.CauseRefused || st.Host != srv.URL() {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupTooOldBeforeSignIn(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("4.9.2", false)
	g := startupHost(t, srv, func(h *config.Host) { h.Token = "" })
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupTooOld || st.ServerVersion != "4.9.2" {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupNoTokenIsSignedOut(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	g := startupHost(t, srv, func(h *config.Host) { h.Token = "" })
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupSignedOut || st.SignedOut != SignedOutNoToken || st.Host != srv.URL() {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupExpiredTokenIsSignedOut(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	g := startupHost(t, srv, func(h *config.Host) { h.TokenExpiresAt = "2020-01-01T00:00:00Z" })
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupSignedOut || st.SignedOut != SignedOutExpired {
		t.Fatalf("startup = %+v", st)
	}
	if calls := srv.CallsTo("/api/users/me"); len(calls) != 0 {
		t.Fatalf("me calls = %d", len(calls))
	}
}

func TestStartupUnparsableExpiryAsksRomm(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	g := startupHost(t, srv, func(h *config.Host) { h.TokenExpiresAt = "soon" })
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupReady {
		t.Fatalf("startup = %+v", st)
	}
	if calls := srv.CallsTo("/api/users/me"); len(calls) != 1 {
		t.Fatalf("me calls = %d", len(calls))
	}
}

func TestStartupRejectedTokenIsSignedOut(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.RejectToken("tok-a")
	g := startupHost(t, srv, nil)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupSignedOut || st.SignedOut != SignedOutRejected {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupMeTransportIsUnreachable(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.FailPath("/api/users/me")
	g := startupHost(t, srv, nil)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupUnreachable || st.Cause != romm.CauseServerError {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupReady(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.SetUsername("alice")
	g := startupHost(t, srv, nil)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupReady || st.Username != "alice" || st.ServerVersion != "5.1.0" {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupCancelled(t *testing.T) {
	srv := fakeromm.New(t)
	g := startupHost(t, srv, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := g.Startup(ctx)
	wantCode(t, err, CodeCancelled)
}

func TestUnreachableErrorCarriesCause(t *testing.T) {
	srv := fakeromm.New(t)
	g := startupHost(t, srv, nil)
	srv.Close()
	_, err := g.Status(context.Background())
	wantCode(t, err, CodeServerUnreachable)
	if got := CauseOf(err); got != romm.CauseRefused {
		t.Fatalf("cause = %q", got)
	}
}

func TestDefaultDeviceName(t *testing.T) {
	srv := fakeromm.New(t)
	g := startupHost(t, srv, nil)
	if got := g.DefaultDeviceName(); got != "handheld" {
		t.Fatalf("name = %q", got)
	}
	empty := openTest(t)
	want, err := os.Hostname()
	if err != nil || want == "" {
		want = "Grout"
	}
	if got := empty.DefaultDeviceName(); got != want {
		t.Fatalf("name = %q, want %q", got, want)
	}
}

func TestStartupRateLimitedIsUnreachable(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.SetPathStatus("/api/users/me", 429)
	g := startupHost(t, srv, nil)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupUnreachable {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupForbiddenTokenIsUnreachable(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.SetPathStatus("/api/users/me", 403)
	g := startupHost(t, srv, nil)
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupUnreachable || st.Cause != romm.CauseForbidden {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupSchemeUpgradeIsReady(t *testing.T) {
	secure := fakeromm.NewTLS(t)
	secure.SetHeartbeat("5.1.0", true)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, secure.URL()+r.URL.RequestURI(), http.StatusMovedPermanently)
	}))
	t.Cleanup(plain.Close)
	g := openTest(t)
	h := signedInHost(plain.URL)
	h.InsecureSkipVerify = true
	if err := g.SetHost(h); err != nil {
		t.Fatal(err)
	}
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupReady || st.Host != secure.URL() {
		t.Fatalf("startup = %+v", st)
	}
	stored := g.Settings().Hosts[0]
	port, _ := strconv.Atoi(secure.URL()[strings.LastIndex(secure.URL(), ":")+1:])
	if stored.URL() != secure.URL() || stored.Port != port || !strings.HasPrefix(stored.RootURI, "https://") {
		t.Fatalf("stored = %+v", stored)
	}
	if stored.Token != "tok-a" || stored.DeviceID != "dev-1" || stored.Username != "alice" || !stored.InsecureSkipVerify {
		t.Fatalf("stored = %+v", stored)
	}
	for _, c := range secure.CallsTo("/api/users/me") {
		if c.Auth != "Bearer tok-a" {
			t.Fatalf("me auth = %q", c.Auth)
		}
	}
	if len(secure.CallsTo("/api/users/me")) != 1 {
		t.Fatalf("me calls = %d", len(secure.CallsTo("/api/users/me")))
	}
}

func TestStartupWithoutDeviceNeedsRegistration(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetHeartbeat("5.1.0", true)
	srv.SetUsername("alice")
	g := startupHost(t, srv, func(h *config.Host) { h.DeviceID = "" })
	st, err := g.Startup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.State != StartupNeedsRegistration || st.Username != "alice" {
		t.Fatalf("startup = %+v", st)
	}
}

func TestStartupStatesListsEveryState(t *testing.T) {
	want := []StartupState{StartupNoServer, StartupSignedOut, StartupUnreachable, StartupTooOld, StartupNeedsRegistration, StartupReady}
	got := StartupStates()
	if len(got) != len(want) {
		t.Fatalf("states = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("states = %v", got)
		}
	}
}

func TestSignedOutReasonsListsEveryReason(t *testing.T) {
	want := []SignedOutReason{SignedOutNoToken, SignedOutExpired, SignedOutRejected}
	got := SignedOutReasons()
	if len(got) != len(want) {
		t.Fatalf("reasons = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("reasons = %v", got)
		}
	}
}

func TestStartupSchemeUpgradeKeepsCovers(t *testing.T) {
	secure := fakeromm.NewTLS(t)
	secure.SetHeartbeat("5.1.0", true)
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, secure.URL()+r.URL.RequestURI(), http.StatusMovedPermanently)
	}))
	t.Cleanup(plain.Close)
	g := openTest(t)
	h := signedInHost(plain.URL)
	h.InsecureSkipVerify = true
	if err := g.SetHost(h); err != nil {
		t.Fatal(err)
	}
	writeCovers(t, g, 1, 2)
	if _, err := g.Startup(context.Background()); err != nil {
		t.Fatal(err)
	}
	if g.Settings().Hosts[0].URL() != secure.URL() {
		t.Fatalf("host = %q", g.Settings().Hosts[0].URL())
	}
	if files := coverFiles(t, g); len(files) != 2 {
		t.Fatalf("covers after upgrade = %v", files)
	}
}
