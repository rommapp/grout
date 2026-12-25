package installs

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const wait = 5 * time.Second

type waiter struct {
	at time.Time
	ch chan time.Time
}

type fakeClock struct {
	mu      sync.Mutex
	t       time.Time
	waiters []waiter
	afters  chan time.Duration
	tick    time.Duration
}

func newFakeClock() *fakeClock {
	return &fakeClock{t: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC), afters: make(chan time.Duration, 1000)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(c.tick)
	return c.t
}

func (c *fakeClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	ch := make(chan time.Time, 1)
	c.waiters = append(c.waiters, waiter{at: c.t.Add(d), ch: ch})
	c.mu.Unlock()
	c.afters <- d
	return ch
}

func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
	kept := c.waiters[:0]
	for _, w := range c.waiters {
		if w.at.After(c.t) {
			kept = append(kept, w)
			continue
		}
		w.ch <- c.t
	}
	c.waiters = kept
}

func (c *fakeClock) waitAfter(t *testing.T, d time.Duration) {
	t.Helper()
	timeout := time.After(wait)
	for {
		select {
		case got := <-c.afters:
			if got == d {
				return
			}
		case <-timeout:
			t.Fatalf("no wait of %v", d)
		}
	}
}

type claimResult struct {
	reqs []romm.InstallRequest
	err  error
}

type claimCall struct {
	at time.Time
}

type online struct {
	online bool
	via    Via
}

type rig struct {
	t         *testing.T
	clock     *fakeClock
	mu        sync.Mutex
	results   []claimResult
	last      claimResult
	claims    chan claimCall
	updates   chan Update
	onlines   chan online
	reports   chan report
	downloads chan int
	block     map[int]chan error
	classes   map[error]Failure
	errs      map[int][]error
	sockets   chan func(romm.SocketEvent)
	sockErr   chan error
	cfg       WatchConfig
}

func newRig(t *testing.T, mode Mode) *rig {
	r := &rig{
		t:         t,
		clock:     newFakeClock(),
		claims:    make(chan claimCall, 100),
		updates:   make(chan Update, 100),
		onlines:   make(chan online, 100),
		reports:   make(chan report, 100),
		downloads: make(chan int, 100),
		block:     map[int]chan error{},
		classes:   map[error]Failure{errOffline: FailOffline, errBusy: FailBusy, errTransient: FailTransient},
		errs:      map[int][]error{},
		sockets:   make(chan func(romm.SocketEvent), 10),
		sockErr:   make(chan error, 10),
	}
	r.cfg = WatchConfig{
		Mode:    mode,
		Active:  30 * time.Second,
		IdleMax: 480 * time.Second,
		Claim:   r.claim,
		Socket:  r.socket,
		Handler: NewHandler(r.deps(), func(u Update) { r.updates <- u }),
		Online:  func(o bool, v Via) { r.onlines <- online{o, v} },
		Now:     r.clock.Now,
		After:   r.clock.After,
	}
	return r
}

func (r *rig) deps() Deps {
	return Deps{
		Lookup: func(_ context.Context, req romm.InstallRequest) (Game, error) {
			return Game{ID: req.RomID, Name: req.ID, Platform: "Game Boy", Kind: library.KindSingle, Supported: true}, nil
		},
		Download: func(ctx context.Context, gameID, _ int, _ func(library.Progress)) error {
			r.downloads <- gameID
			r.mu.Lock()
			block := r.block[gameID]
			var err error
			if q := r.errs[gameID]; len(q) > 0 {
				err, r.errs[gameID] = q[0], q[1:]
			}
			r.mu.Unlock()
			if block == nil {
				return err
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case err := <-block:
				return err
			}
		},
		Report: func(_ context.Context, id string, status romm.InstallStatus, reason string) error {
			r.reports <- report{id, status, reason}
			return nil
		},
		MultiFileGames: true,
		Classify:       func(err error) Failure { return r.classes[err] },
	}
}

func (r *rig) claim(ctx context.Context) ([]romm.InstallRequest, error) {
	r.mu.Lock()
	res := r.last
	if len(r.results) > 0 {
		res, r.results = r.results[0], r.results[1:]
		r.last = res
	}
	r.mu.Unlock()
	r.claims <- claimCall{at: r.clock.Now()}
	return res.reqs, res.err
}

func (r *rig) socket(ctx context.Context, events func(romm.SocketEvent)) error {
	select {
	case err := <-r.sockErr:
		return err
	default:
	}
	select {
	case r.sockets <- events:
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-r.sockErr:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *rig) queue(results ...claimResult) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.results = append(r.results, results...)
}

