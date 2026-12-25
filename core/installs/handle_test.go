package installs

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

type report struct {
	ID     string
	Status romm.InstallStatus
	Reason string
}

type fake struct {
	game        Game
	placement   Placement
	lookupErr   error
	downloadErr []error
	onDownload  func()
	reportErr   []error
	multi       bool
	lookups     int
	downloads   [][2]int
	reports     []report
	updates     []Update
	classes     map[error]Failure
}

var (
	errOffline   = errors.New("offline")
	errBusy      = errors.New("busy")
	errTransient = errors.New("transient")
	errGone      = errors.New("gone")
	errFull      = errors.New("full")
	errStorage   = errors.New("storage")
	errDamaged   = errors.New("damaged")
	errFatal     = errors.New("fatal")
)

func newFake() *fake {
	return &fake{
		game:      Game{ID: 7, Name: "Tetris", Platform: "Nintendo DS", PlatformSlug: "nds", Kind: library.KindSingle, Supported: true, FileNames: map[int]string{11: "a.nds", 12: "b.nds"}, LaunchPath: "/roms/nds/Tetris.nds"},
		placement: Placement{LaunchPath: "/roms/nds/b.nds", Placed: []string{"/roms/nds/b.nds", "/roms/nds/b.sav"}},
		classes: map[error]Failure{
			errOffline: FailOffline, errBusy: FailBusy, errTransient: FailTransient, errGone: FailGone,
			errFull: FailFull, errStorage: FailStorage, errDamaged: FailDamaged, errFatal: FailFatal,
		},
	}
}

func next(q *[]error) error {
	if len(*q) == 0 {
		return nil
	}
	err := (*q)[0]
	*q = (*q)[1:]
	return err
}

func (f *fake) handler() *Handler {
	return NewHandler(Deps{
		Lookup: func(context.Context, romm.InstallRequest) (Game, error) {
			f.lookups++
			if f.lookupErr != nil {
				return Game{}, f.lookupErr
			}
			return f.game, nil
		},
		Download: func(_ context.Context, gameID, fileID int, progress func(library.Progress)) (Placement, error) {
			progress(library.Progress{})
			f.downloads = append(f.downloads, [2]int{gameID, fileID})
			if f.onDownload != nil {
				f.onDownload()
			}
			if err := next(&f.downloadErr); err != nil {
				return Placement{}, err
			}
			return f.placement, nil
		},
		Report: func(_ context.Context, id string, status romm.InstallStatus, reason string) error {
			f.reports = append(f.reports, report{id, status, reason})
			return next(&f.reportErr)
		},
		MultiFileGames: f.multi,
		Classify:       func(err error) Failure { return f.classes[err] },
	}, func(u Update) { f.updates = append(f.updates, u) })
}

func request() romm.InstallRequest {
	return romm.InstallRequest{ID: "r1", RomID: 7, FileIDs: []int{99, 12, 11}}
}

func (f *fake) update(state State, reason string) Update {
	u := Update{RequestID: "r1", GameID: 7, Name: f.game.Name, Platform: f.game.Platform, State: state, Reason: reason}
	switch state {
	case StateDone:
		u.LaunchPath, u.Placed = f.placement.LaunchPath, f.placement.Placed
	case StateAlreadyInstalled:
		u.LaunchPath = f.game.LaunchPath
	}
	return u
}

func handle(t *testing.T, h *Handler, want Outcome) {
	t.Helper()
	got, err := h.Handle(context.Background(), request())
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if got != want {
		t.Fatalf("outcome = %v, want %v", got, want)
	}
}

func (f *fake) check(t *testing.T, reports []report, updates []Update) {
	t.Helper()
	if !reflect.DeepEqual(f.reports, reports) {
		t.Fatalf("reports = %+v, want %+v", f.reports, reports)
	}
	if !reflect.DeepEqual(f.updates, updates) {
		t.Fatalf("updates = %+v, want %+v", f.updates, updates)
	}
}

func (f *fake) checkFailed(t *testing.T, reason string) {
	t.Helper()
	f.check(t, []report{{"r1", romm.InstallFailed, reason}}, []Update{f.update(StateQueued, ""), f.update(StateFailed, reason)})
}

