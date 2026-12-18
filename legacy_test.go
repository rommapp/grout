package grout

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

func TestLegacyGamesAgainstFakeRomm(t *testing.T) {
	e := newSyncEnv(t)
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	e.srv.AddSave(1, romm.Save{ID: 414, FileName: "game1.srm", UpdatedAt: at}, []byte("legacy one"))
	e.srv.AddSave(2, romm.Save{ID: 415, FileName: "game2.srm", UpdatedAt: at}, []byte("legacy two"))
	seedChannelAt(e.srv, "c2", 102, []byte("server save"), 7, 3)
	got, err := e.g.LegacyGames(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("legacy = %+v", got)
	}
	l := got[0]
	if l.GameID != 1 || l.RomFileID != 101 || l.SaveID != 414 || l.Game == "" || !l.SavedAt.Equal(at) {
		t.Fatalf("legacy = %+v", l)
	}
}

func TestLegacyGamesWhileWriteLockedIsBusy(t *testing.T) {
	e := newSyncEnv(t)
	e.g.writer.Lock()
	_, err := e.g.LegacyGames(context.Background())
	e.g.writer.Unlock()
	wantCode(t, err, CodeBusy)
}

func TestLegacyGamesRequiresDevice(t *testing.T) {
	e := newSyncEnv(t)
	setDevice(t, e.g, "")
	_, err := e.g.LegacyGames(context.Background())
	wantCode(t, err, CodeNotConfigured)
}

func TestSyncMigrateLandsSave(t *testing.T) {
	e := newSyncEnv(t)
	e.srv.AddSave(1, romm.Save{ID: 414, FileName: "game1.srm", UpdatedAt: time.Now().UTC()}, []byte("legacy one"))
	ctx := context.Background()
	r, err := e.g.Sync(ctx, SyncOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if l := lineFor(t, r, 1); l.Reason != savesync.ReasonSkipLegacySaves || l.Outcome != engine.OutcomeSkipped || l.MigratedFrom != nil {
		t.Fatalf("line = %+v", l)
	}
	r, err = e.g.Sync(ctx, SyncOptions{Migrate: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := lineFor(t, r, 1)
	if l.MigratedFrom == nil || *l.MigratedFrom != 414 || l.Outcome != engine.OutcomeDone {
		t.Fatalf("line = %+v", l)
	}
	data, err := os.ReadFile(e.savePath(t, 1))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "legacy one" {
		t.Fatalf("save = %q", data)
	}
}
