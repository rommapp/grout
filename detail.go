package grout

import (
	"context"
	"errors"
	"fmt"

	"github.com/rommapp/grout/core/library"
)

var ErrGameNotFound = errors.New("game is not in the library")

func (g *Grout) GameDetail(ctx context.Context, gameID int) (library.GameDetail, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return library.GameDetail{}, err
	}
	defer end()
	d, ok, err := g.snapshot().GameDetail(ctx, gameID)
	if err != nil {
		return library.GameDetail{}, classify(ctx, err, CodeStorage)
	}
	if !ok {
		return library.GameDetail{}, newError(CodeBadRequest, fmt.Errorf("game %d: %w", gameID, ErrGameNotFound))
	}
	return d, nil
}

func (g *Grout) LibraryReady(ctx context.Context) (bool, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return false, err
	}
	defer end()
	ok, err := g.snapshot().Ready(ctx)
	if err != nil {
		return false, classify(ctx, err, CodeStorage)
	}
	return ok, nil
}
