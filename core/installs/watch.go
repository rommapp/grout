package installs

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/rommapp/grout/core/romm"
)

type Mode string

const (
	ModeLive     Mode = "live"
	ModeAdaptive Mode = "adaptive"
)

type Via string

const (
	ViaSocket Via = "socket"
	ViaPoll   Via = "poll"
)

const (
	defaultActive   = 30 * time.Second
	defaultIdleMax  = 480 * time.Second
	warmQuiet       = 30 * time.Second
	downloadReclaim = 30 * time.Second
	reconnectFirst  = 5 * time.Second
	reconnectMax    = 300 * time.Second
)

type WatchConfig struct {
	Mode    Mode
	Active  time.Duration
	IdleMax time.Duration
	Claim   func(ctx context.Context) ([]romm.InstallRequest, error)
	Socket  func(ctx context.Context, events func(romm.SocketEvent)) error
	Handler *Handler
	Online  func(online bool, via Via)
	Now     func() time.Time
	After   func(time.Duration) <-chan time.Time
}

type Watcher struct {
	cfg   WatchConfig
	input chan struct{}
	warm  chan struct{}
	free  chan struct{}
}

func NewWatcher(cfg WatchConfig) *Watcher {
	if cfg.Active <= 0 {
		cfg.Active = defaultActive
	}
	if cfg.IdleMax <= 0 {
		cfg.IdleMax = defaultIdleMax
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.After == nil {
		cfg.After = time.After
	}
	if cfg.Online == nil {
		cfg.Online = func(bool, Via) {}
	}
	return &Watcher{cfg: cfg, input: make(chan struct{}, 1), warm: make(chan struct{}, 1), free: make(chan struct{}, 1)}
}

func (w *Watcher) Input() { signal(w.input) }

func (w *Watcher) Warm() { signal(w.warm) }

func (w *Watcher) Free() { signal(w.free) }

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (w *Watcher) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	l := &loop{
		w:        w,
		cfg:      w.cfg,
		sched:    NewSchedule(w.cfg.Active, w.cfg.IdleMax, w.cfg.Now),
		settled:  map[string]bool{},
		events:   make(chan romm.SocketEvent, 1),
		sockDone: make(chan error, 1),
		backoff:  reconnectFirst,
		finished: make(chan finished, 1),
	}
	err := l.run(ctx)
	cancel()
	l.wait()
	return err
}

type queued struct {
	req    romm.InstallRequest
	parked bool
}

type download struct {
	req    romm.InstallRequest
	cancel context.CancelCauseFunc
}

type finished struct {
	outcome Outcome
	err     error
}

type loop struct {
	w         *Watcher
	cfg       WatchConfig
	sched     *Schedule
	queue     []queued
	settled   map[string]bool
	freed     bool
	running   *download
	finished  chan finished
	lastClaim time.Time
	claimOK   bool
	online    bool
	via       Via
	reported  bool
	socketUp  bool
	connected bool
	events    chan romm.SocketEvent
	sockDone  chan error
	sockets   sync.WaitGroup
	backoff   time.Duration
	reconnect <-chan time.Time
	timerAt   time.Time
	timer     <-chan time.Time
}

func (l *loop) live() bool { return l.cfg.Mode == ModeLive && l.cfg.Socket != nil }

func (l *loop) run(ctx context.Context) error {
	if err := l.claim(ctx, true); err != nil {
		return err
	}
	if l.live() {
		l.connect(ctx)
	}
	for {
		l.startNext(ctx)
		now := l.cfg.Now()
		if at, ok := l.nextClaim(now); !ok {
			l.timer, l.timerAt = nil, time.Time{}
		} else if !at.After(now) {
			if err := l.claim(ctx, (!l.socketUp || l.retrying()) && l.sched.Due(now)); err != nil {
				return err
			}
			continue
		} else if !at.Equal(l.timerAt) {
			l.timer, l.timerAt = l.cfg.After(at.Sub(now)), at
		}
		if err := l.step(ctx); err != nil {
			return err
		}
	}
}

func (l *loop) step(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-l.timer:
		l.timer, l.timerAt = nil, time.Time{}
	case <-l.w.input:
		l.sched.Input()
	case <-l.w.warm:
		if l.cfg.Now().Sub(l.lastClaim) >= warmQuiet {
			return l.claim(ctx, false)
		}
	case <-l.w.free:
		l.freed = l.running != nil
		for i := range l.queue {
			l.queue[i].parked = false
		}
	case ev := <-l.events:
		return l.event(ctx, ev)
	case <-l.sockDone:
		select {
		case ev := <-l.events:
			if ev.Kind == romm.SocketConnected {
				l.backoff = reconnectFirst
			} else if err := l.event(ctx, ev); err != nil {
				return err
			}
		default:
		}
		l.dropped(ctx)
	case <-l.reconnect:
		l.reconnect = nil
		l.connect(ctx)
	case f := <-l.finished:
		return l.done(f)
	}
	return nil
}