func (r *rig) blockGame(id int) chan error {
	ch := make(chan error)
	r.mu.Lock()
	r.block[id] = ch
	r.mu.Unlock()
	return ch
}

func (r *rig) failGame(id int, errs ...error) {
	r.mu.Lock()
	r.errs[id] = append(r.errs[id], errs...)
	r.mu.Unlock()
}

func (r *rig) start() (*Watcher, func() error) {
	w := NewWatcher(r.cfg)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	exited := make(chan struct{})
	go func() {
		done <- w.Run(ctx)
		close(exited)
	}()
	r.t.Cleanup(func() {
		cancel()
		select {
		case <-exited:
		case <-time.After(wait):
			r.t.Error("Run did not end")
		}
	})
	return w, func() error {
		select {
		case err := <-done:
			return err
		case <-time.After(wait):
			r.t.Fatal("Run did not end")
			return nil
		}
	}
}

func (r *rig) waitClaim() claimCall {
	r.t.Helper()
	select {
	case c := <-r.claims:
		return c
	case <-time.After(wait):
		r.t.Fatal("no claim")
		return claimCall{}
	}
}

func (r *rig) noClaim() {
	r.t.Helper()
	select {
	case <-r.claims:
		r.t.Fatal("unexpected claim")
	case <-time.After(50 * time.Millisecond):
	}
}

func (r *rig) waitUpdate(id string, s State) {
	r.t.Helper()
	timeout := time.After(wait)
	for {
		select {
		case u := <-r.updates:
			if u.RequestID == id && u.State == s {
				return
			}
		case <-timeout:
			r.t.Fatalf("no %s update for %s", s, id)
		}
	}
}

func (r *rig) waitReport(want report) {
	r.t.Helper()
	select {
	case got := <-r.reports:
		if got != want {
			r.t.Fatalf("report = %+v, want %+v", got, want)
		}
	case <-time.After(wait):
		r.t.Fatalf("no report, want %+v", want)
	}
}

func (r *rig) noReport() {
	r.t.Helper()
	select {
	case got := <-r.reports:
		r.t.Fatalf("unexpected report %+v", got)
	default:
	}
}

func (r *rig) waitDownload(id int) {
	r.t.Helper()
	select {
	case got := <-r.downloads:
		if got != id {
			r.t.Fatalf("download of %d, want %d", got, id)
		}
	case <-time.After(wait):
		r.t.Fatalf("no download of %d", id)
	}
}

func (r *rig) noDownload() {
	r.t.Helper()
	select {
	case got := <-r.downloads:
		r.t.Fatalf("unexpected download of %d", got)
	case <-time.After(50 * time.Millisecond):
	}
}

func (r *rig) waitOnline(want online) {
	r.t.Helper()
	select {
	case got := <-r.onlines:
		if got != want {
			r.t.Fatalf("online = %+v, want %+v", got, want)
		}
	case <-time.After(wait):
		r.t.Fatalf("no online, want %+v", want)
	}
}

func (r *rig) waitSocket() func(romm.SocketEvent) {
	r.t.Helper()
	select {
	case ev := <-r.sockets:
		return ev
	case <-time.After(wait):
		r.t.Fatal("no socket")
		return nil
	}
}

func (r *rig) wantStates(want ...State) {
	r.t.Helper()
	var got []State
	for len(r.updates) > 0 {
		got = append(got, (<-r.updates).State)
	}
	if !slices.Equal(got, want) {
		r.t.Fatalf("states = %v, want %v", got, want)
	}
}

func req(id string, rom int, minute int) romm.InstallRequest {
	return romm.InstallRequest{ID: id, RomID: rom, CreatedAt: time.Date(2026, 12, 24, 11, minute, 0, 0, time.UTC)}
}

func done(id string) report { return report{id, romm.InstallDone, ""} }

func TestWatchClaimsOnStart(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("b", 2, 5), req("a", 1, 1)}})
	r.start()
	if c := r.waitClaim(); !c.at.Equal(r.clock.Now()) {
		t.Fatalf("claim at %v", c.at)
	}
	r.waitOnline(online{true, ViaPoll})
	r.waitReport(done("a"))
	r.waitReport(done("b"))
	r.noClaim()
}

