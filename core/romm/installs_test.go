package romm_test

import (
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func claimInstalls(t *testing.T, f *fakeromm.Server, deviceID string) []romm.InstallRequest {
	t.Helper()
	got, err := f.Client.ClaimInstalls(context.Background(), deviceID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestClaimInstallsReturnsTakenOldestFirst(t *testing.T) {
	f := fakeromm.New(t)
	first := f.QueueInstall("d", 7, []int{70, 71})
	second := f.QueueInstall("d", 8, []int{80})
	f.QueueInstall("other", 9, []int{90})

	for range 2 {
		got := claimInstalls(t, f, "d")
		if len(got) != 2 || got[0].ID != first || got[1].ID != second {
			t.Fatalf("got = %+v", got)
		}
		if got[0].Status != romm.InstallTaken || got[1].Status != romm.InstallTaken {
			t.Fatalf("got = %+v", got)
		}
		if got[0].RomID != 7 || !slices.Equal(got[0].FileIDs, []int{70, 71}) || got[0].CreatedAt.IsZero() {
			t.Fatalf("got = %+v", got[0])
		}
	}
}

func TestReportInstallSendsStatusAndReason(t *testing.T) {
	f := fakeromm.New(t)
	id := f.QueueInstall("d", 7, []int{70})
	claimInstalls(t, f, "d")

	err := f.Client.ReportInstall(context.Background(), "d", id, romm.InstallFailed, strings.Repeat("é", 600))
	if err != nil {
		t.Fatal(err)
	}
	reports := f.Reports()
	if len(reports) != 1 || reports[0].RequestID != id || reports[0].Status != romm.InstallFailed || reports[0].Reason != strings.Repeat("é", 500) {
		t.Fatalf("reports = %+v", reports)
	}
	if got := claimInstalls(t, f, "d"); len(got) != 0 {
		t.Fatalf("got = %+v", got)
	}
}

func TestReportInstallGoneIsNotFound(t *testing.T) {
	f := fakeromm.New(t)
	id := f.QueueInstall("d", 7, []int{70})
	claimInstalls(t, f, "d")
	f.CancelInstall(id)

	err := f.Client.ReportInstall(context.Background(), "d", id, romm.InstallDone, "")
	if !romm.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestInstallsDisabledIsNotFound(t *testing.T) {
	f := fakeromm.New(t)
	f.QueueInstall("d", 7, []int{70})
	f.SetInstallsEnabled(false)

	_, err := f.Client.ClaimInstalls(context.Background(), "d")
	if !romm.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeviceCapabilitiesRoundTrip(t *testing.T) {
	f := fakeromm.New(t)
	ctx := context.Background()
	f.SetDeviceCapabilities("d", map[string]bool{"other": true})

	got, err := f.Client.Device(ctx, "d")
	if err != nil || got.ID != "d" || !maps.Equal(got.Capabilities, map[string]bool{"other": true}) {
		t.Fatalf("got = %+v err = %v", got, err)
	}
	want := map[string]bool{"other": true, "remote_install": true}
	if err := f.Client.UpdateDevice(ctx, "d", romm.DeviceUpdate{Capabilities: want}); err != nil {
		t.Fatal(err)
	}
	if stored := f.DeviceCapabilities("d"); !maps.Equal(stored, want) {
		t.Fatalf("stored = %v", stored)
	}
}

func TestOnResponseCalledOnSuccessOnly(t *testing.T) {
	f := fakeromm.New(t)
	calls := 0
	client := romm.New(romm.Options{BaseURL: f.URL(), OnResponse: func() { calls++ }})

	if _, err := client.Heartbeat(context.Background()); err != nil || calls != 1 {
		t.Fatalf("calls = %d err = %v", calls, err)
	}
	f.SetPathStatus("/api/heartbeat", http.StatusInternalServerError)
	if _, err := client.Heartbeat(context.Background()); err == nil || calls != 1 {
		t.Fatalf("calls = %d err = %v", calls, err)
	}
}
