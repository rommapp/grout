package engine

import (
	"context"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

var (
	legacyNewer = time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	legacyOlder = time.Date(2026, 7, 13, 9, 0, 0, 0, time.UTC)
)

func legacySave(id, romID int, at time.Time) romm.Save {
	return romm.Save{ID: id, RomID: romID, FileName: "Game.sav", UpdatedAt: at, CreatedAt: at}
}

func otherGame() Game {
	return Game{ID: 2, Name: "Other", Platform: "gba", RomFileID: 6, Launch: "/mnt/SDCARD/Roms/GBA/Other.gba"}
}

func TestLegacyGuardSkipsEmptyChannelPush(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonSkipLegacySaves || line.Action != savesync.ActionSkip || line.Outcome != OutcomeSkipped {
		t.Fatalf("line %+v", line)
	}
	if line.MigratedFrom != nil {
		t.Fatalf("migrated %v", *line.MigratedFrom)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
	if len(r.srv.SavesCalls) != 1 || len(r.srv.SavesCalls[0]) != 1 || r.srv.SavesCalls[0][0] != 1 {
		t.Fatalf("saves calls %v", r.srv.SavesCalls)
	}
}

func TestLegacyGuardSkipsNoSave(t *testing.T) {
	r := newRunEnv(t)
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonSkipLegacySaves || line.Outcome != OutcomeSkipped {
		t.Fatalf("line %+v", line)
	}
}

func TestNoLegacyWhenAnyChannelHasCurrent(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	if err := r.e.Records.SetChoice(context.Background(), "dev-a", 5, "ch-2"); err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{
		channelFor("ch-1", "default", 5, r.snapshot(t, 4, "theirs")),
		channelFor("ch-2", "Other", 5, nil),
	}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: written(11)}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason == savesync.ReasonSkipLegacySaves || line.ChannelID != "ch-2" {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.SavesCalls) != 0 {
		t.Fatalf("saves calls %v", r.srv.SavesCalls)
	}
}

func TestMigrateCopiesNewestThenDownloads(t *testing.T) {
	r := newRunEnv(t)
	copied := channelFor("ch-1", "default", 5, r.snapshot(t, 20, "copied"))
	r.srv.ChannelsSeq = [][]romm.Channel{nil, nil, {copied}}
	r.srv.SaveList = []romm.Save{legacySave(300, 1, legacyOlder), legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: written(20)}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true}))
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
	m := r.srv.PushCalls[0].Manifest
	if m.Save == nil || m.Save.CopyOf != 414 || m.Label != "default" || m.ExpectedCurrentID != nil || m.ChannelID == "" || m.RomFileID != 5 {
		t.Fatalf("manifest %+v save %+v", m, m.Save)
	}
	if len(r.srv.ChannelCalls) != 3 {
		t.Fatalf("channel calls %v", r.srv.ChannelCalls)
	}
	if line.Reason != savesync.ReasonDownloadFirstSync || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if line.MigratedFrom == nil || *line.MigratedFrom != 414 {
		t.Fatalf("migrated %v", line.MigratedFrom)
	}
	if get(t, r.root, "mnt/SDCARD/Saves/GBA/Game.srm") != "copied" {
		t.Fatal("not placed")
	}
}

func TestMigrateWithLocalSaveRecordsConflict(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	copied := channelFor("ch-1", "default", 5, r.snapshot(t, 20, "copied"))
	r.srv.ChannelsSeq = [][]romm.Channel{nil, nil, {copied}}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: written(20)}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true}))
	if line.Reason != savesync.ReasonConflictFirstSync || line.Outcome != OutcomeRecorded {
		t.Fatalf("line %+v", line)
	}
	if line.MigratedFrom == nil || *line.MigratedFrom != 414 {
		t.Fatalf("migrated %v", line.MigratedFrom)
	}
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
}

func TestMigrateMovedSyncsWithoutCopy(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	moved := channelFor("ch-1", "default", 5, r.snapshot(t, 20, "theirs"))
	r.srv.ChannelsSeq = [][]romm.Channel{nil, nil, {moved}}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: movedResult()}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true}))
	if line.MigratedFrom != nil {
		t.Fatalf("migrated %v", *line.MigratedFrom)
	}
	if line.Reason != savesync.ReasonConflictFirstSync || line.Outcome != OutcomeRecorded {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
}

func TestMigrateDryRunPlans(t *testing.T) {
	r := newRunEnv(t)
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true, DryRun: true}))
	if line.Reason != savesync.ReasonSkipLegacySaves || line.Outcome != OutcomePlanned {
		t.Fatalf("line %+v", line)
	}
	if line.MigratedFrom == nil || *line.MigratedFrom != 414 {
		t.Fatalf("migrated %v", line.MigratedFrom)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
}

