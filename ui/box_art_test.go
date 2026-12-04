package ui

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
)

func stubCovers(t *testing.T, paths func(ids []int) (map[int]string, error), fetch func(ctx context.Context, ids []int) (grout.CoverSyncResult, error)) {
	t.Helper()
	oldPaths, oldFetch := coverPaths, fetchCovers
	t.Cleanup(func() { coverPaths, fetchCovers = oldPaths, oldFetch })
	coverPaths = func(_ *grout.Grout, _ context.Context, ids []int) (map[int]string, error) { return paths(ids) }
	fetchCovers = func(_ *grout.Grout, ctx context.Context, ids []int) (grout.CoverSyncResult, error) {
		return fetch(ctx, ids)
	}
}

func boxArtGames() ([]library.Game, []gaba.MenuItem) {
	games := []library.Game{{ID: 1, Name: "A"}, {ID: 2, Name: "B"}, {ID: 3, Name: "C"}}
	items := make([]gaba.MenuItem, len(games))
	for i, g := range games {
		items[i] = gaba.MenuItem{Text: g.Name, Metadata: g}
	}
	return games, items
}

func TestBoxArtItems(t *testing.T) {
	_, items := boxArtGames()
	boxArtItems(items, map[int]string{1: "/c/1.png", 3: "/c/3.png"})
	got := []string{items[0].ImageFilename, items[1].ImageFilename, items[2].ImageFilename}
	want := []string{"/c/1.png", "", "/c/3.png"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ImageFilename = %v, want %v", got, want)
	}
}

func TestGamesListOptionsBoxArt(t *testing.T) {
	var calls, fetched atomic.Int32
	stubCovers(t,
		func(ids []int) (map[int]string, error) {
			calls.Add(1)
			return map[int]string{1: "/c/1.png"}, nil
		},
		func(ctx context.Context, ids []int) (grout.CoverSyncResult, error) {
			fetched.Add(1)
			return grout.CoverSyncResult{}, nil
		})

	s := &screens{ctx: context.Background()}
	games, items := boxArtGames()
	options := gamesListOptions(false, "Games", items, false, "Menu")
	s.prepareBoxArt(config.Config{ShowBoxArt: true, ArtKind: config.ArtKindMarquee}, games, items, &options)
	s.covers.stop()
	if !options.ShowImages || calls.Load() != 1 || items[0].ImageFilename != "/c/1.png" {
		t.Errorf("on: ShowImages=%v calls=%d image=%q", options.ShowImages, calls.Load(), items[0].ImageFilename)
	}
	if fetched.Load() != 1 {
		t.Errorf("on: fetches = %d, want 1", fetched.Load())
	}

	calls.Store(0)
	fetched.Store(0)
	games, items = boxArtGames()
	options = gamesListOptions(false, "Games", items, false, "Menu")
	s.prepareBoxArt(config.Config{ShowBoxArt: false, ArtKind: config.ArtKindMarquee}, games, items, &options)
	s.covers.stop()
	if options.ShowImages || calls.Load() != 0 || fetched.Load() != 0 || items[0].ImageFilename != "" {
		t.Errorf("off: ShowImages=%v calls=%d fetches=%d image=%q", options.ShowImages, calls.Load(), fetched.Load(), items[0].ImageFilename)
	}
}

func TestGamesListOptionsBoxArtPathError(t *testing.T) {
	stubCovers(t,
		func(ids []int) (map[int]string, error) { return nil, errors.New("boom") },
		func(ctx context.Context, ids []int) (grout.CoverSyncResult, error) {
			return grout.CoverSyncResult{}, nil
		})
	s := &screens{ctx: context.Background()}
	games, items := boxArtGames()
	options := gamesListOptions(false, "Games", items, false, "Menu")
	s.prepareBoxArt(config.Config{ShowBoxArt: true, ArtKind: config.ArtKindMarquee}, games, items, &options)
	s.covers.stop()
	if options.ShowImages || items[0].ImageFilename != "" {
		t.Errorf("ShowImages=%v image=%q, want none after a path error", options.ShowImages, items[0].ImageFilename)
	}
}

func TestCoverFetchStopsWhenListCloses(t *testing.T) {
	var c coverFetch
	started := make(chan struct{})
	var returned atomic.Bool
	c.start(context.Background(), func(ctx context.Context) error {
		close(started)
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		returned.Store(true)
		return ctx.Err()
	})
	<-started
	c.stop()
	if !returned.Load() {
		t.Error("stop returned before the fetch did")
	}
	c.stop()
}

func TestCoverFetchStopsBeforeDownloads(t *testing.T) {
	s := testScreens(t)
	on, kind := true, config.ArtKindBox2D
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{ShowBoxArt: &on, ArtKind: &kind}); err != nil {
		t.Fatal(err)
	}
	started := make(chan struct{})
	var returned atomic.Bool
	stubCovers(t,
		func(ids []int) (map[int]string, error) { return map[int]string{}, nil },
		func(ctx context.Context, ids []int) (grout.CoverSyncResult, error) {
			close(started)
			<-ctx.Done()
			returned.Store(true)
			return grout.CoverSyncResult{}, ctx.Err()
		})
	previousList := showList
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		<-started
		return &gaba.ListResult{Items: o.Items, Selected: []int{0, 1}, Action: gaba.ListActionSelected}, nil
	}
	t.Cleanup(func() { showList = previousList })
	previousFailures := showFailures
	showFailures = func(string) {}
	t.Cleanup(func() { showFailures = previousFailures })
	var stoppedAtDownload atomic.Bool
	stubDownloadManager(t, nil, func() { stoppedAtDownload.Store(returned.Load()) })
	games, _ := boxArtGames()
	if _, err := s.drawGames(Outcome{}, games); err != nil {
		t.Fatal(err)
	}
	if !stoppedAtDownload.Load() {
		t.Error("the cover fetch was still running when the downloads started")
	}
}

func TestCoverFetchSkippedWithoutArt(t *testing.T) {
	var calls, fetched atomic.Int32
	stubCovers(t,
		func(ids []int) (map[int]string, error) { calls.Add(1); return nil, nil },
		func(ctx context.Context, ids []int) (grout.CoverSyncResult, error) {
			fetched.Add(1)
			return grout.CoverSyncResult{}, nil
		})
	s := &screens{ctx: context.Background()}
	games, items := boxArtGames()
	options := gamesListOptions(false, "Games", items, false, "Menu")
	s.prepareBoxArt(config.Config{ShowBoxArt: true, ArtKind: config.ArtKindNone}, games, items, &options)
	s.covers.stop()
	if calls.Load() != 0 || fetched.Load() != 0 || options.ShowImages {
		t.Errorf("calls=%d fetches=%d ShowImages=%v, want none", calls.Load(), fetched.Load(), options.ShowImages)
	}
}