func TestWatchFollowsSchedule(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.start()
	start := r.waitClaim().at
	for _, d := range []time.Duration{120, 240, 480} {
		r.clock.waitAfter(t, d*time.Second)
		r.clock.Advance(d * time.Second)
		if c := r.waitClaim(); c.at.Sub(start) != d*time.Second {
			t.Fatalf("claim %v after the last, want %v", c.at.Sub(start), d*time.Second)
		}
		start = start.Add(d * time.Second)
	}
}

func TestWatchInputClaimsAfterQuiet(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	w, _ := r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(45 * time.Second)
	w.Input()
	if c := r.waitClaim(); !c.at.Equal(r.clock.Now()) {
		t.Fatalf("claim at %v", c.at)
	}
}

func TestWatchWarmClaims(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	w, _ := r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(31 * time.Second)
	w.Warm()
	c := r.waitClaim()
	if d := c.at.Sub(r.clock.Now()); d > time.Second {
		t.Fatalf("claim %v after warm", d)
	}
}

func TestWatchWarmDebounced(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	w, _ := r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(10 * time.Second)
	w.Warm()
	r.noClaim()
}

func TestWatchRetryLaterWaitsForClaim(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.failGame(1, errOffline)
	r.start()
	r.waitClaim()
	r.waitDownload(1)
	r.noDownload()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(120 * time.Second)
	r.waitClaim()
	r.waitDownload(1)
	r.waitReport(done("a"))
}

func TestWatchFreeRetries(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.failGame(1, errBusy)
	w, _ := r.start()
	r.waitClaim()
	r.waitDownload(1)
	r.clock.waitAfter(t, 120*time.Second)
	w.Free()
	r.waitDownload(1)
	r.waitReport(done("a"))
	r.noClaim()
}

func drained(t *testing.T, ch chan struct{}) {
	t.Helper()
	deadline := time.Now().Add(wait)
	for len(ch) > 0 {
		if time.Now().After(deadline) {
			t.Fatal("signal not taken")
		}
		runtime.Gosched()
	}
}

func TestWatchFreeDuringDownloadRetries(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	release := r.blockGame(1)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	w, _ := r.start()
	r.waitClaim()
	r.waitDownload(1)
	w.Free()
	drained(t, w.free)
	release <- errBusy
	r.waitDownload(1)
	release <- nil
	r.waitReport(done("a"))
	r.noClaim()
}

func TestWatchFreeWithoutRetryDoesNothing(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	w, _ := r.start()
	r.waitClaim()
	r.waitReport(done("a"))
	r.waitDownload(1)
	w.Free()
	r.noDownload()
}

func TestWatchSettledNotRepeated(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.start()
	r.waitClaim()
	r.waitReport(done("a"))
	r.waitDownload(1)
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(120 * time.Second)
	r.waitClaim()
	r.noDownload()
	r.noReport()
}

func TestWatchTransientClaimErrorContinues(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(
		claimResult{},
		claimResult{err: &romm.StatusError{Code: http.StatusBadGateway}},
		claimResult{err: errors.New("dial")},
		claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}},
	)
	r.start()
	r.waitClaim()
	r.waitOnline(online{true, ViaPoll})
	for _, d := range []time.Duration{120, 240, 480} {
		r.clock.waitAfter(t, d*time.Second)
		r.clock.Advance(d * time.Second)
		r.waitClaim()
	}
	r.waitOnline(online{false, ViaPoll})
	r.waitOnline(online{true, ViaPoll})
	r.waitReport(done("a"))
}

func TestWatchFatalEnds(t *testing.T) {
	for _, code := range []int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound} {
		r := newRig(t, ModeAdaptive)
		r.queue(claimResult{err: &romm.StatusError{Code: code}})
		_, end := r.start()
		err := end()
		var se *romm.StatusError
		if !errors.As(err, &se) || se.Code != code {
			t.Fatalf("Run = %v, want HTTP %d", err, code)
		}
	}
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{err: &romm.StatusError{Code: http.StatusUnauthorized}})
	_, end := r.start()
	if err := end(); !romm.IsUnauthorized(err) {
		t.Fatalf("Run = %v", err)
	}
}

func TestWatchFatalLaterClaimEnds(t *testing.T) {
	r := newRig(t, ModeLive)
	r.queue(claimResult{}, claimResult{err: &romm.StatusError{Code: http.StatusUnauthorized}})
	_, end := r.start()
	r.waitClaim()
	ev := r.waitSocket()
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	if err := end(); !romm.IsUnauthorized(err) {
		t.Fatalf("Run = %v", err)
	}
}

