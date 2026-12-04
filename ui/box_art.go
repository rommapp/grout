package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

var showList = gaba.List
var coverPaths = (*grout.Grout).CoverPaths
var fetchCovers = (*grout.Grout).FetchCovers

type coverFetch struct {
	cancel context.CancelFunc
	done   chan struct{}
}

func (c *coverFetch) start(ctx context.Context, fetch func(context.Context) error) {
	c.stop()
	ctx, c.cancel = context.WithCancel(ctx)
	done := make(chan struct{})
	c.done = done
	go func() {
		defer close(done)
		err := fetch(ctx)
		if err == nil {
			return
		}
		logger := gaba.GetLogger()
		if grout.CodeOf(err) == grout.CodeCancelled || ctx.Err() != nil {
			logger.Debug("cover fetch stopped", "error", err)
		} else {
			logger.Warn("cover fetch failed", "error", err)
		}
	}()
}

func (c *coverFetch) stop() {
	if c.cancel == nil {
		return
	}
	c.cancel()
	<-c.done
	c.cancel = nil
	c.done = nil
}

func boxArtItems(items []gaba.MenuItem, paths map[int]string) {
	for i := range items {
		g, ok := items[i].Metadata.(library.Game)
		if !ok {
			continue
		}
		items[i].ImageFilename = paths[g.ID]
	}
}

func (s *screens) prepareBoxArt(cfg config.Config, games []library.Game, items []gaba.MenuItem, options *gaba.ListOptions) {
	if !cfg.ShowBoxArt || cfg.ArtKind == config.ArtKindNone {
		return
	}
	ids := make([]int, len(games))
	for i, g := range games {
		ids[i] = g.ID
	}
	paths, err := coverPaths(s.g, s.ctx, ids)
	if err != nil {
		gaba.GetLogger().Warn("unable to load the cover paths", "error", err)
	} else {
		boxArtItems(items, paths)
		options.ShowImages = true
	}
	s.covers.start(s.ctx, func(ctx context.Context) error {
		_, err := fetchCovers(s.g, ctx, ids)
		return err
	})
}
