package api

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/rommapp/grout/core/installs"
	"github.com/rommapp/grout/test/fakeromm"
)

func installServer(t *testing.T) (*Server, *fakeromm.Server, string) {
	t.Helper()
	srv := downloadServer(t)
	s := connectedServer(t, srv)
	var d DeviceRegisterResult
	if err := json.Unmarshal(mustOK(t, s, "device.register", `{"name":"brick"}`), &d); err != nil {
		t.Fatal(err)
	}
	return s, srv, d.DeviceID
}

func TestInstallsCheckMethod(t *testing.T) {
	s, srv, device := installServer(t)
	id := srv.QueueInstall(device, 1, []int{101})
	var events []Event
	raw := callRaw(t, s, "installs.check", nil, func(e Event) { events = append(events, e) })
	if string(raw) != `{"ok":true,"result":{}}` {
		t.Fatalf("reply = %s", raw)
	}
	var states []installs.State
	var progressed bool
	for _, e := range events {
		switch e.Type {
		case EventInstall:
			if e.RequestID != id || e.GameID != 1 || e.Name == "" || e.Platform != "Game Boy Advance" || e.Reason != "" || e.Done != nil || e.Total != nil {
				t.Fatalf("install event = %+v", e)
			}
			if done := e.State == installs.StateDone; done != (e.LaunchPath != "") || done != (e.Placed != nil && slices.Contains(*e.Placed, e.LaunchPath)) {
				t.Fatalf("install event paths = %+v", e)
			}
			states = append(states, e.State)
		case EventProgress:
			progressed = true
		default:
			t.Fatalf("event = %+v", e)
		}
	}
	want := []installs.State{installs.StateQueued, installs.StateDownloading, installs.StateDone}
	if !slices.Equal(states, want) || !progressed {
		t.Fatalf("states = %v, progressed = %v", states, progressed)
	}
}

func TestInstallsWatchEmitsOnline(t *testing.T) {
	for _, args := range []string{`{"mode":"adaptive","active_seconds":30,"idle_max_seconds":480}`, ""} {
		s, _, _ := installServer(t)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		var events []Event
		raw := s.Call(ctx, "installs.watch", []byte(args), func(e Event) {
			events = append(events, e)
			cancel()
		})
		wantError(t, decode(t, raw), CodeCancelled)
		if len(events) != 1 {
			t.Fatalf("events = %+v", events)
		}
		b, err := json.Marshal(events[0])
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != `{"type":"installs_online","online":true,"via":"poll"}` {
			t.Fatalf("event = %s", b)
		}
	}
}

func TestInstallEventShapes(t *testing.T) {
	for want, e := range map[string]Event{
		`{"type":"installs_online","online":false,"via":"socket"}`:                                                         onlineEvent(false, installs.ViaSocket),
		`{"type":"install","request_id":"r","game_id":1,"name":"n","platform":"p","state":"failed","reason":"why"}`:        installEvent(installs.Update{RequestID: "r", GameID: 1, Name: "n", Platform: "p", State: installs.StateFailed, Reason: "why", LaunchPath: "/x", Placed: []string{"/x"}}),
		`{"type":"install","request_id":"r","game_id":1,"state":"done","launch_path":"/r/G.gba","placed":["/r/G.gba"]}`:    installEvent(installs.Update{RequestID: "r", GameID: 1, State: installs.StateDone, LaunchPath: "/r/G.gba", Placed: []string{"/r/G.gba"}}),
		`{"type":"install","request_id":"r","game_id":1,"state":"already_installed","launch_path":"/r/G.gba","placed":[]}`: installEvent(installs.Update{RequestID: "r", GameID: 1, State: installs.StateAlreadyInstalled, LaunchPath: "/r/G.gba"}),
	} {
		b, err := json.Marshal(e)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != want {
			t.Fatalf("event = %s, want %s", b, want)
		}
	}
}

func TestInstallsActivity(t *testing.T) {
	s := openServer(t, t.TempDir())
	if raw := callRaw(t, s, "installs.activity", []byte(`{"kind":"input"}`), nil); string(raw) != `{"ok":true,"result":{}}` {
		t.Fatalf("reply = %s", raw)
	}
}

func TestInstallsActivityBadKind(t *testing.T) {
	s := openServer(t, t.TempDir())
	for _, args := range []string{`{"kind":"sleep"}`, `{"kind":""}`, ""} {
		wantError(t, call(t, s, "installs.activity", args), CodeBadRequest)
	}
}

func TestInstallsWatchBadArgs(t *testing.T) {
	s, _, _ := installServer(t)
	for _, args := range []string{
		`{"mode":"push"}`,
		`{"active_seconds":-1}`,
		`{"idle_max_seconds":-1}`,
		`{"active_seconds":9223372036854775807}`,
		`{"idle_max_seconds":9223372036854775807}`,
	} {
		wantError(t, call(t, s, "installs.watch", args), CodeBadRequest)
	}
	wantError(t, call(t, s, "installs.check", `{"mode":"live"}`), CodeBadRequest)
}

func TestCodesIncludeInstallsDisabled(t *testing.T) {
	if !slices.Contains(Codes(), CodeInstallsDisabled) {
		t.Fatalf("codes = %v", Codes())
	}
}