func TestHandleUnsupportedPlatform(t *testing.T) {
	f := newFake()
	f.game.Supported = false
	handle(t, f.handler(), OutcomeReported)
	f.checkFailed(t, "This device does not support Nintendo DS")
	if f.downloads != nil {
		t.Fatalf("downloads = %v", f.downloads)
	}
}

func TestHandleMultiRefused(t *testing.T) {
	f := newFake()
	f.game.Kind = library.KindMulti
	handle(t, f.handler(), OutcomeReported)
	f.checkFailed(t, "Multi-file games are not supported")
	if f.downloads != nil {
		t.Fatalf("downloads = %v", f.downloads)
	}
}

func TestHandleMultiDownloadsWhole(t *testing.T) {
	f := newFake()
	f.multi = true
	f.game.Kind = library.KindMulti
	handle(t, f.handler(), OutcomeReported)
	if !reflect.DeepEqual(f.downloads, [][2]int{{7, 0}}) {
		t.Fatalf("downloads = %v", f.downloads)
	}
}

func TestHandleAlreadyInstalled(t *testing.T) {
	f := newFake()
	f.game.Installed = true
	handle(t, f.handler(), OutcomeReported)
	f.check(t, []report{{"r1", romm.InstallAlreadyInstalled, ""}},
		[]Update{f.update(StateQueued, ""), f.update(StateAlreadyInstalled, "")})
	if f.downloads != nil {
		t.Fatalf("downloads = %v", f.downloads)
	}
}

func (f *fake) checkDone(t *testing.T, fileID int) {
	t.Helper()
	f.check(t, []report{{"r1", romm.InstallDone, ""}},
		[]Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateDone, "")})
	if !reflect.DeepEqual(f.downloads, [][2]int{{7, fileID}}) {
		t.Fatalf("downloads = %v", f.downloads)
	}
}

func TestHandleDone(t *testing.T) {
	f := newFake()
	handle(t, f.handler(), OutcomeReported)
	f.checkDone(t, 12)
}

func TestHandleNestedWithoutMatchLetsGroutPick(t *testing.T) {
	f := newFake()
	f.game.Kind = library.KindNested
	f.game.FileNames = map[int]string{5: "a.nds"}
	handle(t, f.handler(), OutcomeReported)
	f.checkDone(t, 0)
}

func TestHandleUnknownGameInstalls(t *testing.T) {
	f := newFake()
	h := f.handler()
	var seen romm.InstallRequest
	h.deps.Lookup = func(_ context.Context, r romm.InstallRequest) (Game, error) {
		seen = r
		return f.game, nil
	}
	handle(t, h, OutcomeReported)
	f.checkDone(t, 12)
	if !reflect.DeepEqual(seen, request()) {
		t.Fatalf("looked up %+v", seen)
	}
}

func TestHandleBusyKeepsAttempts(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errTransient, errTransient, errBusy, errTransient}
	h := f.handler()
	handle(t, h, OutcomeRetryLater)
	handle(t, h, OutcomeRetryLater)
	f.updates = nil
	handle(t, h, OutcomeRetryLater)
	f.check(t, nil, []Update{f.update(StateQueued, ""), f.update(StateDownloading, "")})
	if h.attempts["r1"] != 2 {
		t.Fatalf("attempts = %d", h.attempts["r1"])
	}
	handle(t, h, OutcomeReported)
	if !reflect.DeepEqual(f.reports, []report{{"r1", romm.InstallFailed, "Download kept failing"}}) {
		t.Fatalf("reports = %+v", f.reports)
	}
}

func TestHandleWaitsForBusy(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errBusy}
	h := f.handler()
	handle(t, h, OutcomeRetryLater)
	f.check(t, nil, []Update{f.update(StateQueued, ""), f.update(StateDownloading, "")})
	handle(t, h, OutcomeReported)
	if !reflect.DeepEqual(f.reports, []report{{"r1", romm.InstallDone, ""}}) {
		t.Fatalf("reports = %+v", f.reports)
	}
}

func TestHandleOfflineNotCounted(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errOffline, errOffline, errOffline, errOffline}
	h := f.handler()
	for range 4 {
		handle(t, h, OutcomeRetryLater)
	}
	handle(t, h, OutcomeReported)
	if !reflect.DeepEqual(f.reports, []report{{"r1", romm.InstallDone, ""}}) {
		t.Fatalf("reports = %+v", f.reports)
	}
}

