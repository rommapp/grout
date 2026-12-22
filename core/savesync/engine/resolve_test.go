package engine

import (
	"context"
	"errors"
	"testing"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

func putConflict(t *testing.T, r *runEnv, reason savesync.Reason, currentID int) {
	t.Helper()
	c := Conflict{
		RomFileID:   5,
		GameID:      1,
		ChannelID:   "ch-1",
		Reason:      reason,
		LocalShape:  romm.ShapeSingle,
		LocalFormat: romm.FormatNative,
		CurrentID:   currentID,
		HeldID:      3,
		BranchID:    9,
	}
	if err := r.e.Records.PutConflict(context.Background(), "dev-a", c); err != nil {
		t.Fatal(err)
	}
}

func hasConflict(t *testing.T, r *runEnv) bool {
	t.Helper()
	_, ok, err := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if err != nil {
		t.Fatal(err)
	}
	return ok
}

func TestResolveNoConflict(t *testing.T) {
	r := newRunEnv(t)
	_, err := r.e.Resolve(context.Background(), gbaGame(), ChoiceKeepLocal, false)
	if !errors.Is(err, ErrNoConflict) {
		t.Fatalf("err = %v", err)
	}
}

func TestResolveUnknownChoice(t *testing.T) {
	r := newRunEnv(t)
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	if _, err := r.e.Resolve(context.Background(), gbaGame(), Choice("other"), false); err == nil {
		t.Fatal("expected an error")
	}
	if !hasConflict(t, r) || len(r.srv.ChannelCalls) != 0 {
		t.Fatal("acted on an unknown choice")
	}
}

func TestResolveKeepLocalPushesExpectingCurrent(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "theirs"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	r.srv.Pushes = []pushResult{{R: written(12)}}
	rep, err := r.e.Resolve(context.Background(), gbaGame(), ChoiceKeepLocal, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Phase != PhaseAll || rep.DryRun {
		t.Fatalf("report %+v", rep)
	}
	line := oneLine(t, rep)
	if line.Action != savesync.ActionPush || line.Reason != savesync.ReasonConflictBothChanged || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if line.Snapshot == nil || *line.Snapshot != 12 || line.ChannelID != "ch-1" || line.LocalHash != sum("mine") {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 1 {
		t.Fatalf("pushes = %d", len(r.srv.PushCalls))
	}
	m := r.srv.PushCalls[0].Manifest
	if m.ChannelID != "ch-1" || m.ExpectedCurrentID == nil || *m.ExpectedCurrentID != 4 || m.ApproveHardcoreDowngrade {
		t.Fatalf("manifest %+v", m)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if !ok || rec.Held != 12 || rec.ChannelID != "ch-1" {
		t.Fatalf("record %+v", rec)
	}
	if hasConflict(t, r) {
		t.Fatal("conflict not cleared")
	}
}

func TestResolveKeepLocalConflictRecordsAgain(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "theirs"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	r.srv.Pushes = []pushResult{{R: romm.PushResult{Kind: romm.PushMoved, Reason: romm.ReasonMoved, Current: &romm.Snapshot{ID: 8}, Snapshot: &romm.Snapshot{ID: 9}}}}
	line := oneLine(t, mustResolve(t, r, ChoiceKeepLocal, false))
	if line.Outcome != OutcomeRecorded {
		t.Fatalf("line %+v", line)
	}
	c, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if !ok || c.CurrentID != 8 {
		t.Fatalf("conflict %+v", c)
	}
}

func mustResolve(t *testing.T, r *runEnv, choice Choice, dryRun bool) Report {
	t.Helper()
	rep, err := r.e.Resolve(context.Background(), gbaGame(), choice, dryRun)
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func TestResolveKeepServerOverwrites(t *testing.T) {
	r := newRunEnv(t)
	unit := []byte("neutral-unit")
	h := hashOf(t, unit)
	cur := r.snapshot(t, 4, "neutral-unit")
	cur.Save.Format = romm.FormatNeutral
	cur.Save.Shape = romm.ShapeFolder
	r.srv.Snapshots[4] = *cur
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	r.units.Collects[r.real(gbaDir)] = nil
	r.units.script(r.real(gbaDir), collectResult{C: Collected{Data: []byte("local-unit"), Artifact: "g.sigil", Shape: romm.ShapeFolder, Hashes: savesync.Hashes{Content: "lc", Identity: "li"}}})
	r.units.scriptRestore(r.real(gbaDir), collectResult{C: Collected{Hashes: h}})
	line := oneLine(t, mustResolve(t, r, ChoiceKeepServer, false))
	if line.Action != savesync.ActionDownload || line.Reason != savesync.ReasonConflictBothChanged || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if len(r.units.Restored) != 1 || !r.units.Restored[0].Request.OverwriteLocal {
		t.Fatalf("restores %+v", r.units.Restored)
	}
	if len(r.srv.HoldCalls) != 1 || r.srv.HoldCalls[0] != 4 || len(r.srv.PushCalls) != 0 {
		t.Fatalf("holds %v pushes %d", r.srv.HoldCalls, len(r.srv.PushCalls))
	}
	if hasConflict(t, r) {
		t.Fatal("conflict not cleared")
	}
}

func TestResolveHardcoreDowngradeApproves(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "theirs"))}
	putConflict(t, r, savesync.ReasonConflictHardcoreDowngrade, 4)
	r.srv.Pushes = []pushResult{{R: written(12)}}
	line := oneLine(t, mustResolve(t, r, ChoiceKeepLocal, false))
	if line.Outcome != OutcomeDone || len(r.srv.PushCalls) != 1 || !r.srv.PushCalls[0].Manifest.ApproveHardcoreDowngrade {
		t.Fatalf("line %+v calls %+v", line, r.srv.PushCalls)
	}
}

func TestResolveCurrentMovedRecordsAgain(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	moved := r.snapshot(t, 6, "newer")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, moved)}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	line := oneLine(t, mustResolve(t, r, ChoiceKeepLocal, false))
	if line.Outcome != OutcomeRecorded || line.Reason != savesync.ReasonConflictBothChanged || line.ServerCurrent == nil || *line.ServerCurrent != 6 {
		t.Fatalf("line %+v", line)
	}
	c, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if !ok || c.CurrentID != 6 || c.Current.Content != moved.Save.ContentHash {
		t.Fatalf("conflict %+v", c)
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.DownloadCalls) != 0 {
		t.Fatal("acted on a moved channel")
	}
}

