package romm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestStatusErrorAndUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte("nope"))
	}))
	defer srv.Close()
	var out map[string]any
	err := New(Options{BaseURL: srv.URL}).getJSON(context.Background(), "/api/platforms", nil, &out)
	var se *StatusError
	if !errors.As(err, &se) || se.Code != 401 || se.Body != "nope" || !IsUnauthorized(err) {
		t.Fatalf("err=%v", err)
	}
}

func TestForbiddenIsUnauthorizedButServerErrorIsNot(t *testing.T) {
	if !IsUnauthorized(&StatusError{Code: 403}) || IsUnauthorized(&StatusError{Code: 500}) || IsUnauthorized(errors.New("x")) {
		t.Fatal("IsUnauthorized")
	}
}

func TestStatusErrorBodyIsCapped(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte(strings.Repeat("x", 10000)))
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	var se *StatusError
	if !errors.As(err, &se) || len(se.Body) != 4096 {
		t.Fatalf("err=%v", err)
	}
}

func TestSendEncodesQuery(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	var out map[string]any
	err := New(Options{BaseURL: srv.URL}).getJSON(context.Background(), "/api/roms", url.Values{"platform_ids": {"3"}, "search_term": {"a b"}}, &out)
	if err != nil || got != "platform_ids=3&search_term=a+b" {
		t.Fatalf("query=%q err=%v", got, err)
	}
}

func TestNoAuthHeaderWhenEmpty(t *testing.T) {
	var present bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, present = r.Header["Authorization"]
		w.Write([]byte(`{}`))
	}))
	defer srv.Close()
	New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if present {
		t.Fatal("empty Authorization header sent")
	}
}

func TestInsecureSkipVerifyReachesTLSServer(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.1.0"},"SAVE_SYNC":{"SNAPSHOT_RETENTION":10,"SNAPSHOT_BRANCH_LIFETIME_DAYS":30}}`))
	}))
	defer srv.Close()
	if _, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background()); err == nil {
		t.Fatal("self-signed cert accepted without InsecureSkipVerify")
	}
	if _, err := New(Options{BaseURL: srv.URL, InsecureSkipVerify: true}).Heartbeat(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestContextCancelStopsRequest(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := New(Options{BaseURL: srv.URL}).Heartbeat(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err=%v", err)
	}
}

func redirectServer(t *testing.T, target string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target+r.URL.RequestURI(), http.StatusMovedPermanently)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func authRecorder(t *testing.T) (*httptest.Server, func() string) {
	t.Helper()
	var mu sync.Mutex
	got := "unset"
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Header.Get("Authorization")
		mu.Unlock()
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.1.0"}}`))
	}))
	t.Cleanup(srv.Close)
	return srv, func() string {
		mu.Lock()
		defer mu.Unlock()
		return got
	}
}

func TestRedirectToHTTPSOnSameHostnameKeepsAuth(t *testing.T) {
	tlsSrv, auth := authRecorder(t)
	plain := redirectServer(t, tlsSrv.URL)
	c := New(Options{BaseURL: plain.URL, AuthHeader: "Bearer t", InsecureSkipVerify: true})
	h, err := c.Heartbeat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got := auth(); got != "Bearer t" {
		t.Fatalf("auth = %q", got)
	}
	if h.FinalURL == nil || h.FinalURL.Scheme != "https" || h.FinalURL.Host != strings.TrimPrefix(tlsSrv.URL, "https://") {
		t.Fatalf("final url = %v", h.FinalURL)
	}
}

func TestRedirectToOtherHostnameDropsAuth(t *testing.T) {
	tlsSrv, auth := authRecorder(t)
	plain := redirectServer(t, strings.Replace(tlsSrv.URL, "127.0.0.1", "localhost", 1))
	c := New(Options{BaseURL: plain.URL, AuthHeader: "Bearer t", InsecureSkipVerify: true})
	if _, err := c.Heartbeat(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := auth(); got != "" {
		t.Fatalf("auth leaked: %q", got)
	}
}

func TestRedirectFromHTTPSToHTTPDropsAuth(t *testing.T) {
	var mu sync.Mutex
	got := "unset"
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Header.Get("Authorization")
		mu.Unlock()
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.1.0"}}`))
	}))
	t.Cleanup(plain.Close)
	tlsSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plain.URL+r.URL.RequestURI(), http.StatusMovedPermanently)
	}))
	t.Cleanup(tlsSrv.Close)
	c := New(Options{BaseURL: tlsSrv.URL, AuthHeader: "Bearer t", InsecureSkipVerify: true})
	if _, err := c.Heartbeat(context.Background()); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if got != "" {
		t.Fatalf("auth leaked: %q", got)
	}
}
