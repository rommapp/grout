package romm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHeartbeatSnapshots(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/heartbeat" || r.Header.Get("Authorization") != "Bearer t" {
			w.WriteHeader(404)
			return
		}
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.5.0"},"SAVE_SYNC":{"SNAPSHOT_RETENTION":10,"SNAPSHOT_BRANCH_LIFETIME_DAYS":30}}`))
	}))
	defer srv.Close()
	h, err := New(Options{BaseURL: srv.URL + "/", AuthHeader: "Bearer t"}).Heartbeat(context.Background())
	if err != nil || h.System.Version != "5.5.0" || h.RequireSnapshots() != nil {
		t.Fatalf("h=%+v err=%v", h, err)
	}
	if h.SaveSync.SnapshotRetention != 10 || h.SaveSync.SnapshotBranchLifetimeDays != 30 {
		t.Fatalf("save sync = %+v", h.SaveSync)
	}
}

func TestHeartbeatFollowsRedirectToRomm(t *testing.T) {
	b := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{"VERSION":"5.1.0"},"SAVE_SYNC":{}}`))
	}))
	defer b.Close()
	a := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, b.URL+r.URL.Path, http.StatusMovedPermanently)
	}))
	defer a.Close()
	h, err := New(Options{BaseURL: a.URL}).Heartbeat(context.Background())
	if err != nil || h.System.Version != "5.1.0" {
		t.Fatalf("h=%+v err=%v", h, err)
	}
}

func TestHeartbeatWithoutSaveSyncIsTooOld(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{"VERSION":"4.9.2"}}`))
	}))
	defer srv.Close()
	h, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(h.RequireSnapshots(), ErrServerTooOld) {
		t.Fatal("expected ErrServerTooOld")
	}
}

func TestHeartbeatNullSaveSyncIsTooOld(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"SYSTEM":{"VERSION":"4.9.2"},"SAVE_SYNC":null}`))
	}))
	defer srv.Close()
	h, err := New(Options{BaseURL: srv.URL}).Heartbeat(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(h.RequireSnapshots(), ErrServerTooOld) {
		t.Fatal("expected ErrServerTooOld")
	}
}
