package grout

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/test/fakeromm"
)

func coverPathOf(id int) string {
	return "/assets/romm/resources/roms/" + strconv.Itoa(id) + "/cover/small.png"
}

func coverServer(t *testing.T, n int) *fakeromm.Server {
	t.Helper()
	srv := gbaServer(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	srv.Platforms[0].RomCount = n
	srv.Roms = fakeromm.Roms(1, 1, n, base)
	srv.Assets = map[string][]byte{}
	for i := range srv.Roms {
		id := srv.Roms[i].ID
		srv.Roms[i].PathCoverSmall = "roms/" + strconv.Itoa(id) + "/cover/small.png"
		srv.Assets[coverPathOf(id)] = pngData(t)
	}
	return srv
}

func refreshed(t *testing.T, srv *fakeromm.Server) *Grout {
	t.Helper()
	g := connected(t, srv)
	if _, err := g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	return g
}

func coverFiles(t *testing.T, g *Grout) []string {
	t.Helper()
	entries, err := os.ReadDir(g.coverDir())
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestGameCoverFetchesThenCaches(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	ctx := context.Background()
	p, err := g.GameCover(ctx, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(g.dataDir, "covers", "1.png"); p != want {
		t.Fatalf("path = %q, want %q", p, want)
	}
	if !validCover(p) {
		t.Fatal("cover is not a PNG")
	}
	if n := len(srv.CallsTo(coverPathOf(1))); n != 1 {
		t.Fatalf("requests = %d", n)
	}
	again, err := g.GameCover(ctx, 1, nil)
	if err != nil || again != p {
		t.Fatalf("second = %q, %v", again, err)
	}
	if n := len(srv.CallsTo(coverPathOf(1))); n != 1 {
		t.Fatalf("requests after cache = %d", n)
	}
}

func TestGameCoverUnknownGame(t *testing.T) {
	g := refreshed(t, coverServer(t, 2))
	_, err := g.GameCover(context.Background(), 99, nil)
	wantCode(t, err, CodeBadRequest)
	if !strings.Contains(err.Error(), ErrGameNotFound.Error()) {
		t.Fatalf("err = %v", err)
	}
}

func TestGameCoverNoArt(t *testing.T) {
	srv := coverServer(t, 2)
	srv.Mutate(func() { srv.Roms[0].PathCoverSmall = "" })
	g := refreshed(t, srv)
	p, err := g.GameCover(context.Background(), 1, nil)
	if p != "" || err != nil {
		t.Fatalf("no cover field = %q, %v", p, err)
	}
	g.cfgMu.Lock()
	g.cfg.ArtKind = config.ArtKindNone
	g.cfgMu.Unlock()
	p, err = g.GameCover(context.Background(), 2, nil)
	if p != "" || err != nil {
		t.Fatalf("art none = %q, %v", p, err)
	}
	if n := len(srv.CallsTo(coverPathOf(1))) + len(srv.CallsTo(coverPathOf(2))); n != 0 {
		t.Fatalf("requests = %d", n)
	}
}

func TestGameCoverServerError(t *testing.T) {
	srv := coverServer(t, 2)
	srv.SetPathStatus(coverPathOf(1), 500)
	g := refreshed(t, srv)
	_, err := g.GameCover(context.Background(), 1, nil)
	wantCode(t, err, CodeServerUnreachable)
	if files := coverFiles(t, g); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
}

func TestGameCoverBadImageLeavesNoFile(t *testing.T) {
	srv := coverServer(t, 2)
	srv.Mutate(func() { srv.Assets[coverPathOf(1)] = []byte("<html><body>nope</body></html>") })
	g := refreshed(t, srv)
	ctx := context.Background()
	if _, err := g.GameCover(ctx, 1, nil); err == nil {
		t.Fatal("bad image accepted")
	}
	if files := coverFiles(t, g); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
	srv.Mutate(func() { srv.Assets[coverPathOf(1)] = pngData(t) })
	p, err := g.GameCover(ctx, 1, nil)
	if err != nil || p == "" {
		t.Fatalf("after fix = %q, %v", p, err)
	}
}

func TestGameCoverDuringRefresh(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	gt := block(t, srv)
	done := make(chan error, 1)
	go func() {
		_, err := g.Refresh(context.Background(), RefreshOptions{Full: true}, nil)
		done <- err
	}()
	<-gt.entered
	p, err := g.GameCover(context.Background(), 1, nil)
	if err != nil || p == "" {
		t.Fatalf("cover during refresh = %q, %v", p, err)
	}
	gt.unblock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestSyncCoversProgressAndCancel(t *testing.T) {
	srv := coverServer(t, 3)
	g := refreshed(t, srv)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var calls int
	res, err := g.SyncCovers(ctx, func(library.Progress) {
		calls++
		cancel()
	})
	wantCode(t, err, CodeCancelled)
	if res.Fetched != 1 || calls != 1 {
		t.Fatalf("res = %+v, calls = %d", res, calls)
	}
	if !fileExists(g.coverPath(1)) {
		t.Fatal("first cover missing")
	}
	full, err := g.SyncCovers(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if full.Fetched != 2 || full.Skipped != 1 || full.Failed != 0 {
		t.Fatalf("full = %+v", full)
	}
}

func TestGameCoverRefetchesEmptyFile(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	if err := os.MkdirAll(g.coverDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(g.coverPath(1), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := g.GameCover(context.Background(), 1, nil)
	if err != nil || !validCover(p) {
		t.Fatalf("cover = %q, %v", p, err)
	}
	if n := len(srv.CallsTo(coverPathOf(1))); n != 1 {
		t.Fatalf("requests = %d", n)
	}
}

func TestSyncCoversStopsWhenServerGone(t *testing.T) {
	srv := coverServer(t, 3)
	g := refreshed(t, srv)
	res, err := g.SyncCovers(context.Background(), func(library.Progress) {
		srv.Close()
	})
	wantCode(t, err, CodeServerUnreachable)
	if res.Fetched != 1 || res.Failed != 0 {
		t.Fatalf("res = %+v", res)
	}
	if n := len(srv.CallsTo(coverPathOf(3))); n != 0 {
		t.Fatalf("requests for game 3 = %d", n)
	}
}

func TestSyncCoversStopsOnForbidden(t *testing.T) {
	srv := coverServer(t, 3)
	srv.SetPathStatus(coverPathOf(1), 403)
	g := refreshed(t, srv)
	res, err := g.SyncCovers(context.Background(), nil)
	wantCode(t, err, CodeForbidden)
	if res.Fetched != 0 || res.Failed != 0 {
		t.Fatalf("res = %+v", res)
	}
	if n := len(srv.CallsTo(coverPathOf(2))); n != 0 {
		t.Fatalf("requests for game 2 = %d", n)
	}
}

func TestSyncCoversKeepsGoingAfterOneBadCover(t *testing.T) {
	srv := coverServer(t, 3)
	srv.SetPathStatus(coverPathOf(1), 500)
	g := refreshed(t, srv)
	res, err := g.SyncCovers(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Fetched != 2 || res.Failed != 1 {
		t.Fatalf("res = %+v", res)
	}
}

func TestRefreshDropsStaleCovers(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	dir := g.coverDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	valid := pngData(t)
	for name, data := range map[string][]byte{
		"1.png":  valid,
		"99.png": valid,
		"2.png":  []byte("not a png"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	files := coverFiles(t, g)
	if len(files) != 1 || files[0] != "1.png" {
		t.Fatalf("files = %v", files)
	}
}

func writeCovers(t *testing.T, g *Grout, ids ...int) {
	t.Helper()
	if err := os.MkdirAll(g.coverDir(), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if err := os.WriteFile(g.coverPath(id), pngData(t), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSetHostNewURLClearsCovers(t *testing.T) {
	srvA := coverServer(t, 2)
	g := refreshed(t, srvA)
	writeCovers(t, g, 1, 2)
	srvB := coverServer(t, 2)
	if err := g.SetHost(config.Host{RootURI: srvB.URL(), Token: "t"}); err != nil {
		t.Fatal(err)
	}
	if files := coverFiles(t, g); len(files) != 0 {
		t.Fatalf("covers after move = %v", files)
	}
	if _, err := g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := g.GameCover(context.Background(), 1, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(srvB.CallsTo(coverPathOf(1))); n != 1 {
		t.Fatalf("requests to new server = %d", n)
	}
}

func TestCoverPathsNeverFetches(t *testing.T) {
	srv := coverServer(t, 3)
	srv.Mutate(func() { srv.Roms[2].PathCoverSmall = "" })
	g := refreshed(t, srv)
	writeCovers(t, g, 1)
	got, err := g.CoverPaths(context.Background(), []int{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[1] != g.coverPath(1) || got[2] != g.coverPath(2) {
		t.Fatalf("paths = %v", got)
	}
	if _, ok := got[3]; ok {
		t.Fatal("game without a cover source listed")
	}
	if n := len(srv.CallsTo(coverPathOf(1))) + len(srv.CallsTo(coverPathOf(2))); n != 0 {
		t.Fatalf("requests = %d", n)
	}
}

func TestCoverPathsArtKindNone(t *testing.T) {
	g := refreshed(t, coverServer(t, 2))
	g.cfgMu.Lock()
	g.cfg.ArtKind = config.ArtKindNone
	g.cfgMu.Unlock()
	got, err := g.CoverPaths(context.Background(), []int{1, 2})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("paths = %v, %v", got, err)
	}
}

func TestFetchCoversOnlyMissing(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	writeCovers(t, g, 1)
	res, err := g.FetchCovers(context.Background(), []int{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if res.Fetched != 1 || res.Skipped != 1 || res.Failed != 0 {
		t.Fatalf("res = %+v", res)
	}
	if n := len(srv.CallsTo(coverPathOf(1))); n != 0 {
		t.Fatalf("requests for game 1 = %d", n)
	}
	if n := len(srv.CallsTo(coverPathOf(2))); n != 1 {
		t.Fatalf("requests for game 2 = %d", n)
	}
}

func TestFetchCoversStopsOnCancel(t *testing.T) {
	srv := coverServer(t, 3)
	g := refreshed(t, srv)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv.SetPathHook(coverPathOf(1), cancel)
	_, err := g.FetchCovers(ctx, []int{1, 2, 3})
	wantCode(t, err, CodeCancelled)
	if n := len(srv.CallsTo(coverPathOf(2))) + len(srv.CallsTo(coverPathOf(3))); n != 0 {
		t.Fatalf("later requests = %d", n)
	}
}

func TestClearCoversRemovesThem(t *testing.T) {
	g := refreshed(t, coverServer(t, 2))
	writeCovers(t, g, 1, 2)
	if err := g.ClearCovers(context.Background()); err != nil {
		t.Fatal(err)
	}
	if files := coverFiles(t, g); len(files) != 0 {
		t.Fatalf("files = %v", files)
	}
}

func TestClearCoversBusy(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	writeCovers(t, g, 1, 2)
	gt := block(t, srv)
	done := refreshAsync(g, context.Background())
	<-gt.entered
	wantCode(t, g.ClearCovers(context.Background()), CodeBusy)
	if files := coverFiles(t, g); len(files) != 2 {
		t.Fatalf("files = %v", files)
	}
	gt.unblock()
	if out := <-done; out.err != nil {
		t.Fatal(out.err)
	}
}

func TestSetHostSameURLKeepsCovers(t *testing.T) {
	srv := coverServer(t, 2)
	g := refreshed(t, srv)
	writeCovers(t, g, 1, 2)
	if err := g.SetHost(config.Host{RootURI: srv.URL(), Token: "t2"}); err != nil {
		t.Fatal(err)
	}
	if files := coverFiles(t, g); len(files) != 2 {
		t.Fatalf("covers after same url = %v", files)
	}
}

func TestGameCoverReportsBytes(t *testing.T) {
	srv := coverServer(t, 1)
	g := refreshed(t, srv)
	var last library.Progress
	calls := 0
	if _, err := g.GameCover(context.Background(), 1, func(p library.Progress) {
		calls++
		last = p
	}); err != nil {
		t.Fatal(err)
	}
	size := int64(len(pngData(t)))
	if calls == 0 || last.Stage != library.StageArt || last.BytesDone != size || last.BytesTotal != size {
		t.Fatalf("calls = %d, last = %+v, size = %d", calls, last, size)
	}
}

func TestCachedCoverBeforeAndAfterFetch(t *testing.T) {
	srv := coverServer(t, 1)
	g := refreshed(t, srv)
	ctx := context.Background()
	p, cached, err := g.CachedCover(ctx, 1)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(g.dataDir, "covers", "1.png"); p != want || cached {
		t.Fatalf("before fetch = %q, %v", p, cached)
	}
	if n := len(srv.CallsTo(coverPathOf(1))); n != 0 {
		t.Fatalf("requests = %d", n)
	}
	if _, err := g.GameCover(ctx, 1, nil); err != nil {
		t.Fatal(err)
	}
	p, cached, err = g.CachedCover(ctx, 1)
	if err != nil || !cached || p == "" {
		t.Fatalf("after fetch = %q, %v, %v", p, cached, err)
	}
}

func TestCachedCoverNoSource(t *testing.T) {
	srv := coverServer(t, 1)
	srv.Roms[0].PathCoverSmall = ""
	g := refreshed(t, srv)
	p, cached, err := g.CachedCover(context.Background(), 1)
	if err != nil || p != "" || cached {
		t.Fatalf("no source = %q, %v, %v", p, cached, err)
	}
}

func TestCachedCoverArtKindNone(t *testing.T) {
	srv := coverServer(t, 1)
	g := refreshed(t, srv)
	g.cfgMu.Lock()
	g.cfg.ArtKind = config.ArtKindNone
	g.cfgMu.Unlock()
	p, cached, err := g.CachedCover(context.Background(), 1)
	if err != nil || p != "" || cached {
		t.Fatalf("art kind none = %q, %v, %v", p, cached, err)
	}
}

func TestCachedCoverUnknownGame(t *testing.T) {
	srv := coverServer(t, 1)
	g := refreshed(t, srv)
	_, _, err := g.CachedCover(context.Background(), 99)
	wantCode(t, err, CodeBadRequest)
}