func TestHandleTransientThreeTimes(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errTransient, errTransient, errTransient}
	h := f.handler()
	handle(t, h, OutcomeRetryLater)
	handle(t, h, OutcomeRetryLater)
	f.updates = nil
	handle(t, h, OutcomeReported)
	f.check(t, []report{{"r1", romm.InstallFailed, "Download kept failing"}},
		[]Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateFailed, "Download kept failing")})
	if len(h.attempts) != 0 {
		t.Fatalf("attempts = %v", h.attempts)
	}
}

func TestHandleImmediateReasons(t *testing.T) {
	cases := []struct {
		err    error
		reason string
	}{
		{errGone, "Game is gone from the server"},
		{errFull, "Card is full"},
		{errStorage, "Could not save the game"},
		{errDamaged, "The download was damaged"},
	}
	for _, c := range cases {
		t.Run(c.reason, func(t *testing.T) {
			f := newFake()
			f.downloadErr = []error{c.err}
			handle(t, f.handler(), OutcomeReported)
			f.check(t, []report{{"r1", romm.InstallFailed, c.reason}},
				[]Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateFailed, c.reason)})
		})
	}
}

func TestHandleLookupFailures(t *testing.T) {
	f := newFake()
	f.lookupErr = errOffline
	f.game = Game{}
	h := f.handler()
	handle(t, h, OutcomeRetryLater)
	f.check(t, nil, []Update{f.update(StateQueued, "")})
	f.updates = nil
	f.lookupErr = errGone
	handle(t, h, OutcomeReported)
	f.checkFailed(t, "Game is gone from the server")
}

func TestHandleCancelledByRomM(t *testing.T) {
	f := newFake()
	ctx, cancel := context.WithCancelCause(context.Background())
	f.onDownload = func() { cancel(ErrServerCancelled) }
	f.downloadErr = []error{errStorage}
	h := f.handler()
	got, err := h.Handle(ctx, request())
	if err != nil || got != OutcomeDropped {
		t.Fatalf("Handle = %v, %v", got, err)
	}
	f.check(t, nil, []Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateCancelled, "")})
}

func TestHandleStoppedEmitsNothingFinal(t *testing.T) {
	f := newFake()
	ctx, cancel := context.WithCancel(context.Background())
	f.onDownload = cancel
	f.downloadErr = []error{errStorage}
	h := f.handler()
	got, err := h.Handle(ctx, request())
	if err != nil || got != OutcomeDropped {
		t.Fatalf("Handle = %v, %v", got, err)
	}
	f.check(t, nil, []Update{f.update(StateQueued, ""), f.update(StateDownloading, "")})
}

func TestHandleReportGoneDropped(t *testing.T) {
	for _, code := range []int{http.StatusNotFound, http.StatusConflict} {
		cases := []struct {
			name   string
			set    func(*fake)
			status romm.InstallStatus
			states []State
			reason string
		}{
			{"done", func(*fake) {}, romm.InstallDone, []State{StateQueued, StateDownloading, StateDone}, ""},
			{"already", func(f *fake) { f.game.Installed = true }, romm.InstallAlreadyInstalled, []State{StateQueued, StateAlreadyInstalled}, ""},
			{"failed", func(f *fake) { f.downloadErr = []error{errFull} }, romm.InstallFailed, []State{StateQueued, StateDownloading, StateFailed}, "Card is full"},
		}
		for _, c := range cases {
			t.Run(fmt.Sprint(code, c.name), func(t *testing.T) {
				f := newFake()
				c.set(f)
				f.reportErr = []error{fmt.Errorf("report: %w", &romm.StatusError{Code: code})}
				h := f.handler()
				handle(t, h, OutcomeDropped)
				var updates []Update
				for _, state := range c.states {
					reason := ""
					if state == StateFailed {
						reason = c.reason
					}
					updates = append(updates, f.update(state, reason))
				}
				f.check(t, []report{{"r1", c.status, c.reason}}, updates)
				if len(h.pending) != 0 {
					t.Fatalf("pending = %v", h.pending)
				}
			})
		}
	}
}

