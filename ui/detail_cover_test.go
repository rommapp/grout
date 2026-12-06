package ui

import (
	"context"
	"errors"
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

func stubDetailCover(t *testing.T, cached func(*grout.Grout, context.Context, int) (string, bool, error), fetch func(*grout.Grout, context.Context, int, func(library.Progress)) (string, error)) {
	t.Helper()
	oldCached, oldFetch := cachedCover, gameCover
	cachedCover, gameCover = cached, fetch
	t.Cleanup(func() { cachedCover, gameCover = oldCached, oldFetch })
}

func noFetch(t *testing.T) func(*grout.Grout, context.Context, int, func(library.Progress)) (string, error) {
	return func(*grout.Grout, context.Context, int, func(library.Progress)) (string, error) {
		t.Error("the cover was fetched")
		return "", nil
	}
}

func TestCoverSectionCachedShowsImageWithoutFetching(t *testing.T) {
	stubDetailCover(t, func(*grout.Grout, context.Context, int) (string, bool, error) {
		return "/covers/1.png", true, nil
	}, noFetch(t))
	s := &screens{ctx: context.Background()}
	section, ok, stop := s.coverSection(1)
	defer stop()
	if !ok || section.ImageLoad != nil || len(section.ImagePaths) != 1 || section.ImagePaths[0] != "/covers/1.png" {
		t.Fatalf("section = %+v, ok = %v", section, ok)
	}
}

func TestCoverSectionNoCover(t *testing.T) {
	for name, cached := range map[string]func(*grout.Grout, context.Context, int) (string, bool, error){
		"no source": func(*grout.Grout, context.Context, int) (string, bool, error) { return "", false, nil },
		"error":     func(*grout.Grout, context.Context, int) (string, bool, error) { return "", false, errors.New("broken") },
	} {
		t.Run(name, func(t *testing.T) {
			stubDetailCover(t, cached, noFetch(t))
			s := &screens{ctx: context.Background()}
			_, ok, stop := s.coverSection(1)
			stop()
			if ok {
				t.Fatal("a cover section was shown")
			}
		})
	}
}

func TestCoverSectionDownloadsWithProgress(t *testing.T) {
	release := make(chan struct{})
	reported := make(chan struct{})
	stubDetailCover(t, func(*grout.Grout, context.Context, int) (string, bool, error) {
		return "/covers/1.png", false, nil
	}, func(_ *grout.Grout, _ context.Context, id int, progress func(library.Progress)) (string, error) {
		progress(library.Progress{Stage: library.StageArt, BytesDone: 25, BytesTotal: 100})
		close(reported)
		<-release
		return "/covers/1.png", nil
	})
	s := &screens{ctx: context.Background()}
	section, ok, stop := s.coverSection(1)
	if !ok || section.ImageLoad == nil {
		t.Fatalf("section = %+v, ok = %v", section, ok)
	}
	<-reported
	if state, progress, _ := section.ImageLoad.Snapshot(); state != gaba.ImageLoading || progress != 0.25 {
		t.Fatalf("while loading = %v %v", state, progress)
	}
	close(release)
	stop()
	if state, _, path := section.ImageLoad.Snapshot(); state != gaba.ImageReady || path != "/covers/1.png" {
		t.Fatalf("after = %v %q", state, path)
	}
}

func TestCoverSectionFailureHidesImage(t *testing.T) {
	stubDetailCover(t, func(*grout.Grout, context.Context, int) (string, bool, error) {
		return "/covers/1.png", false, nil
	}, func(*grout.Grout, context.Context, int, func(library.Progress)) (string, error) {
		return "", errors.New("unreachable")
	})
	s := &screens{ctx: context.Background()}
	section, _, stop := s.coverSection(1)
	stop()
	if state, _, _ := section.ImageLoad.Snapshot(); state != gaba.ImageFailed {
		t.Fatalf("state = %v", state)
	}
}

func TestCoverSectionStopCancelsDownload(t *testing.T) {
	cancelled := make(chan struct{})
	stubDetailCover(t, func(*grout.Grout, context.Context, int) (string, bool, error) {
		return "/covers/1.png", false, nil
	}, func(_ *grout.Grout, ctx context.Context, _ int, _ func(library.Progress)) (string, error) {
		<-ctx.Done()
		close(cancelled)
		return "", ctx.Err()
	})
	s := &screens{ctx: context.Background()}
	section, _, stop := s.coverSection(1)
	stop()
	select {
	case <-cancelled:
	default:
		t.Fatal("stop returned before the download stopped")
	}
	if state, _, _ := section.ImageLoad.Snapshot(); state != gaba.ImageFailed {
		t.Fatalf("state = %v", state)
	}
}