func TestWatchFatalHandleEnds(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.classes[errFatal] = FailFatal
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.failGame(1, errFatal)
	_, end := r.start()
	if err := end(); !errors.Is(err, errFatal) {
		t.Fatalf("Run = %v", err)
	}
}

func TestWatchEndsWithContext(t *testing.T) {
	r := newRig(t, ModeLive)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.blockGame(1)
	w := NewWatcher(r.cfg)
	ctx, cancel := context.WithCancel(context.Background())
	end := make(chan error, 1)
	go func() { end <- w.Run(ctx) }()
	r.waitDownload(1)
	r.waitSocket()
	cancel()
	select {
	case err := <-end:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(wait):
		t.Fatal("Run did not end")
	}
	r.wantStates(StateQueued, StateDownloading)
}

func TestWatchLiveClaimsOnQueued(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	r.waitOnline(online{true, ViaPoll})
	ev := r.waitSocket()
	r.queue(claimResult{}, claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaSocket})
	r.waitClaim()
	ev(romm.SocketEvent{Kind: romm.SocketInstallQueued, Request: req("a", 1, 1)})
	r.waitClaim()
	r.waitReport(done("a"))
}

func TestWatchLiveNoScheduleWhileConnected(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	ev := r.waitSocket()
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitClaim()
	r.clock.Advance(3600 * time.Second)
	r.noClaim()
}

func TestWatchLiveCancelStopsDownload(t *testing.T) {
	r := newRig(t, ModeLive)
	r.blockGame(1)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1), req("b", 2, 2)}})
	r.start()
	r.waitClaim()
	ev := r.waitSocket()
	r.waitDownload(1)
	ev(romm.SocketEvent{Kind: romm.SocketInstallCancelled, Request: romm.InstallRequest{ID: "a"}})
	r.waitUpdate("a", StateCancelled)
	r.waitDownload(2)
	r.waitReport(done("b"))
	r.noReport()
}

func TestWatchLiveCancelDropsQueued(t *testing.T) {
	r := newRig(t, ModeLive)
	release := r.blockGame(1)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1), req("b", 2, 2), req("c", 3, 3)}})
	r.start()
	r.waitClaim()
	ev := r.waitSocket()
	r.waitDownload(1)
	ev(romm.SocketEvent{Kind: romm.SocketInstallCancelled, Request: romm.InstallRequest{ID: "b"}})
	ev(romm.SocketEvent{Kind: romm.SocketInstallQueued})
	r.waitClaim()
	release <- nil
	r.waitReport(done("a"))
	r.waitDownload(3)
	r.waitReport(done("c"))
	r.noDownload()
}

func TestWatchReconnectBackoffCapsAndResets(t *testing.T) {
	r := newRig(t, ModeLive)
	waits := []time.Duration{5, 10, 20, 40, 80, 160, 300, 300}
	for range waits {
		r.sockErr <- errors.New("refused")
	}
	r.start()
	r.waitClaim()
	for _, d := range waits {
		r.clock.waitAfter(t, d*time.Second)
		r.clock.Advance(d * time.Second)
	}
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaPoll})
	r.waitOnline(online{true, ViaSocket})
	r.sockErr <- errors.New("dropped")
	r.waitOnline(online{true, ViaPoll})
	r.clock.waitAfter(t, 5*time.Second)
}

func TestWatchReclaimKeepsBackoffStep(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	release := r.blockGame(1)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.start()
	start := r.waitClaim().at
	r.waitDownload(1)
	for range 10 {
		r.clock.waitAfter(t, 30*time.Second)
		r.clock.Advance(30 * time.Second)
		r.waitClaim()
	}
	release <- nil
	r.waitReport(done("a"))
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(120 * time.Second)
	if c := r.waitClaim(); c.at.Sub(start) != 420*time.Second {
		t.Fatalf("claim %v after start, want 7m0s", c.at.Sub(start))
	}
}

func TestWatchLiveFallsBackToPolling(t *testing.T) {
	r := newRig(t, ModeLive)
	r.sockErr <- errors.New("refused")
	r.sockErr <- errors.New("refused")
	r.start()
	start := r.waitClaim().at
	r.waitOnline(online{true, ViaPoll})
	r.clock.waitAfter(t, 5*time.Second)
	r.clock.Advance(5 * time.Second)
	r.clock.waitAfter(t, 10*time.Second)
	r.clock.Advance(115 * time.Second)
	if c := r.waitClaim(); c.at.Sub(start) != 120*time.Second {
		t.Fatalf("claim %v after start", c.at.Sub(start))
	}
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaSocket})
	r.noClaim()
	r.sockErr <- errors.New("dropped")
	r.waitOnline(online{true, ViaPoll})
	r.clock.waitAfter(t, 5*time.Second)
}