func TestHandleResendsReport(t *testing.T) {
	for _, failure := range []error{errOffline, errTransient} {
		t.Run(failure.Error(), func(t *testing.T) {
			f := newFake()
			f.reportErr = []error{failure, failure}
			h := f.handler()
			handle(t, h, OutcomeRetryLater)
			handle(t, h, OutcomeRetryLater)
			done := report{"r1", romm.InstallDone, ""}
			f.check(t, []report{done, done}, []Update{f.update(StateQueued, ""), f.update(StateDownloading, "")})
			handle(t, h, OutcomeReported)
			f.check(t, []report{done, done, done},
				[]Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateDone, "")})
			if f.lookups != 1 || len(f.downloads) != 1 {
				t.Fatalf("lookups = %d, downloads = %v", f.lookups, f.downloads)
			}
			if len(h.pending) != 0 || len(h.attempts) != 0 {
				t.Fatalf("pending = %v, attempts = %v", h.pending, h.attempts)
			}
		})
	}
}

func TestHandleResendsFailedReason(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errDamaged}
	f.reportErr = []error{errOffline}
	h := f.handler()
	handle(t, h, OutcomeRetryLater)
	handle(t, h, OutcomeReported)
	failed := report{"r1", romm.InstallFailed, "The download was damaged"}
	f.check(t, []report{failed, failed},
		[]Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateFailed, failed.Reason)})
}

func TestHandleCancelAfterDownloadKeepsReport(t *testing.T) {
	f := newFake()
	ctx, cancel := context.WithCancel(context.Background())
	f.onDownload = cancel
	f.reportErr = []error{context.Canceled}
	h := f.handler()
	got, err := h.Handle(ctx, request())
	if err != nil || got != OutcomeRetryLater {
		t.Fatalf("Handle = %v, %v", got, err)
	}
	done := report{"r1", romm.InstallDone, ""}
	updates := []Update{f.update(StateQueued, ""), f.update(StateDownloading, ""), f.update(StateDone, "")}
	f.check(t, []report{done}, updates)
	handle(t, h, OutcomeReported)
	f.check(t, []report{done, done}, updates)
	if f.lookups != 1 || len(f.downloads) != 1 {
		t.Fatalf("lookups = %d, downloads = %v", f.lookups, f.downloads)
	}
}

func TestHandleUnknownFailure(t *testing.T) {
	unknown := errors.New("unknown")
	for _, class := range []Failure{0, FailFatal + 1} {
		for name, set := range map[string]func(*fake){
			"download": func(f *fake) { f.downloadErr = []error{unknown} },
			"report":   func(f *fake) { f.reportErr = []error{unknown} },
		} {
			t.Run(fmt.Sprint(class, name), func(t *testing.T) {
				f := newFake()
				f.classes[unknown] = class
				set(f)
				_, err := f.handler().Handle(context.Background(), request())
				if !errors.Is(err, unknown) {
					t.Fatalf("err = %v", err)
				}
				for _, r := range f.reports {
					if r.Status == romm.InstallFailed {
						t.Fatalf("reports = %+v", f.reports)
					}
				}
			})
		}
	}
}

func TestHandleCountsAttemptsPerRequest(t *testing.T) {
	f := newFake()
	f.downloadErr = []error{errTransient, errTransient, errTransient, errTransient, errTransient}
	h := f.handler()
	other := request()
	other.ID = "r2"
	for _, r := range []romm.InstallRequest{request(), other, request(), other} {
		if got, err := h.Handle(context.Background(), r); err != nil || got != OutcomeRetryLater {
			t.Fatalf("Handle %s = %v, %v", r.ID, got, err)
		}
	}
	handle(t, h, OutcomeReported)
	if !reflect.DeepEqual(f.reports, []report{{"r1", romm.InstallFailed, "Download kept failing"}}) {
		t.Fatalf("reports = %+v", f.reports)
	}
	if h.attempts["r2"] != 2 {
		t.Fatalf("attempts = %v", h.attempts)
	}
}

func TestHandleFatal(t *testing.T) {
	cases := map[string]func(*fake){
		"lookup":   func(f *fake) { f.lookupErr = errFatal },
		"download": func(f *fake) { f.downloadErr = []error{errFatal} },
		"report":   func(f *fake) { f.reportErr = []error{errFatal} },
	}
	for name, set := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFake()
			set(f)
			_, err := f.handler().Handle(context.Background(), request())
			if !errors.Is(err, errFatal) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}
