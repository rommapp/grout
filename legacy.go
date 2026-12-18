package grout

import (
	"context"

	"github.com/rommapp/grout/core/savesync/engine"
)

func (g *Grout) LegacyGames(ctx context.Context) ([]engine.LegacyGame, error) {
	cfg, src, w, err := g.checkSync()
	if err != nil {
		return nil, err
	}
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	if !g.writer.TryRLock() {
		return nil, newError(CodeBusy, errBusy)
	}
	defer g.writer.RUnlock()
	s, err := g.prepareSync(ctx, cfg, src, w)
	if err != nil {
		return nil, err
	}
	ids, err := s.lib.LocalGames(ctx)
	if err != nil {
		return nil, classify(ctx, err, CodeStorage)
	}
	var games []engine.Game
	for _, id := range ids {
		game, err := legacyGame(ctx, s, id)
		if err != nil {
			if ctx.Err() != nil {
				return nil, syncError(ctx, err)
			}
			g.log.Warn("legacy check skipped a game", "game", id, "err", err)
			continue
		}
		games = append(games, game)
	}
	out, err := s.eng.Legacy(ctx, games)
	if err != nil {
		return nil, syncError(ctx, err)
	}
	return out, nil
}

func legacyGame(ctx context.Context, s syncSession, id int) (engine.Game, error) {
	info, err := s.lib.FetchInfo(ctx, id)
	if err != nil {
		return engine.Game{}, err
	}
	fileID, err := s.lib.ChannelFile(ctx, id)
	if err != nil {
		return engine.Game{}, err
	}
	return engine.Game{ID: id, Name: info.Name, RomFileID: fileID}, nil
}