func TestWatchReclaimCancelsMissing(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.blockGame(1)
	r.queue(
		claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}},
		claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}},
		claimResult{},
	)
	r.start()
	start := r.waitClaim().at
	r.waitDownload(1)
	r.clock.waitAfter(t, 30*time.Second)
	r.clock.Advance(30 * time.Second)
	if c := r.waitClaim(); c.at.Sub(start) != 30*time.Second {
		t.Fatalf("claim %v after start", c.at.Sub(start))
	}
	r.clock.waitAfter(t, 30*time.Second)
	r.clock.Advance(30 * time.Second)
	r.waitClaim()
	r.waitUpdate("a", StateCancelled)
	r.noReport()
}

func TestCheckHandlesAll(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.failGame(2, errOffline)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("c", 3, 3), req("a", 1, 1), req("b", 2, 2)}})
	if err := Check(context.Background(), r.claim, r.cfg.Handler); err != nil {
		t.Fatalf("Check: %v", err)
	}
	r.waitClaim()
	r.waitReport(done("a"))
	r.waitReport(done("c"))
	r.noReport()
	r.noClaim()
}

func TestCheckFatal(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.queue(claimResult{err: &romm.StatusError{Code: http.StatusUnauthorized}})
	if err := Check(context.Background(), r.claim, r.cfg.Handler); !romm.IsUnauthorized(err) {
		t.Fatalf("Check = %v", err)
	}
	r.classes[errFatal] = FailFatal
	r.failGame(1, errFatal)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1), req("b", 2, 2)}})
	if err := Check(context.Background(), r.claim, r.cfg.Handler); !errors.Is(err, errFatal) {
		t.Fatalf("Check = %v", err)
	}
	r.noReport()
}

func TestWatchScheduleWithTickingClock(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.clock.tick = time.Nanosecond
	r.start()
	r.waitClaim()
	for _, want := range []time.Duration{120, 240, 480, 480} {
		var got time.Duration
		select {
		case got = <-r.clock.afters:
		case <-time.After(wait):
			t.Fatalf("no wait, want %v", want*time.Second)
		}
		if got.Round(time.Second) != want*time.Second {
			t.Fatalf("wait %v, want %v", got, want*time.Second)
		}
		r.clock.Advance(got)
		r.waitClaim()
	}
}

func TestWatchConnectThenDropStaysDown(t *testing.T) {
	r := newRig(t, ModeLive)
	proceed := make(chan struct{})
	returning := make(chan struct{})
	gate := make(chan struct{})
	var mu sync.Mutex
	calls, claims := 0, 0
	r.cfg.Socket = func(ctx context.Context, events func(romm.SocketEvent)) error {
		mu.Lock()
		calls++
		first := calls == 1
		mu.Unlock()
		if !first {
			<-ctx.Done()
			return ctx.Err()
		}
		<-proceed
		events(romm.SocketEvent{Kind: romm.SocketConnected})
		close(returning)
		return errors.New("dropped")
	}
	r.cfg.Claim = func(ctx context.Context) ([]romm.InstallRequest, error) {
		reqs, err := r.claim(ctx)
		mu.Lock()
		claims++
		hold := claims == 2
		mu.Unlock()
		if hold {
			<-gate
		}
		return reqs, err
	}
	w, _ := r.start()
	start := r.waitClaim().at
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(31 * time.Second)
	w.Warm()
	r.waitClaim()
	close(proceed)
	<-returning
	close(gate)
	r.clock.waitAfter(t, 5*time.Second)
	r.clock.Advance(5 * time.Second)
	r.clock.Advance(115 * time.Second)
	timeout := time.After(wait)
	for {
		select {
		case c := <-r.claims:
			if c.at.Sub(start) == 151*time.Second {
				return
			}
		case <-timeout:
			t.Fatal("no scheduled claim with the socket down")
		}
	}
}

