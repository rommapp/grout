package history

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

func TestMovesOfPicksOnlyMoves(t *testing.T) {
	from := 45
	at := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	got := MovesOf([]engine.Line{
		{GameID: 1, Game: "one", Action: savesync.ActionPush, Outcome: engine.OutcomeDone},
		{GameID: 2, Game: "two", Action: savesync.ActionDownload, Outcome: engine.OutcomeDone},
		{GameID: 3, Action: savesync.ActionNothing, Outcome: engine.OutcomeSkipped},
		{GameID: 4, Action: savesync.ActionPush, Outcome: engine.OutcomeFailed},
		{GameID: 5, Game: "five", Action: savesync.ActionConflict, Outcome: engine.OutcomeRecorded, MigratedFrom: &from},
		{GameID: 6, Game: "six", Action: savesync.ActionDownload, Outcome: engine.OutcomeDone, MigratedFrom: &from},
	}, "dev-a", at)
	want := []Move{
		{At: at, DeviceID: "dev-a", GameID: 1, Game: "one", Direction: DirectionUpload},
		{At: at, DeviceID: "dev-a", GameID: 2, Game: "two", Direction: DirectionDownload},
		{At: at, DeviceID: "dev-a", GameID: 5, Game: "five", Direction: DirectionMigrate},
		{At: at, DeviceID: "dev-a", GameID: 6, Game: "six", Direction: DirectionMigrate},
		{At: at, DeviceID: "dev-a", GameID: 6, Game: "six", Direction: DirectionDownload},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("moves = %+v", got)
	}
	if len(Directions()) != 3 {
		t.Fatalf("directions = %v", Directions())
	}
}

func TestMoveLogNewestFiltersAndLimits(t *testing.T) {
	m := MoveLog{Path: filepath.Join(t.TempDir(), "logs", "sync-moves.jsonl")}
	at := time.Date(2026, 12, 21, 18, 0, 0, 0, time.UTC)
	move := func(device string, game int) Move {
		return Move{At: at.Add(time.Duration(game) * time.Minute), DeviceID: device, GameID: game, Game: "g", Direction: DirectionUpload}
	}
	for _, mv := range []Move{move("dev-a", 1), move("dev-a", 2), move("dev-a", 3), move("dev-b", 4)} {
		if err := m.Append([]Move{mv}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := m.Newest("dev-a", 2)
	if err != nil {
		t.Fatal(err)
	}
	if want := []Move{move("dev-a", 3), move("dev-a", 2)}; !slices.Equal(got, want) {
		t.Fatalf("moves = %+v", got)
	}
}

func TestMoveLogKeepsEverything(t *testing.T) {
	m := MoveLog{Path: filepath.Join(t.TempDir(), "sync-moves.jsonl")}
	for i := range 1500 {
		if err := m.Append([]Move{{DeviceID: "dev-a", GameID: i + 1, Direction: DirectionDownload}}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(m.Path)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(data, []byte("\n")); n != 1500 {
		t.Fatalf("lines = %d", n)
	}
}

func TestMoveLogSkipsBadLines(t *testing.T) {
	m := MoveLog{Path: filepath.Join(t.TempDir(), "sync-moves.jsonl")}
	if err := os.WriteFile(m.Path, []byte("not json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Append([]Move{{DeviceID: "dev-a", GameID: 1, Direction: DirectionMigrate}}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Newest("dev-a", 10)
	if err != nil || len(got) != 1 || got[0].GameID != 1 {
		t.Fatalf("moves = %+v err = %v", got, err)
	}
}

func TestMoveLogMissingFileIsEmpty(t *testing.T) {
	m := MoveLog{Path: filepath.Join(t.TempDir(), "none.jsonl")}
	got, err := m.Newest("dev-a", 10)
	if err != nil || len(got) != 0 {
		t.Fatalf("moves = %+v err = %v", got, err)
	}
}

func TestMoveLogSurvivesATornLine(t *testing.T) {
	m := MoveLog{Path: filepath.Join(t.TempDir(), "sync-moves.jsonl")}
	if err := os.WriteFile(m.Path, []byte(`{"at":"2026-12-21T10:00:00Z","device_id":"dev-a","ga`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := m.Append([]Move{{DeviceID: "dev-a", GameID: 7, Direction: DirectionUpload}}); err != nil {
		t.Fatal(err)
	}
	got, err := m.Newest("dev-a", 10)
	if err != nil || len(got) != 1 || got[0].GameID != 7 {
		t.Fatalf("moves = %+v err = %v", got, err)
	}
}
