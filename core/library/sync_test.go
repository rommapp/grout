package library

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

func newSyncLibrary(t *testing.T, f *fakeromm.Server, roms ...romm.Rom) *Library {
	t.Helper()
	l := newRefreshLibrary(t, f, "gba")
	inTx(t, l.Store, func(tx *sql.Tx) error { return saveGames(tx, roms) })
	f.Mutate(func() { f.Roms = append(f.Roms, roms...) })
	return l
}

func TestChannelFileCachesUntilGameChanges(t *testing.T) {
	f := fakeromm.New(t)
	g := gameRom(1, 1, "Tetris", "", nil, nil)
	g.UpdatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l := newSyncLibrary(t, f, g)
	f.Mutate(func() { f.ChannelFiles = map[int]int{1: 77} })
	ctx := context.Background()
	for range 2 {
		id, err := l.ChannelFile(ctx, 1)
		if err != nil || id != 77 {
			t.Fatalf("ChannelFile = %d, %v", id, err)
		}
	}
	if n := len(f.CallsTo("/api/roms/1")); n != 1 {
		t.Fatalf("detail calls = %d", n)
	}
	f.Mutate(func() { f.ChannelFiles[1] = 78 })
	if _, err := l.Store.DB.Exec(`UPDATE games SET updated_at = ? WHERE id = 1`, stamp(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))); err != nil {
		t.Fatal(err)
	}
	id, err := l.ChannelFile(ctx, 1)
	if err != nil || id != 78 {
		t.Fatalf("ChannelFile = %d, %v", id, err)
	}
	if n := len(f.CallsTo("/api/roms/1")); n != 2 {
		t.Fatalf("detail calls = %d", n)
	}
}

func TestChannelFileMissing(t *testing.T) {
	f := fakeromm.New(t)
	l := newSyncLibrary(t, f, gameRom(1, 1, "Tetris", "", nil, nil))
	if _, err := l.ChannelFile(context.Background(), 1); !errors.Is(err, ErrNoChannelFile) {
		t.Fatalf("err = %v", err)
	}
	if n := count(t, l.Store, `SELECT COUNT(*) FROM channel_files`); n != 0 {
		t.Fatalf("cached rows = %d", n)
	}
}

func seedLocal(t *testing.T, l *Library, rows map[string]int) {
	t.Helper()
	for p, id := range rows {
		if _, err := l.Store.DB.Exec(`INSERT INTO local_files (path, platform_id, game_id) VALUES (?, 1, ?)`, p, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestLocalGames(t *testing.T) {
	l := newGamesLibrary(t)
	seedLocal(t, l, map[string]int{"/a.gba": 5, "/b.gba": 2, "/c.gba": 5, "/d.gba": 0})
	got, err := l.LocalGames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []int{2, 5}) {
		t.Fatalf("games = %v", got)
	}
}

func TestUntracked(t *testing.T) {
	l := newGamesLibrary(t)
	seedLocal(t, l, map[string]int{"/z.gba": 0, "/a.gba": 0, "/m.gba": 3})
	got, err := l.Untracked(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"/a.gba", "/z.gba"}) {
		t.Fatalf("paths = %v", got)
	}
}

func TestGameAtLaunchPath(t *testing.T) {
	l := newGamesLibrary(t)
	seedLocal(t, l, map[string]int{"/a.gba": 4, "/u.gba": 0})
	if _, err := l.Store.DB.Exec(`INSERT INTO downloads (game_id, platform_id, launch_path, fetched_at) VALUES (9, 1, '/Roms/x.m3u', '')`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for path, want := range map[string]int{"/a.gba": 4, "/Roms/x.m3u": 9} {
		id, ok, err := l.GameAt(ctx, path)
		if err != nil || !ok || id != want {
			t.Fatalf("GameAt(%s) = %d, %v, %v", path, id, ok, err)
		}
	}
	for _, path := range []string{"/u.gba", "/nope.gba"} {
		if id, ok, err := l.GameAt(ctx, path); err != nil || ok || id != 0 {
			t.Fatalf("GameAt(%s) = %d, %v, %v", path, id, ok, err)
		}
	}
}
