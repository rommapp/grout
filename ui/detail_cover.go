package ui

import (
	"context"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

const (
	detailCoverWidth  = 640
	detailCoverHeight = 480
)

var (
	cachedCover = (*grout.Grout).CachedCover
	gameCover   = (*grout.Grout).GameCover
)

func (s *screens) coverSection(gameID int) (gaba.Section, bool, func()) {
	none := func() {}
	path, cached, err := cachedCover(s.g, s.ctx, gameID)
	if err != nil {
		gaba.GetLogger().Error("unable to look up the cover", "game", gameID, "error", err)
		return gaba.Section{}, false, none
	}
	if path == "" {
		return gaba.Section{}, false, none
	}
	if cached {
		return gaba.NewImageSection("", path, detailCoverWidth, detailCoverHeight, icons.TextAlignCenter), true, none
	}
	load := gaba.NewImageLoad()
	ctx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err := gameCover(s.g, ctx, gameID, func(p library.Progress) {
			if p.BytesTotal > 0 {
				load.SetProgress(float64(p.BytesDone) / float64(p.BytesTotal))
			}
		})
		if err != nil || got == "" {
			if err != nil && ctx.Err() == nil {
				gaba.GetLogger().Warn("unable to download the cover", "game", gameID, "error", err)
			}
			load.Fail()
			return
		}
		load.Ready(got)
	}()
	stop := func() {
		cancel()
		<-done
	}
	return gaba.NewLoadingImageSection("", localize("game_details_downloading_art", "Downloading cover art..."), load, detailCoverWidth, detailCoverHeight, icons.TextAlignCenter), true, stop
}