func TestResolveChannelGoneNeedsChoice(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-2", "Other", 5, r.snapshot(t, 4, "x"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	line := oneLine(t, mustResolve(t, r, ChoiceKeepLocal, false))
	if line.Reason != savesync.ReasonNeedsChannelChoice || line.Outcome != OutcomeSkipped {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatal("pushed")
	}
}

func TestResolveDryRunPlans(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "theirs"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	for _, choice := range Choices() {
		rep := mustResolve(t, r, choice, true)
		line := oneLine(t, rep)
		if !rep.DryRun || line.Outcome != OutcomePlanned {
			t.Fatalf("%s: line %+v", choice, line)
		}
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.DownloadCalls) != 0 || len(r.srv.HoldCalls) != 0 || !hasConflict(t, r) {
		t.Fatal("dry run wrote")
	}
	if get(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav") != "mine" {
		t.Fatal("save changed")
	}
}

func TestResolveUnauthorizedStops(t *testing.T) {
	r := newRunEnv(t)
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	r.srv.ChannelsErr = &romm.StatusError{Code: 401}
	rep, err := r.e.Resolve(context.Background(), gbaGame(), ChoiceKeepLocal, false)
	if !romm.IsUnauthorized(err) {
		t.Fatalf("err = %v", err)
	}
	if line := oneLine(t, rep); line.Outcome != OutcomeFailed {
		t.Fatalf("line %+v", line)
	}
}

func TestChooseUnknownChannel(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "x"))}
	_, err := r.e.Choose(context.Background(), gbaGame(), "nope")
	if !errors.Is(err, ErrUnknownChannel) {
		t.Fatalf("err = %v", err)
	}
	if _, ok, _ := r.e.Records.Choice(context.Background(), "dev-a", 5); ok {
		t.Fatal("choice stored")
	}
}

func TestChooseSwitchesAndSyncs(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "same")
	h := hashOf(t, []byte("same"))
	if err := r.e.Records.PutRecord(ctx, Record{DeviceID: "dev-a", RomFileID: 5, ChannelID: "A", Held: 3, Hashes: h, Shape: romm.ShapeSingle, Format: romm.FormatNative}); err != nil {
		t.Fatal(err)
	}
	r.srv.Channel = []romm.Channel{
		channelFor("A", "Main", 5, r.snapshot(t, 3, "same")),
		channelFor("B", "Other", 5, r.snapshot(t, 4, "same")),
	}
	rep, err := r.e.Choose(ctx, gbaGame(), "B")
	if err != nil {
		t.Fatal(err)
	}
	line := oneLine(t, rep)
	if line.Action != savesync.ActionAdopt || line.Outcome != OutcomeDone || line.ChannelID != "B" {
		t.Fatalf("line %+v", line)
	}
	rec, ok, _ := r.e.Records.Record(ctx, "dev-a", 5)
	if !ok || rec.ChannelID != "B" || rec.Held != 4 {
		t.Fatalf("record %+v", rec)
	}
	if chosen, _, _ := r.e.Records.Choice(ctx, "dev-a", 5); chosen != "B" {
		t.Fatalf("choice %q", chosen)
	}
}