func TestWatchCancelAfterRetryLaterSettles(t *testing.T) {
	cancelled := false
	l := &loop{
		settled: map[string]bool{},
		running: &download{req: req("a", 1, 1), cancel: func(cause error) { cancelled = cancelled || errors.Is(cause, ErrServerCancelled) }},
		freed:   true,
	}
	if err := l.event(context.Background(), romm.SocketEvent{Kind: romm.SocketInstallCancelled, Request: romm.InstallRequest{ID: "a"}}); err != nil {
		t.Fatalf("event: %v", err)
	}
	if err := l.done(finished{outcome: OutcomeRetryLater}); err != nil {
		t.Fatalf("done: %v", err)
	}
	if !cancelled || len(l.queue) != 0 || !l.settled["a"] {
		t.Fatalf("cancelled %v, queue %+v, settled %v", cancelled, l.queue, l.settled)
	}
}

func TestWatchFailedClaimWithSocketUpStaysOnline(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	r.waitOnline(online{true, ViaPoll})
	ev := r.waitSocket()
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaSocket})
	r.waitClaim()
	r.queue(claimResult{err: errors.New("dial")})
	ev(romm.SocketEvent{Kind: romm.SocketInstallQueued})
	r.waitClaim()
	ev(romm.SocketEvent{Kind: romm.SocketInstallQueued})
	r.waitClaim()
	if n := len(r.onlines); n != 0 {
		t.Fatalf("online changed %d times, first %+v", n, <-r.onlines)
	}
	r.sockErr <- errors.New("dropped")
	r.waitOnline(online{false, ViaPoll})
}

func TestCheckStopped(t *testing.T) {
	r := newRig(t, ModeAdaptive)
	r.blockGame(1)
	r.queue(claimResult{reqs: []romm.InstallRequest{req("a", 1, 1), req("b", 2, 2)}})
	ctx, cancel := context.WithCancel(context.Background())
	end := make(chan error, 1)
	go func() { end <- Check(ctx, r.claim, r.cfg.Handler) }()
	r.waitDownload(1)
	cancel()
	select {
	case err := <-end:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Check = %v", err)
		}
	case <-time.After(wait):
		t.Fatal("Check did not end")
	}
	r.wantStates(StateQueued, StateDownloading)
	r.noReport()
}

func TestWatchLiveRetriesParkedWhileConnected(t *testing.T) {
	r := newRig(t, ModeLive)
	r.queue(claimResult{}, claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.failGame(1, errOffline)
	r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	ev := r.waitSocket()
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitClaim()
	r.waitDownload(1)
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(120 * time.Second)
	r.waitClaim()
	r.waitDownload(1)
	r.waitReport(done("a"))
}

func TestWatchLiveRetriesFailedClaimWhileConnected(t *testing.T) {
	r := newRig(t, ModeLive)
	r.queue(claimResult{}, claimResult{err: errors.New("dial")}, claimResult{reqs: []romm.InstallRequest{req("a", 1, 1)}})
	r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(30 * time.Second)
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(120 * time.Second)
	r.waitClaim()
	r.waitReport(done("a"))
}

func TestWatchLiveRetriesFollowBackoff(t *testing.T) {
	r := newRig(t, ModeLive)
	r.queue(claimResult{}, claimResult{err: errors.New("dial")})
	r.start()
	r.waitClaim()
	r.clock.waitAfter(t, 120*time.Second)
	r.clock.Advance(30 * time.Second)
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	start := r.waitClaim().at
	for _, d := range []time.Duration{120, 240, 480, 480} {
		r.clock.waitAfter(t, d*time.Second)
		r.clock.Advance(d * time.Second)
		if c := r.waitClaim(); c.at.Sub(start) != d*time.Second {
			t.Fatalf("claim %v after the last, want %v", c.at.Sub(start), d*time.Second)
		}
		start = start.Add(d * time.Second)
	}
}

func TestWatchLiveFirstConnectSkipsRecentClaim(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	r.waitOnline(online{true, ViaPoll})
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaSocket})
	r.noClaim()
}

func TestWatchLiveFirstConnectClaimsAfterQuiet(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	ev := r.waitSocket()
	r.clock.Advance(30 * time.Second)
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitClaim()
}

func TestWatchLiveReconnectClaims(t *testing.T) {
	r := newRig(t, ModeLive)
	r.start()
	r.waitClaim()
	ev := r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitOnline(online{true, ViaPoll})
	r.waitOnline(online{true, ViaSocket})
	r.sockErr <- errors.New("dropped")
	r.waitOnline(online{true, ViaPoll})
	r.clock.waitAfter(t, 5*time.Second)
	r.clock.Advance(5 * time.Second)
	ev = r.waitSocket()
	ev(romm.SocketEvent{Kind: romm.SocketConnected})
	r.waitClaim()
}
