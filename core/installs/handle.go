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

type Handler struct {
	deps     Deps
	updates  func(Update)
	attempts map[string]int
}

func NewHandler(d Deps, updates func(Update)) *Handler {
	return &Handler{deps: d, updates: updates, attempts: map[string]int{}}
}

func (h *Handler) Handle(ctx context.Context, r romm.InstallRequest) (Outcome, error) {
	game, err := h.deps.Lookup(ctx, r.RomID)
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
		return h.report(ctx, u, romm.InstallAlreadyInstalled, "")
	}
	h.emit(u, StateDownloading)
	if err := h.deps.Download(ctx, game.ID, chooseFile(game, r.FileIDs), func(library.Progress) {}); err != nil {
		return h.failed(ctx, u, err)
	}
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
		return h.cancelled(u), nil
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
	case FailFatal:
		return 0, fmt.Errorf("install request %s: %w", u.RequestID, err)
	}
	return h.report(ctx, u, romm.InstallFailed, reason)
}

func (h *Handler) report(ctx context.Context, u Update, status romm.InstallStatus, reason string) (Outcome, error) {
	if err := h.deps.Report(ctx, u.RequestID, status, reason); err != nil {
		switch {
		case settled(err):
			delete(h.attempts, u.RequestID)
			return OutcomeDropped, nil
		case ctx.Err() != nil:
			return h.cancelled(u), nil
		case h.deps.Classify(err) == FailFatal:
			return 0, fmt.Errorf("reporting install request %s: %w", u.RequestID, err)
		}
		return OutcomeRetryLater, nil
	}
	delete(h.attempts, u.RequestID)
	u.Reason = reason
	h.emit(u, State(status))
	return OutcomeReported, nil
}

func settled(err error) bool {
	var se *romm.StatusError
	return romm.IsNotFound(err) || errors.As(err, &se) && se.Code == http.StatusConflict
}

func (h *Handler) cancelled(u Update) Outcome {
	delete(h.attempts, u.RequestID)
	h.emit(u, StateCancelled)
	return OutcomeDropped
}

func (h *Handler) emit(u Update, s State) {
	u.State = s
	h.updates(u)
}
