package installs

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const maxAttempts = 3

const (
	reasonUnsupported = "This device does not support "
	reasonMulti       = "Multi-file games are not supported"
	reasonKeptFailing = "Download kept failing"
	reasonGone        = "Game is gone from the server"
	reasonFull        = "Card is full"
	reasonStorage     = "Could not save the game"
	reasonDamaged     = "The download was damaged"
)

var ErrServerCancelled = errors.New("RomM cancelled the install request")

type pendingReport struct {
	update Update
	status romm.InstallStatus
	shown  bool
}

type Handler struct {
	deps     Deps
	updates  func(Update)
	attempts map[string]int
	pending  map[string]pendingReport
}

func NewHandler(d Deps, updates func(Update)) *Handler {
	return &Handler{deps: d, updates: updates, attempts: map[string]int{}, pending: map[string]pendingReport{}}
}

func (h *Handler) Handle(ctx context.Context, r romm.InstallRequest) (Outcome, error) {
	if p, ok := h.pending[r.ID]; ok {
		return h.send(ctx, p)
	}
	game, err := h.deps.Lookup(ctx, r)
	u := Update{RequestID: r.ID, GameID: r.RomID, Name: game.Name, Platform: game.Platform}
	h.emit(u, StateQueued)
	switch {
	case err != nil:
		return h.failed(ctx, u, err)
	case !game.Supported:
		return h.report(ctx, u, romm.InstallFailed, reasonUnsupported+game.Platform)
	case game.Kind == library.KindMulti && !h.deps.MultiFileGames:
		return h.report(ctx, u, romm.InstallFailed, reasonMulti)
	case game.Installed:
		u.LaunchPath = game.LaunchPath
		return h.report(ctx, u, romm.InstallAlreadyInstalled, "")
	}
	h.emit(u, StateDownloading)
	p, err := h.deps.Download(ctx, game.ID, chooseFile(game, r.FileIDs), func(library.Progress) {})
	if err != nil {
		return h.failed(ctx, u, err)
	}
	u.LaunchPath, u.Placed = p.LaunchPath, p.Placed
	return h.report(ctx, u, romm.InstallDone, "")
}

func chooseFile(game Game, ids []int) int {
	if game.Kind == library.KindMulti {
		return 0
	}
	for _, id := range ids {
		if _, ok := game.FileNames[id]; ok {
			return id
		}
	}
	return 0
}

func (h *Handler) failed(ctx context.Context, u Update, err error) (Outcome, error) {
	if ctx.Err() != nil {
		return h.cancelled(ctx, u), nil
	}
	var reason string
	switch h.deps.Classify(err) {
	case FailOffline, FailBusy:
		return OutcomeRetryLater, nil
	case FailTransient:
		h.attempts[u.RequestID]++
		if h.attempts[u.RequestID] < maxAttempts {
			return OutcomeRetryLater, nil
		}
		reason = reasonKeptFailing
	case FailGone:
		reason = reasonGone
	case FailFull:
		reason = reasonFull
	case FailStorage:
		reason = reasonStorage
	case FailDamaged:
		reason = reasonDamaged
	default:
		return 0, fmt.Errorf("install request %s: %w", u.RequestID, err)
	}
	return h.report(ctx, u, romm.InstallFailed, reason)
}

func (h *Handler) report(ctx context.Context, u Update, status romm.InstallStatus, reason string) (Outcome, error) {
	u.State, u.Reason = State(status), reason
	return h.send(ctx, pendingReport{update: u, status: status})
}

func (h *Handler) send(ctx context.Context, p pendingReport) (Outcome, error) {
	id := p.update.RequestID
	err := h.deps.Report(ctx, id, p.status, p.update.Reason)
	switch {
	case err == nil:
		h.settle(p)
		return OutcomeReported, nil
	case settled(err):
		h.settle(p)
		return OutcomeDropped, nil
	case ctx.Err() != nil:
		h.show(&p)
	default:
		switch h.deps.Classify(err) {
		case FailOffline, FailBusy, FailTransient, FailGone, FailFull, FailStorage, FailDamaged:
		default:
			return 0, fmt.Errorf("reporting install request %s: %w", id, err)
		}
	}
	h.pending[id] = p
	return OutcomeRetryLater, nil
}

func (h *Handler) settle(p pendingReport) {
	delete(h.attempts, p.update.RequestID)
	delete(h.pending, p.update.RequestID)
	h.show(&p)
}

func (h *Handler) show(p *pendingReport) {
	if !p.shown {
		h.updates(p.update)
		p.shown = true
	}
}

func settled(err error) bool {
	var se *romm.StatusError
	return romm.IsNotFound(err) || errors.As(err, &se) && se.Code == http.StatusConflict
}

func (h *Handler) cancelled(ctx context.Context, u Update) Outcome {
	delete(h.attempts, u.RequestID)
	if errors.Is(context.Cause(ctx), ErrServerCancelled) {
		h.emit(u, StateCancelled)
	}
	return OutcomeDropped
}

func (h *Handler) emit(u Update, s State) {
	u.State = s
	h.updates(u)
}
