package romm_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

type socketRun struct {
	events chan romm.SocketEvent
	done   chan error
	cancel context.CancelFunc
}

func startSocket(t *testing.T, f *fakeromm.Server, token string) *socketRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	run := &socketRun{events: make(chan romm.SocketEvent, 16), done: make(chan error, 1), cancel: cancel}
	go func() {
		run.done <- f.Client.DeviceSocket(ctx, token, func(e romm.SocketEvent) { run.events <- e })
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-run.done:
		case <-time.After(2 * time.Second):
			t.Error("socket did not return after cancel")
		}
	})
	return run
}

func connectedSocket(t *testing.T, f *fakeromm.Server, token, deviceID string) *socketRun {
	t.Helper()
	f.BindToken(token, deviceID)
	run := startSocket(t, f, token)
	if e := nextEvent(t, run); e.Kind != romm.SocketConnected {
		t.Fatalf("first event = %+v", e)
	}
	return run
}

func nextEvent(t *testing.T, run *socketRun) romm.SocketEvent {
	t.Helper()
	select {
	case e := <-run.events:
		return e
	case err := <-run.done:
		t.Fatalf("socket returned: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	return romm.SocketEvent{}
}

func TestDeviceSocketReceivesQueued(t *testing.T) {
	f := fakeromm.New(t)
	run := connectedSocket(t, f, "tok", "d")
	f.QueueInstall("other", 9, []int{90})
	id := f.QueueInstall("d", 7, []int{70})

	e := nextEvent(t, run)
	if e.Kind != romm.SocketInstallQueued || e.Request.ID != id || e.Request.RomID != 7 {
		t.Fatalf("event = %+v", e)
	}
}

func TestDeviceSocketReceivesCancelled(t *testing.T) {
	f := fakeromm.New(t)
	id := f.QueueInstall("d", 7, []int{70})
	run := connectedSocket(t, f, "tok", "d")
	f.CancelInstall(id)

	e := nextEvent(t, run)
	if e.Kind != romm.SocketInstallCancelled || e.Request.ID != id {
		t.Fatalf("event = %+v", e)
	}
}

func TestDeviceSocketAnswersPing(t *testing.T) {
	f := fakeromm.New(t)
	f.SetPingInterval(50 * time.Millisecond)
	connectedSocket(t, f, "tok", "d")

	deadline := time.Now().Add(2 * time.Second)
	time.Sleep(300 * time.Millisecond)
	for f.SocketPongs() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("pongs = %d", f.SocketPongs())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDeviceSocketReturnsOnDrop(t *testing.T) {
	f := fakeromm.New(t)
	run := connectedSocket(t, f, "tok", "d")
	f.DropSockets()

	select {
	case err := <-run.done:
		if err == nil {
			t.Fatal("err = nil")
		}
		run.done <- err
	case <-time.After(time.Second):
		t.Fatal("socket did not return after drop")
	}
}

func TestDeviceSocketUsesWSSForHTTPS(t *testing.T) {
	f := fakeromm.NewTLS(t)
	run := connectedSocket(t, f, "tok", "d")
	id := f.QueueInstall("d", 7, []int{70})

	if e := nextEvent(t, run); e.Kind != romm.SocketInstallQueued || e.Request.ID != id {
		t.Fatalf("event = %+v", e)
	}
}

func refusedSocket(t *testing.T, f *fakeromm.Server, token string) ([]romm.SocketEvent, error) {
	t.Helper()
	var got []romm.SocketEvent
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	err := f.Client.DeviceSocket(ctx, token, func(e romm.SocketEvent) { got = append(got, e) })
	return got, err
}

func TestDeviceSocketRejectedTokenIsForbidden(t *testing.T) {
	f := fakeromm.New(t)
	f.BindToken("tok", "d")
	f.RejectToken("tok")

	got, err := refusedSocket(t, f, "tok")
	if !romm.IsForbidden(err) || romm.IsUnauthorized(err) || len(got) != 0 {
		t.Fatalf("err = %v, events = %+v", err, got)
	}
}

func TestDeviceSocketUnboundTokenIsForbidden(t *testing.T) {
	f := fakeromm.New(t)

	got, err := refusedSocket(t, f, "tok")
	if !romm.IsForbidden(err) || len(got) != 0 {
		t.Fatalf("err = %v, events = %+v", err, got)
	}
}

func TestDeviceSocketInstallsDisabledIsNotFound(t *testing.T) {
	f := fakeromm.New(t)
	f.BindToken("tok", "d")
	f.SetInstallsEnabled(false)

	got, err := refusedSocket(t, f, "tok")
	if !romm.IsNotFound(err) || len(got) != 0 {
		t.Fatalf("err = %v, events = %+v", err, got)
	}
}

func TestDeviceSocketFailsWithoutAckWithinPingTimeout(t *testing.T) {
	f := fakeromm.New(t)
	f.BindToken("tok", "d")
	f.SetPingInterval(20 * time.Millisecond)
	f.SetPingTimeout(200 * time.Millisecond)
	f.SetSocketAck(false)

	start := time.Now()
	got, err := refusedSocket(t, f, "tok")
	if err == nil || errors.Is(err, context.DeadlineExceeded) || len(got) != 0 {
		t.Fatalf("err = %v, events = %+v", err, got)
	}
	if took := time.Since(start); took < 150*time.Millisecond || took > time.Second {
		t.Fatalf("took %v", took)
	}
}

func TestDeviceSocketReportsConnectedOnce(t *testing.T) {
	f := fakeromm.New(t)
	f.SetPingInterval(20 * time.Millisecond)
	run := connectedSocket(t, f, "tok", "d")
	time.Sleep(100 * time.Millisecond)
	id := f.QueueInstall("d", 7, []int{70})

	if e := nextEvent(t, run); e.Kind != romm.SocketInstallQueued || e.Request.ID != id {
		t.Fatalf("event = %+v", e)
	}
}

func TestDeviceSocketUpgradeUnauthorizedIsUnauthorized(t *testing.T) {
	f := fakeromm.New(t)
	f.SetUnauthorized(true)

	err := f.Client.DeviceSocket(context.Background(), "tok", func(romm.SocketEvent) {})
	if !romm.IsUnauthorized(err) {
		t.Fatalf("err = %v", err)
	}
}

func TestDeviceSocketReturnsOnCancel(t *testing.T) {
	f := fakeromm.New(t)
	run := connectedSocket(t, f, "tok", "d")
	run.cancel()

	select {
	case err := <-run.done:
		if err == nil {
			t.Fatal("err = nil")
		}
		run.done <- err
	case <-time.After(time.Second):
		t.Fatal("socket did not return after cancel")
	}
}

func TestTokenReadsBearer(t *testing.T) {
	cases := map[string]string{
		"Bearer abc": "abc",
		"Basic xyz":  "",
		"":           "",
	}
	for header, want := range cases {
		c := romm.New(romm.Options{BaseURL: "http://x", AuthHeader: header})
		if got := c.Token(); got != want {
			t.Fatalf("Token(%q) = %q", header, got)
		}
	}
}