func (l *loop) nextClaim(now time.Time) (time.Time, bool) {
	var at time.Time
	ok := false
	if !l.socketUp || l.retrying() {
		at, ok = l.sched.nextAt(now), true
	}
	if l.running != nil {
		if r := l.lastClaim.Add(downloadReclaim); !ok || r.Before(at) {
			at, ok = r, true
		}
	}
	return at, ok
}

func (l *loop) retrying() bool {
	return !l.claimOK || slices.ContainsFunc(l.queue, func(q queued) bool { return q.parked })
}

func (l *loop) claim(ctx context.Context, scheduled bool) error {
	l.lastClaim = l.cfg.Now()
	if scheduled {
		l.sched.Claimed()
	} else {
		l.sched.ClaimedOffSchedule()
	}
	reqs, err := l.cfg.Claim(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if romm.IsUnauthorized(err) || romm.IsForbidden(err) || romm.IsNotFound(err) {
			return err
		}
		l.claimOK = false
		if !l.socketUp {
			l.setOnline(false, ViaPoll)
		}
		return nil
	}
	l.claimOK = true
	if l.socketUp {
		l.setOnline(true, ViaSocket)
	} else {
		l.setOnline(true, ViaPoll)
	}
	l.replace(reqs)
	return nil
}

func (l *loop) replace(reqs []romm.InstallRequest) {
	l.queue = l.queue[:0]
	found := false
	for _, r := range reqs {
		if l.running != nil && r.ID == l.running.req.ID {
			found = true
			continue
		}
		if !l.settled[r.ID] {
			l.queue = append(l.queue, queued{req: r})
		}
	}
	sortQueue(l.queue)
	if l.running != nil && !found {
		l.running.cancel(ErrServerCancelled)
	}
}

func sortQueue(q []queued) {
	slices.SortStableFunc(q, func(a, b queued) int { return a.req.CreatedAt.Compare(b.req.CreatedAt) })
}

func (l *loop) setOnline(online bool, via Via) {
	if l.reported && l.online == online && l.via == via {
		return
	}
	l.reported, l.online, l.via = true, online, via
	l.cfg.Online(online, via)
}

func (l *loop) startNext(ctx context.Context) {
	if l.running != nil {
		return
	}
	i := slices.IndexFunc(l.queue, func(q queued) bool { return !q.parked })
	if i < 0 {
		return
	}
	r := l.queue[i].req
	l.queue = slices.Delete(l.queue, i, i+1)
	dctx, cancel := context.WithCancelCause(ctx)
	l.running = &download{req: r, cancel: cancel}
	go func() {
		o, err := l.cfg.Handler.Handle(dctx, r)
		l.finished <- finished{outcome: o, err: err}
	}()
}

func (l *loop) done(f finished) error {
	d := l.running
	l.running = nil
	d.cancel(nil)
	if f.err != nil {
		return f.err
	}
	freed := l.freed
	l.freed = false
	if f.outcome == OutcomeRetryLater && !l.settled[d.req.ID] {
		l.queue = append(l.queue, queued{req: d.req, parked: !freed})
		sortQueue(l.queue)
		return nil
	}
	l.settled[d.req.ID] = true
	return nil
}

func (l *loop) event(ctx context.Context, ev romm.SocketEvent) error {
	switch ev.Kind {
	case romm.SocketConnected:
		first := !l.connected
		l.socketUp, l.connected = true, true
		l.backoff = reconnectFirst
		l.setOnline(true, ViaSocket)
		if first && l.cfg.Now().Sub(l.lastClaim) < warmQuiet {
			return nil
		}
		return l.claim(ctx, false)
	case romm.SocketInstallQueued:
		return l.claim(ctx, false)
	case romm.SocketInstallCancelled:
		l.settled[ev.Request.ID] = true
		if l.running != nil && l.running.req.ID == ev.Request.ID {
			l.running.cancel(ErrServerCancelled)
			return nil
		}
		l.queue = slices.DeleteFunc(l.queue, func(q queued) bool { return q.req.ID == ev.Request.ID })
	}
	return nil
}

func (l *loop) connect(ctx context.Context) {
	l.sockets.Add(1)
	go func() {
		defer l.sockets.Done()
		err := l.cfg.Socket(ctx, func(ev romm.SocketEvent) {
			select {
			case l.events <- ev:
			case <-ctx.Done():
			}
		})
		l.sockDone <- err
	}()
}

func (l *loop) dropped(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	l.socketUp = false
	if l.via == ViaSocket {
		l.setOnline(l.claimOK, ViaPoll)
	}
	l.reconnect = l.cfg.After(l.backoff)
	l.backoff = min(l.backoff*2, reconnectMax)
}

func (l *loop) wait() {
	if l.running != nil {
		l.running.cancel(nil)
		<-l.finished
		l.running = nil
	}
	l.sockets.Wait()
}

func Check(ctx context.Context, claim func(ctx context.Context) ([]romm.InstallRequest, error), handler *Handler) error {
	reqs, err := claim(ctx)
	if err != nil {
		return err
	}
	slices.SortStableFunc(reqs, func(a, b romm.InstallRequest) int { return a.CreatedAt.Compare(b.CreatedAt) })
	for _, r := range reqs {
		if _, err := handler.Handle(ctx, r); err != nil {
			return err
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	return nil
}
