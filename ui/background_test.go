package ui

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
)

func TestBackgroundRefreshRearmsAfterStop(t *testing.T) {
	var b backgroundRefresh
	runs := make(chan context.Context, 4)
	run := func(ctx context.Context) error {
		runs <- ctx
		<-ctx.Done()
		return ctx.Err()
	}
	waitRun := func() context.Context {
		t.Helper()
		select {
		case ctx := <-runs:
			return ctx
		case <-time.After(time.Second):
			t.Fatal("start did not run")
			return nil
		}
	}

	if !b.start(context.Background(), run) {
		t.Fatal("first start did not start")
	}
	first := waitRun()
	if b.start(context.Background(), run) {
		t.Error("second start started again")
	}
	select {
	case <-runs:
		t.Error("second start ran")
	case <-time.After(50 * time.Millisecond):
	}

	b.stop()
	select {
	case <-first.Done():
		if !errors.Is(first.Err(), context.Canceled) {
			t.Errorf("stopped run ended with %v", first.Err())
		}
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the running refresh")
	}

	if !b.start(context.Background(), run) {
		t.Fatal("start after stop did not start")
	}
	second := waitRun()
	b.stop()
	<-second.Done()
}

func TestBackgroundRefreshSkip(t *testing.T) {
	var b backgroundRefresh
	b.skip()
	if b.start(context.Background(), func(context.Context) error { return nil }) {
		t.Error("start ran after skip")
	}
}

func TestLoadErrorMessage(t *testing.T) {
	host := "https://romm.example"
	storage := &grout.Error{Code: grout.CodeStorage, Err: errors.New("disk I/O error")}
	if got := loadErrorMessage(storage, host); got != unexpectedMessage() {
		t.Errorf("storage error message = %q, want the unexpected message", got)
	}
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Err: errors.New("refused"), Cause: romm.CauseRefused}
	if got, want := loadErrorMessage(unreachable, host), causeMessage(romm.CauseRefused, host); got != want {
		t.Errorf("unreachable error message = %q, want %q", got, want)
	}
}

func TestLoadErrorMessageForbidden(t *testing.T) {
	err := &grout.Error{Code: grout.CodeForbidden, Err: errors.New("forbidden")}
	want := "Access forbidden!\nCheck your server permissions."
	if got := loadErrorMessage(err, "https://romm.example"); got != want {
		t.Errorf("forbidden message = %q, want %q", got, want)
	}
}

func TestBackgroundRefreshStopAndWait(t *testing.T) {
	var b backgroundRefresh
	var finished atomic.Bool
	runs := make(chan struct{}, 4)
	run := func(ctx context.Context) error {
		runs <- struct{}{}
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		finished.Store(true)
		return ctx.Err()
	}
	b.start(context.Background(), run)
	<-runs
	b.stopAndWait()
	if !finished.Load() {
		t.Fatal("stopAndWait returned before the run did")
	}
	if !b.start(context.Background(), run) {
		t.Fatal("start after stopAndWait did not start")
	}
	select {
	case <-runs:
	case <-time.After(time.Second):
		t.Fatal("start after stopAndWait did not run")
	}
	b.stopAndWait()
	b.stopAndWait()
}

func finishedRefresh(t *testing.T, b *backgroundRefresh) {
	t.Helper()
	if !b.start(context.Background(), func(context.Context) error { return nil }) {
		t.Fatal("refresh did not start")
	}
	<-b.done
}

func TestBackgroundRefreshYieldKeepsFinishedRun(t *testing.T) {
	var b backgroundRefresh
	finishedRefresh(t, &b)
	b.yield()
	if b.start(context.Background(), func(context.Context) error { return nil }) {
		t.Error("a finished refresh ran again after yield")
	}
}

func TestBackgroundRefreshYieldKeepsSkip(t *testing.T) {
	var b backgroundRefresh
	b.skip()
	b.yield()
	if b.start(context.Background(), func(context.Context) error { return nil }) {
		t.Error("a skipped refresh ran after yield")
	}
}

func TestBackgroundRefreshYieldStopsRunning(t *testing.T) {
	var b backgroundRefresh
	var finished atomic.Bool
	running := make(chan struct{})
	b.start(context.Background(), func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		finished.Store(true)
		return ctx.Err()
	})
	<-running
	b.yield()
	if !finished.Load() {
		t.Fatal("yield returned before the running refresh stopped")
	}
	if !b.start(context.Background(), func(context.Context) error { return nil }) {
		t.Error("an interrupted refresh did not run again")
	}
	b.stopAndWait()
}