func TestChannelsMarksInUse(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	cur := r.snapshot(t, 4, "x")
	other := channelFor("B", "Other", 5, nil)
	other.IsHardcore = true
	r.srv.Channel = []romm.Channel{channelFor("A", "Main", 5, cur), other}
	if err := r.e.Records.SetChoice(ctx, "dev-a", 5, "B"); err != nil {
		t.Fatal(err)
	}
	got, err := r.e.Channels(ctx, gbaGame())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("channels %+v", got)
	}
	if got[0].ID != "A" || got[0].InUse || got[0].Chosen || got[0].Label != "Main" || !got[0].IsOwn || got[0].Current == nil || got[0].Current.ID != 4 {
		t.Fatalf("first %+v", got[0])
	}
	if got[1].ID != "B" || !got[1].InUse || !got[1].Chosen || !got[1].IsHardcore || got[1].Current != nil {
		t.Fatalf("second %+v", got[1])
	}
}

func TestChooseClearsConflictOnOldChannel(t *testing.T) {
	r := newRunEnv(t)
	r.srv.Channel = []romm.Channel{
		channelFor("ch-1", "Main", 5, r.snapshot(t, 3, "other")),
		channelFor("B", "Other", 5, nil),
	}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 3)
	if _, err := r.e.Choose(context.Background(), gbaGame(), "B"); err != nil {
		t.Fatal(err)
	}
	if hasConflict(t, r) {
		t.Fatal("conflict on the old channel remains")
	}
}

func TestChooseKeepsConflictOnSameChannel(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 3, "other"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 3)
	if _, err := r.e.Choose(context.Background(), gbaGame(), "ch-1"); err != nil {
		t.Fatal(err)
	}
	if !hasConflict(t, r) {
		t.Fatal("conflict on the chosen channel was cleared")
	}
}

func TestResolveDryRunCurrentMovedStoresNothing(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 6, "newer"))}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 4)
	line := oneLine(t, mustResolve(t, r, ChoiceKeepLocal, true))
	if line.Outcome != OutcomePlanned {
		t.Fatalf("line %+v", line)
	}
	c, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if !ok || c.CurrentID != 4 || c.BranchID != 9 {
		t.Fatalf("conflict %+v", c)
	}
}

func TestChannelsUsesRecordedChannel(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	r.srv.Channel = []romm.Channel{channelFor("A", "default", 5, nil), channelFor("B", "Other", 5, nil)}
	if err := r.e.Records.PutRecord(ctx, Record{DeviceID: "dev-a", RomFileID: 5, ChannelID: "B", Held: 1}); err != nil {
		t.Fatal(err)
	}
	got, err := r.e.Channels(ctx, gbaGame())
	if err != nil {
		t.Fatal(err)
	}
	if got[0].InUse || !got[1].InUse || got[0].Chosen || got[1].Chosen {
		t.Fatalf("channels %+v", got)
	}
}

func TestChooseAutomaticClearsChoice(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{
		channelFor("ch-1", "Main", 5, r.snapshot(t, 3, "other")),
		channelFor("B", "default", 5, r.snapshot(t, 4, "mine")),
	}
	if err := r.e.Records.SetChoice(ctx, "dev-a", 5, "ch-1"); err != nil {
		t.Fatal(err)
	}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 3)
	rep, err := r.e.Choose(ctx, gbaGame(), "")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.e.Records.Choice(ctx, "dev-a", 5); ok {
		t.Fatal("choice remains")
	}
	if hasConflict(t, r) {
		t.Fatal("conflict on a channel that is no longer picked remains")
	}
	line := oneLine(t, rep)
	if line.ChannelID != "B" || line.Action != savesync.ActionAdopt {
		t.Fatalf("line %+v", line)
	}
}

func TestChooseAutomaticKeepsConflictOnPickedChannel(t *testing.T) {
	r := newRunEnv(t)
	ctx := context.Background()
	put(t, r.root, "mnt/SDCARD/Saves/GBA/Game.sav", "mine")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 3, "other"))}
	if err := r.e.Records.SetChoice(ctx, "dev-a", 5, "ch-1"); err != nil {
		t.Fatal(err)
	}
	putConflict(t, r, savesync.ReasonConflictBothChanged, 3)
	if _, err := r.e.Choose(ctx, gbaGame(), ""); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := r.e.Records.Choice(ctx, "dev-a", 5); ok {
		t.Fatal("choice remains")
	}
	if !hasConflict(t, r) {
		t.Fatal("conflict on the picked channel was cleared")
	}
}