func TestSavesFailureFailsOnlyCandidates(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-2", "default", 6, r.snapshot(t, 4, "theirs"))}
	r.srv.SavesErr = &romm.StatusError{Code: 500}
	rep := r.run(t, []Game{gbaGame(), otherGame()}, RunOptions{Phase: PhaseAll})
	if len(rep.Lines) != 2 {
		t.Fatalf("lines %+v", rep.Lines)
	}
	if rep.Lines[0].GameID != 1 || rep.Lines[0].Outcome != OutcomeFailed || rep.Lines[0].Error == "" {
		t.Fatalf("candidate %+v", rep.Lines[0])
	}
	if rep.Lines[1].GameID != 2 || rep.Lines[1].Reason != savesync.ReasonDownloadFirstSync || rep.Lines[1].Outcome != OutcomeDone {
		t.Fatalf("other %+v", rep.Lines[1])
	}

	r = newRunEnv(t)
	r.srv.SavesErr = &romm.StatusError{Code: 401}
	if _, err := r.e.Run(context.Background(), []Game{gbaGame()}, nil, RunOptions{Phase: PhaseAll}, nil); !stopsRun(err) {
		t.Fatalf("err %v", err)
	}
}

func TestLegacyListsCandidates(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-2", "default", 6, r.snapshot(t, 4, "theirs"))}
	r.srv.SaveList = []romm.Save{
		legacySave(300, 1, legacyOlder),
		legacySave(414, 1, legacyNewer),
		legacySave(500, 2, legacyNewer),
	}
	got, err := r.e.Legacy(context.Background(), []Game{gbaGame(), otherGame()})
	if err != nil {
		t.Fatal(err)
	}
	want := LegacyGame{GameID: 1, Game: "Game", RomFileID: 5, SaveID: 414, SavedAt: legacyNewer}
	if len(got) != 1 || got[0] != want {
		t.Fatalf("legacy %+v", got)
	}
}

func TestNewestLegacyTieBreaksOnID(t *testing.T) {
	r := newRunEnv(t)
	r.srv.SaveList = []romm.Save{legacySave(415, 1, legacyNewer), legacySave(414, 1, legacyNewer)}
	got, err := r.e.Legacy(context.Background(), []Game{gbaGame()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].SaveID != 415 {
		t.Fatalf("legacy %+v", got)
	}
}

func TestLegacyGuardIgnoresForeignChannelCurrent(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "data")
	foreign := channelFor("ch-x", "default", 5, r.snapshot(t, 4, "theirs"))
	foreign.IsOwn = false
	r.srv.Channel = []romm.Channel{foreign}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonSkipLegacySaves || line.Outcome != OutcomeSkipped {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.SavesCalls) != 1 {
		t.Fatalf("saves calls %v", r.srv.SavesCalls)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
}

func TestMigrateIntoExistingEmptyOwnChannel(t *testing.T) {
	r := newRunEnv(t)
	empty := channelFor("ch-1", "default", 5, nil)
	copied := channelFor("ch-1", "default", 5, r.snapshot(t, 20, "copied"))
	r.srv.ChannelsSeq = [][]romm.Channel{{empty}, {copied}}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: written(20)}}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true}))
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
	m := r.srv.PushCalls[0].Manifest
	if m.ChannelID != "ch-1" || m.Label != "" || m.ExpectedCurrentID != nil || m.Save == nil || m.Save.CopyOf != 414 {
		t.Fatalf("manifest %+v save %+v", m, m.Save)
	}
	if line.Reason != savesync.ReasonDownloadFirstSync || line.MigratedFrom == nil || *line.MigratedFrom != 414 {
		t.Fatalf("line %+v", line)
	}
}

func TestSyncAfterMigrateSettles(t *testing.T) {
	r := newRunEnv(t)
	copied := channelFor("ch-1", "default", 5, r.snapshot(t, 20, "copied"))
	r.srv.ChannelsSeq = [][]romm.Channel{nil, nil, {copied}}
	r.srv.SaveList = []romm.Save{legacySave(414, 1, legacyNewer)}
	r.srv.Pushes = []pushResult{{R: written(20)}}
	r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll, Migrate: true})
	r.srv.ChannelsSeq = nil
	r.srv.Channel = []romm.Channel{copied}
	r.srv.PushCalls = nil
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonNothingUpToDate {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatalf("pushes %d", len(r.srv.PushCalls))
	}
}
