package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

const (
	statesDir  = "mnt/SDCARD/States/GBA/mgba/Game"
	statesCard = "/" + statesDir
	gameSave   = "mnt/SDCARD/Saves/GBA/Game.sav"
)

func stateGame() Game {
	g := gbaGame()
	g.Core = "mgba"
	return g
}

func putState(t *testing.T, r *runEnv, name, body string) {
	t.Helper()
	put(t, r.root, statesDir+"/"+name, body)
}

func stateNames(t *testing.T, r *runEnv) []string {
	t.Helper()
	entries, err := os.ReadDir(r.real(statesCard))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	var out []string
	for _, en := range entries {
		out = append(out, en.Name())
	}
	sort.Strings(out)
	return out
}

func (r *runEnv) serveState(id int, name, body string) romm.SnapshotState {
	r.srv.StateBodies[id] = []byte(body)
	return romm.SnapshotState{ID: id, FileName: name, ContentHash: sum(body), DownloadPath: "/state"}
}

func (r *runEnv) serveShot(st *romm.SnapshotState, id int, body string) {
	r.srv.ShotBodies[id] = []byte(body)
	st.Screenshot = &romm.ScreenshotRef{ID: id, DownloadPath: "/shot"}
}

func (r *runEnv) withStates(snap *romm.Snapshot, core string, slots map[string]romm.SnapshotState) *romm.Snapshot {
	snap.States = map[string]map[string]romm.SnapshotState{core: slots}
	r.srv.Snapshots[snap.ID] = *snap
	return snap
}

func (r *runEnv) hold(t *testing.T, chID string, held int, save string) {
	t.Helper()
	rec := Record{DeviceID: "dev-a", RomFileID: 5, ChannelID: chID, Held: held}
	if save != "" {
		rec.Hashes = hashOf(t, []byte(save))
		rec.Shape = romm.ShapeSingle
		rec.Format = romm.FormatNative
	}
	if err := r.e.Records.PutRecord(context.Background(), rec); err != nil {
		t.Fatal(err)
	}
}

func (r *runEnv) heldSnapshot(t *testing.T, id int, save string, slots map[string]string) {
	t.Helper()
	bank := map[string]romm.SnapshotState{}
	for slot, body := range slots {
		bank[slot] = romm.SnapshotState{ID: id*100 + len(bank), ContentHash: sum(body)}
	}
	r.withStates(r.snapshot(t, id, save), "mgba", bank)
}

func partNames(c pushCall) []string {
	var out []string
	for _, p := range c.Parts {
		out = append(out, p.Name)
	}
	sort.Strings(out)
	return out
}

func lastPush(t *testing.T, r *runEnv) pushCall {
	t.Helper()
	if len(r.srv.PushCalls) == 0 {
		t.Fatal("no push")
	}
	return r.srv.PushCalls[len(r.srv.PushCalls)-1]
}

func TestNoStatesSectionUnchanged(t *testing.T) {
	r := newRunEnv(t)
	r.e.Firmware.Def.States = nil
	put(t, r.root, gameSave, "data")
	putState(t, r, "resume.state", "auto")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.hold(t, "ch-1", 4, "old")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "old"))}
	r.srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(9)},
	}
	line := oneLine(t, r.run(t, []Game{gbaGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonPushLocalChanged || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if line.Core != "" || line.States != nil {
		t.Fatalf("core %q states %+v", line.Core, line.States)
	}
	if len(r.srv.PushCalls) != 2 || len(r.srv.SnapshotCalls) != 0 {
		t.Fatalf("pushes %d snapshots %v", len(r.srv.PushCalls), r.srv.SnapshotCalls)
	}
	got, err := json.Marshal(r.srv.PushCalls[1].Manifest)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rom_file_id":5,"channel_id":"ch-1","expected_current_id":4,"save":{"hash":"` + sum("data") + `","shape":"SINGLE","format":"native"},"is_hardcore":false}`
	if string(got) != want {
		t.Fatalf("manifest\n%s\nwant\n%s", got, want)
	}
	if names := partNames(r.srv.PushCalls[1]); !reflect.DeepEqual(names, []string{"save"}) {
		t.Fatalf("parts %v", names)
	}
	lineJSON, err := json.Marshal(line)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(lineJSON), `"core":"","states":null`) {
		t.Fatalf("line json %s", lineJSON)
	}
}

func TestCollectStatesMapsSlotsAndSkipsUnmatched(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "resume.state", "auto")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	putState(t, r, "3_2026-12-01_10-00-00.png", "shot")
	putState(t, r, "resume-refused-1.state", "refused")
	putState(t, r, "notes.txt", "x")
	l, err := r.e.measureGame(context.Background(), stateGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Core != "mgba" {
		t.Fatalf("core %q", l.Core)
	}
	want := savesync.Bank{savesync.StateAuto: sum("auto"), "3": sum("three")}
	if !l.States.Equal(want) {
		t.Fatalf("bank %v", l.States)
	}
	three := l.StateFiles["3"]
	if three.Path != statesCard+"/3_2026-12-01_10-00-00.state" || three.Screenshot != statesCard+"/3_2026-12-01_10-00-00.png" {
		t.Fatalf("slot 3 %+v", three)
	}
	if auto := l.StateFiles[savesync.StateAuto]; auto.Path != statesCard+"/resume.state" || auto.Screenshot != "" {
		t.Fatalf("auto %+v", auto)
	}
}

func TestCollectPlatformFromRomFolder(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, "mnt/SDCARD/States/GBA Alt/mgba/Game/resume.state", "auto")
	g := stateGame()
	g.Launch = "/mnt/SDCARD/Roms/GBA Alt/Hacks/Game.gba"
	l, err := r.e.measureGame(context.Background(), g, nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.States[savesync.StateAuto] != sum("auto") {
		t.Fatalf("bank %v", l.States)
	}
}

func TestPushCarriesStatesWithSave(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	putState(t, r, "resume.state", "auto")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	putState(t, r, "3_2026-12-01_10-00-00.png", "shot")
	r.hold(t, "ch-1", 4, "old")
	cur := r.snapshot(t, 4, "old")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"auto": {ID: 1, ContentHash: sum("auto")}})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	r.srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save", "state:mgba:3"}}},
		{R: written(9)},
	}
	g := stateGame()
	g.Emulator = "retroarch"
	g.EmulatorVersion = "1.19.1"
	g.CoreVersion = "0.10.3"
	line := oneLine(t, r.run(t, []Game{g}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonPushLocalChanged || line.Outcome != OutcomeDone || line.Core != "mgba" {
		t.Fatalf("line %+v", line)
	}
	first := r.srv.PushCalls[0].Manifest
	wantStates := map[string]map[string]string{"mgba": {"auto": sum("auto"), "3": sum("three")}}
	if !reflect.DeepEqual(first.States, wantStates) {
		t.Fatalf("states %v", first.States)
	}
	if first.Emulator != "retroarch" || first.Core != "mgba" || first.EmulatorVersion != "1.19.1" || first.CoreVersion != "0.10.3" {
		t.Fatalf("manifest %+v", first)
	}
	if len(r.srv.PushCalls[0].Parts) != 0 {
		t.Fatalf("first push parts %v", partNames(r.srv.PushCalls[0]))
	}
	second := lastPush(t, r)
	if names := partNames(second); !reflect.DeepEqual(names, []string{"save", "state:mgba:3", "state:mgba:3:screenshot"}) {
		t.Fatalf("parts %v", names)
	}
	for _, p := range second.Parts {
		switch p.Name {
		case "state:mgba:3":
			if p.FileName != "3_2026-12-01_10-00-00.state" || string(p.Body) != "three" {
				t.Fatalf("state part %+v", p)
			}
		case "state:mgba:3:screenshot":
			if p.FileName != "3_2026-12-01_10-00-00.png" || string(p.Body) != "shot" {
				t.Fatalf("shot part %+v", p)
			}
		}
	}
	wantLines := []StateLine{
		{Slot: "3", LocalHash: sum("three"), Action: savesync.ActionPush, Path: statesCard + "/3_2026-12-01_10-00-00.state"},
		{Slot: "auto", LocalHash: sum("auto"), ServerHash: sum("auto"), Action: savesync.ActionNothing, Path: statesCard + "/resume.state"},
	}
	if !reflect.DeepEqual(line.States, wantLines) {
		t.Fatalf("state lines %+v", line.States)
	}
}

func TestStatesOnlyChangePushes(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	putState(t, r, "3_2026-12-01_10-00-00.state", "new3")
	r.hold(t, "ch-1", 4, "data")
	cur := r.snapshot(t, 4, "data")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": {ID: 1, ContentHash: sum("old3")}})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	r.srv.Pushes = []pushResult{{R: written(9)}}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Action != savesync.ActionPush || line.Reason != savesync.ReasonPushStatesChanged || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	m := lastPush(t, r).Manifest
	if m.ExpectedCurrentID == nil || *m.ExpectedCurrentID != 4 || m.Save == nil || m.Save.Hash != sum("data") {
		t.Fatalf("manifest %+v", m)
	}
	if m.States["mgba"]["3"] != sum("new3") || m.ParentSnapshotID != nil {
		t.Fatalf("states %v parent %v", m.States, m.ParentSnapshotID)
	}
	rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if rec.Held != 9 || rec.Hashes.Content != sum("data") {
		t.Fatalf("record %+v", rec)
	}
	if len(r.srv.SnapshotCalls) != 0 {
		t.Fatalf("snapshot fetches %v", r.srv.SnapshotCalls)
	}
}

func TestAutoOnlyChangeNeedsAutoPushes(t *testing.T) {
	for _, autoPushes := range []bool{false, true} {
		r := newRunEnv(t)
		r.e.Firmware.Def.States.AutoPushes = autoPushes
		put(t, r.root, gameSave, "data")
		putState(t, r, "resume.state", "newauto")
		putState(t, r, "3_2026-12-01_10-00-00.state", "three")
		r.hold(t, "ch-1", 4, "data")
		cur := r.snapshot(t, 4, "data")
		r.withStates(cur, "mgba", map[string]romm.SnapshotState{
			"auto": {ID: 1, ContentHash: sum("oldauto")},
			"3":    {ID: 2, ContentHash: sum("three")},
		})
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
		r.srv.Pushes = []pushResult{{R: written(9)}}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if !autoPushes {
			if line.Reason != savesync.ReasonNothingUpToDate || len(r.srv.PushCalls) != 0 {
				t.Fatalf("auto_pushes false: line %+v pushes %d", line, len(r.srv.PushCalls))
			}
			continue
		}
		if line.Reason != savesync.ReasonPushStatesChanged || line.Outcome != OutcomeDone || len(r.srv.PushCalls) != 1 {
			t.Fatalf("auto_pushes true: line %+v", line)
		}
	}
}

func TestStatesOnlyGameOnEmptyChannelOmitsSave(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "resume.state", "auto")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.srv.Pushes = []pushResult{{R: written(9)}}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonPushStatesEmptyChannel || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	m := lastPush(t, r).Manifest
	raw, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), `"save"`) || m.States["mgba"]["auto"] != sum("auto") || m.States["mgba"]["3"] != sum("three") {
		t.Fatalf("manifest %s", raw)
	}
	rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if !ok || rec.Held != 9 || rec.Hashes.Content != "" {
		t.Fatalf("record %+v", rec)
	}
}

func TestStatesOnlyGameConflictsWhenCurrentHasSaveAndLacksSlots(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	cur := r.snapshot(t, 4, "theirs")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"auto": {ID: 1, ContentHash: sum("a")}})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonConflictStatesFirstSync || line.Outcome != OutcomeRecorded {
		t.Fatalf("line %+v", line)
	}
	c, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
	if !ok || c.CurrentID != 4 || c.Reason != savesync.ReasonConflictStatesFirstSync {
		t.Fatalf("conflict %+v", c)
	}
	if len(r.srv.PushCalls) != 0 || len(r.srv.StateCalls) != 0 {
		t.Fatal("acted")
	}
}

func TestHeldBankFetchedWhenHeldIsNotCurrent(t *testing.T) {
	r := newRunEnv(t)
	r.e.Clock = func() time.Time { return pushNow }
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.hold(t, "ch-1", 3, "")
	held := &romm.Snapshot{ID: 3}
	r.withStates(held, "mgba", map[string]romm.SnapshotState{"3": {ID: 1, ContentHash: sum("three")}})
	cur := &romm.Snapshot{ID: 4}
	st := r.serveState(40, "3_2026-12-01_10-00-00 [2026-12-02_08-30-00-000].state", "srv3")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": st})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonDownloadStatesServerAhead || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if !reflect.DeepEqual(r.srv.SnapshotCalls, []int{3}) || !reflect.DeepEqual(r.srv.HoldCalls, []int{4}) {
		t.Fatalf("snapshots %v holds %v", r.srv.SnapshotCalls, r.srv.HoldCalls)
	}
	if names := stateNames(t, r); !reflect.DeepEqual(names, []string{"3_2026-12-02_08-30-00.state"}) {
		t.Fatalf("files %v", names)
	}
}

func TestHeldSnapshotUnauthorizedStopsRun(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.hold(t, "ch-1", 3, "")
	r.srv.SnapshotErr = &romm.StatusError{Code: 401}
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, &romm.Snapshot{ID: 4})}
	rep, err := r.e.Run(context.Background(), []Game{stateGame()}, nil, RunOptions{Phase: PhaseAll}, nil)
	if err == nil || len(rep.Lines) != 1 || rep.Lines[0].Outcome != OutcomeFailed {
		t.Fatalf("err %v lines %+v", err, rep.Lines)
	}
	if len(r.srv.HoldCalls) != 0 {
		t.Fatalf("holds %v", r.srv.HoldCalls)
	}
}

func downloadScenario(t *testing.T, r *runEnv, zone *time.Location) {
	t.Helper()
	r.e.Clock = func() time.Time { return pushNow.In(zone) }
	put(t, r.root, gameSave, "old")
	putState(t, r, "resume.state", "myauto")
	putState(t, r, "2_2026-11-30_10-00-00.state", "my2")
	putState(t, r, "2_2026-11-30_10-00-00.png", "my2shot")
	r.hold(t, "ch-1", 3, "old")
	r.heldSnapshot(t, 3, "old", map[string]string{"auto": "myauto", "2": "my2"})
	cur := r.snapshot(t, 4, "new")
	auto := r.serveState(41, "resume [2026-12-02_08-30-00-000].state", "srvauto")
	five := r.serveState(45, "5_2026-12-01_09-00-00 [2026-12-02_08-30-00-000].state", "srv5")
	r.serveShot(&five, 46, "srv5shot")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"auto": auto, "5": five})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
}

func TestDownloadWritesBankRenamesAndRemovesWithBackup(t *testing.T) {
	r := newRunEnv(t)
	downloadScenario(t, r, time.FixedZone("UTC+2", 2*3600))
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonDownloadServerAhead || line.Outcome != OutcomeDone || line.Backup == "" {
		t.Fatalf("line %+v", line)
	}
	if get(t, r.root, gameSave) != "new" {
		t.Fatal("save not placed")
	}
	want := []string{"5_2026-12-02_10-30-00.png", "5_2026-12-02_10-30-00.state", "resume.state"}
	if names := stateNames(t, r); !reflect.DeepEqual(names, want) {
		t.Fatalf("files %v", names)
	}
	if get(t, r.root, statesDir+"/resume.state") != "srvauto" || get(t, r.root, statesDir+"/5_2026-12-02_10-30-00.state") != "srv5" || get(t, r.root, statesDir+"/5_2026-12-02_10-30-00.png") != "srv5shot" {
		t.Fatal("state contents")
	}
	backup := filepath.Join(line.Backup, "states", "mgba")
	for name, body := range map[string]string{"resume.state": "myauto", "2_2026-11-30_10-00-00.state": "my2", "2_2026-11-30_10-00-00.png": "my2shot"} {
		got, err := os.ReadFile(filepath.Join(backup, name))
		if err != nil || string(got) != body {
			t.Fatalf("backup %s = %q %v", name, got, err)
		}
	}
	if got, err := os.ReadFile(filepath.Join(line.Backup, "Game.sav")); err != nil || string(got) != "old" {
		t.Fatalf("save backup %q %v", got, err)
	}
	if !reflect.DeepEqual(r.srv.SnapshotCalls, []int{3}) || !reflect.DeepEqual(r.srv.HoldCalls, []int{4}) {
		t.Fatalf("snapshots %v holds %v", r.srv.SnapshotCalls, r.srv.HoldCalls)
	}
	byslot := map[savesync.StateSlot]StateLine{}
	for _, s := range line.States {
		byslot[s.Slot] = s
	}
	if byslot["5"].Path != statesCard+"/5_2026-12-02_10-30-00.state" || byslot["5"].Action != savesync.ActionDownload || byslot["2"].Action != savesync.ActionDownload {
		t.Fatalf("state lines %+v", line.States)
	}
}

func TestDownloadDryRunFillsStatesWithoutWriting(t *testing.T) {
	r := newRunEnv(t)
	downloadScenario(t, r, time.UTC)
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll, DryRun: true}))
	if line.Outcome != OutcomePlanned || len(line.States) != 3 {
		t.Fatalf("line %+v", line)
	}
	if line.States[2].Slot != "auto" || line.States[1].Path != statesCard+"/5_2026-12-02_08-30-00.state" {
		t.Fatalf("state lines %+v", line.States)
	}
	want := []string{"2_2026-11-30_10-00-00.png", "2_2026-11-30_10-00-00.state", "resume.state"}
	if names := stateNames(t, r); !reflect.DeepEqual(names, want) {
		t.Fatalf("files %v", names)
	}
}

func TestDownloadLeavesMatchingSlotUntouched(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "old")
	putState(t, r, "3_2026-11-01_01-00-00.state", "same")
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := r.real(statesCard + "/3_2026-11-01_01-00-00.state")
	if err := os.Chtimes(p, old, old); err != nil {
		t.Fatal(err)
	}
	r.hold(t, "ch-1", 3, "old")
	cur := r.snapshot(t, 4, "new")
	st := r.serveState(43, "3_2026-12-05_05-05-05 [2026-12-06_08-30-00-000].state", "same")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": st})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if names := stateNames(t, r); !reflect.DeepEqual(names, []string{"3_2026-11-01_01-00-00.state"}) {
		t.Fatalf("files %v", names)
	}
	info, err := os.Stat(p)
	if err != nil || !info.ModTime().Equal(old) {
		t.Fatalf("mtime %v %v", info, err)
	}
	if len(r.srv.StateCalls) != 0 {
		t.Fatalf("downloaded %v", r.srv.StateCalls)
	}
}

func TestDownloadLeavesUnmatchedFiles(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "old")
	putState(t, r, "resume.state", "auto")
	putState(t, r, "resume-refused-1.state", "refused")
	putState(t, r, "notes.txt", "notes")
	r.hold(t, "ch-1", 3, "old")
	r.heldSnapshot(t, 3, "old", map[string]string{"auto": "auto"})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, r.snapshot(t, 4, "new"))}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	if names := stateNames(t, r); !reflect.DeepEqual(names, []string{"notes.txt", "resume-refused-1.state"}) {
		t.Fatalf("files %v", names)
	}
}

func TestHardcorePushListsNoStates(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.srv.Pushes = []pushResult{
		{R: romm.PushResult{Kind: romm.PushMissing, Missing: []string{"save"}}},
		{R: written(9)},
	}
	g := stateGame()
	hardcore := true
	g.Hardcore = &hardcore
	line := oneLine(t, r.run(t, []Game{g}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	for _, c := range r.srv.PushCalls {
		if c.Manifest.States != nil || !c.Manifest.IsHardcore {
			t.Fatalf("manifest %+v", c.Manifest)
		}
	}
	if names := partNames(lastPush(t, r)); !reflect.DeepEqual(names, []string{"save"}) {
		t.Fatalf("parts %v", names)
	}
}

func TestHardcoreCurrentClearsOrKeeps(t *testing.T) {
	for _, mode := range []firmware.HardcoreDownload{firmware.HardcoreClear, firmware.HardcoreKeep} {
		r := newRunEnv(t)
		r.e.Firmware.Def.States.HardcoreDownload = mode
		put(t, r.root, gameSave, "old")
		putState(t, r, "3_2026-12-01_10-00-00.state", "three")
		r.hold(t, "ch-1", 3, "old")
		r.heldSnapshot(t, 3, "old", map[string]string{"3": "three"})
		cur := r.snapshot(t, 4, "new")
		cur.IsHardcore = true
		r.srv.Snapshots[4] = *cur
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if line.Outcome != OutcomeDone {
			t.Fatalf("%s: line %+v", mode, line)
		}
		names := stateNames(t, r)
		if mode == firmware.HardcoreKeep {
			if !reflect.DeepEqual(names, []string{"3_2026-12-01_10-00-00.state"}) {
				t.Fatalf("keep: files %v", names)
			}
			continue
		}
		if len(names) != 0 {
			t.Fatalf("clear: files %v", names)
		}
		got, err := os.ReadFile(filepath.Join(line.Backup, "states", "mgba", "3_2026-12-01_10-00-00.state"))
		if err != nil || string(got) != "three" {
			t.Fatalf("clear: backup %q %v", got, err)
		}
	}
}

func TestCoreFromGameOverridesFolder(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.srv.Pushes = []pushResult{{R: written(9)}}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeDone || line.Core != "mgba" || line.Emulator != "mgba" {
		t.Fatalf("line %+v", line)
	}
	if len(r.units.Collected) == 0 || r.units.Collected[0].Emulator != "mgba" {
		t.Fatalf("layout %+v", r.units.Collected)
	}
	if _, ok := lastPush(t, r).Manifest.States["mgba"]; !ok {
		t.Fatalf("states %v", lastPush(t, r).Manifest.States)
	}
	core, _, ok, err := r.e.Records.GameCore(context.Background(), "dev-a", 5)
	if err != nil || !ok || core != "mgba" {
		t.Fatalf("game core %q %v %v", core, ok, err)
	}
	r.units.script(r.real(gbaDir), collectResult{Err: ErrNoLayout})
	l, err := r.e.measureGame(context.Background(), gbaGame(), nil, PhaseAll)
	if err != nil {
		t.Fatal(err)
	}
	if l.Core != "mgba" || l.States["3"] != sum("three") || l.Loc.Emulator != "gpsp" {
		t.Fatalf("later local core %q bank %v emulator %q", l.Core, l.States, l.Loc.Emulator)
	}
}

func TestPreDefersStatePush(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	putState(t, r, "3_2026-12-01_10-00-00.state", "new3")
	r.hold(t, "ch-1", 4, "data")
	cur := r.snapshot(t, 4, "data")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": {ID: 1, ContentHash: sum("old3")}})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhasePre}))
	if line.Reason != savesync.ReasonPushStatesChanged || line.Outcome != OutcomeDeferred {
		t.Fatalf("line %+v", line)
	}
	if len(r.srv.PushCalls) != 0 {
		t.Fatal("pushed")
	}
}

func TestDownloadFailurePartWayLeavesRecordUnmoved(t *testing.T) {
	r := newRunEnv(t)
	downloadScenario(t, r, time.UTC)
	r.srv.StateBodies[45] = []byte("corrupt")
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeFailed {
		t.Fatalf("line %+v", line)
	}
	if get(t, r.root, gameSave) != "old" {
		t.Fatal("save replaced")
	}
	want := []string{"2_2026-11-30_10-00-00.png", "2_2026-11-30_10-00-00.state", "resume.state"}
	if names := stateNames(t, r); !reflect.DeepEqual(names, want) {
		t.Fatalf("files %v", names)
	}
	if get(t, r.root, statesDir+"/resume.state") != "myauto" {
		t.Fatal("auto replaced")
	}
	rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if rec.Held != 3 || len(r.srv.HoldCalls) != 0 {
		t.Fatalf("record %+v holds %v", rec, r.srv.HoldCalls)
	}
	if entries, _ := os.ReadDir(r.e.BackupDir); len(entries) != 0 {
		if sub, _ := os.ReadDir(filepath.Join(r.e.BackupDir, entries[0].Name())); len(sub) != 0 {
			t.Fatalf("backup left %v", sub)
		}
	}
}

func TestStateTimeFromTag(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*3600)
	created := time.Date(2026, 12, 3, 1, 0, 0, 0, time.UTC)
	got := stateTime(romm.SnapshotState{FileName: "3_x [2026-12-02_08-30-00-123].state"}, created, 0, zone)
	if want := time.Date(2026, 12, 2, 3, 30, 0, 123e6, zone); !got.Equal(want) || got.Location() != zone {
		t.Fatalf("tag time %v", got)
	}
	got = stateTime(romm.SnapshotState{FileName: "3_x.state"}, created, 0, zone)
	if !got.Equal(created) || got.Location() != zone || got.Hour() != 20 {
		t.Fatalf("created time %v", got)
	}
}

func TestStateTimeCorrectsServerZone(t *testing.T) {
	zone := time.FixedZone("UTC-5", -5*3600)
	got := stateTime(romm.SnapshotState{FileName: "3_x [2026-12-02_03-30-00].state"}, time.Time{}, 5*time.Hour, zone)
	if want := time.Date(2026, 12, 2, 3, 30, 0, 0, zone); !got.Equal(want) {
		t.Fatalf("tag time %v, want %v", got, want)
	}
}

func TestServerSkew(t *testing.T) {
	created := time.Date(2026, 12, 2, 13, 0, 4, 0, time.UTC)
	snap := func(save string, states ...string) romm.Snapshot {
		s := romm.Snapshot{CreatedAt: created, States: map[string]map[string]romm.SnapshotState{"mgba": {}}}
		if save != "" {
			s.Save = &romm.SnapshotSave{FileName: save}
		}
		for i, name := range states {
			s.States["mgba"][strconv.Itoa(i)] = romm.SnapshotState{FileName: name}
		}
		return s
	}
	for _, c := range []struct {
		name string
		snap romm.Snapshot
		want time.Duration
	}{
		{"utc server", snap("g [2026-12-02_13-00-02-500].srm", "0_a [2026-11-30_09-00-00].state"), 0},
		{"new york server", snap("", "0_a [2026-12-02_08-00-01-200].state", "1_b [2026-11-30_09-00-00].state"), 5 * time.Hour},
		{"east of utc", snap("g [2026-12-02_18-30-03].srm"), -5*time.Hour - 30*time.Minute},
		{"newest file is old", snap("g [2026-12-02_09-14-00].srm", "0_a [2026-12-01_10-00-00].state"), 0},
		{"newest file just under an hour", snap("g [2026-12-02_12-00-40].srm"), 0},
		{"beyond any zone", snap("g [2026-12-01_20-00-03].srm"), 0},
		{"no tags", snap("g.srm", "0_a.state"), 0},
		{"no files", snap(""), 0},
		{"no created time", romm.Snapshot{Save: &romm.SnapshotSave{FileName: "g [2026-12-02_08-00-03].srm"}}, 0},
	} {
		if got := serverSkew(c.snap); got != c.want {
			t.Errorf("%s: skew %v, want %v", c.name, got, c.want)
		}
	}
}

func TestLegacyHeldBackUnlessCurrentHasStates(t *testing.T) {
	if !legacyApplies(savesync.ReasonPushStatesEmptyChannel, nil) {
		t.Fatal("states-only game on an empty channel should wait for legacy saves")
	}
	cur := &romm.Snapshot{ID: 4, States: map[string]map[string]romm.SnapshotState{"mgba": {"3": {ID: 1}}}}
	if legacyApplies(savesync.ReasonPushStatesEmptyChannel, cur) || legacyApplies(savesync.ReasonNothingNoSave, cur) {
		t.Fatal("a current with states is not a legacy candidate")
	}
	if !legacyApplies(savesync.ReasonPushEmptyChannel, nil) || legacyApplies(savesync.ReasonPushStatesChanged, nil) {
		t.Fatal("save reasons")
	}
}

func TestStatesOnlyPushNamesHeldParentWhenChannelHasNoCurrent(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "3_2026-12-01_10-00-00.state", "three")
	r.hold(t, "ch-1", 3, "")
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, nil)}
	r.srv.Pushes = []pushResult{{R: written(9)}}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonPushStatesEmptyChannel || line.Outcome != OutcomeDone {
		t.Fatalf("line %+v", line)
	}
	m := lastPush(t, r).Manifest
	if m.ParentSnapshotID == nil || *m.ParentSnapshotID != 3 || m.ExpectedCurrentID != nil {
		t.Fatalf("parent %v expected %v", m.ParentSnapshotID, m.ExpectedCurrentID)
	}
	if len(r.srv.HoldCalls) != 0 {
		t.Fatalf("holds %v", r.srv.HoldCalls)
	}
}

func TestMissingHeldSnapshotDegradesToConflictOrAdopt(t *testing.T) {
	for _, local := range []string{"mine", "srv3"} {
		r := newRunEnv(t)
		putState(t, r, "3_2026-12-01_10-00-00.state", local)
		r.hold(t, "ch-1", 3, "")
		r.srv.SnapshotErr = &romm.StatusError{Code: 404}
		cur := &romm.Snapshot{ID: 4}
		r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(40, "3_x.state", "srv3")})
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		want, outcome := savesync.ReasonConflictStatesBothChanged, OutcomeRecorded
		if local == "srv3" {
			want, outcome = savesync.ReasonAdoptStatesMatchCurrent, OutcomeDone
		}
		if line.Reason != want || line.Outcome != outcome {
			t.Fatalf("%s: line %+v", local, line)
		}
		if !reflect.DeepEqual(r.srv.SnapshotCalls, []int{3}) {
			t.Fatalf("%s: snapshots %v", local, r.srv.SnapshotCalls)
		}
	}
}

func TestCommitPlacesWritesBeforeRemovals(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "old")
	putState(t, r, "3_2026-11-01_01-00-00.state", "mine")
	put(t, r.root, statesDir+"/3_2026-12-02_08-30-00.state/blocker", "x")
	r.hold(t, "ch-1", 3, "old")
	r.heldSnapshot(t, 3, "old", map[string]string{"3": "mine"})
	cur := r.snapshot(t, 4, "new")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(43, "3_y [2026-12-02_08-30-00-000].state", "srv3")})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Outcome != OutcomeFailed {
		t.Fatalf("line %+v", line)
	}
	if get(t, r.root, statesDir+"/3_2026-11-01_01-00-00.state") != "mine" {
		t.Fatal("old state removed before the new one was placed")
	}
	rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if rec.Held != 3 {
		t.Fatalf("record %+v", rec)
	}
}

func TestEmulatorIsCoreOnlyWhenStandalone(t *testing.T) {
	r := newRunEnv(t)
	rules, _ := r.e.stateRules(gbaGame())
	loc := firmware.SaveLocation{Dir: gbaDir, Emulator: "gpsp"}
	for emulator, want := range map[string]string{"retroarch": "gpsp", "duckstation": "duckstation"} {
		g := gbaGame()
		g.Emulator = emulator
		got, err := r.e.gameCore(context.Background(), g, loc, rules)
		if err != nil || got != want {
			t.Fatalf("%s: core %q err %v", emulator, got, err)
		}
	}
}

func TestGameCoreStoredOnlyWhenLineCompletes(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "data")
	r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll, DryRun: true})
	if _, _, ok, _ := r.e.Records.GameCore(context.Background(), "dev-a", 5); ok {
		t.Fatal("stored on dry run")
	}
	r.run(t, []Game{stateGame()}, RunOptions{Phase: PhasePre})
	if _, _, ok, _ := r.e.Records.GameCore(context.Background(), "dev-a", 5); ok {
		t.Fatal("stored on a deferred line")
	}
	r.srv.Pushes = []pushResult{{R: written(9)}}
	r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll})
	if core, _, ok, _ := r.e.Records.GameCore(context.Background(), "dev-a", 5); !ok || core != "mgba" {
		t.Fatalf("core %q ok %v", core, ok)
	}
}

func TestAdoptOnFirstSyncChecksStates(t *testing.T) {
	cases := []struct {
		name   string
		local  map[string]string
		server map[string]string
		reason savesync.Reason
		files  map[string]string
	}{
		{"local slot the current lacks", map[string]string{"resume.state": "mine"}, map[string]string{"auto": "theirs", "3": "three"}, savesync.ReasonConflictStatesFirstSync, map[string]string{"resume.state": "mine"}},
		{"no local states", nil, map[string]string{"auto": "theirs", "3": "three"}, savesync.ReasonDownloadStatesFirstSync, map[string]string{"resume.state": "theirs", "3_2026-12-02_08-30-00.state": "three"}},
		{"local states held by the current", map[string]string{"resume.state": "theirs"}, map[string]string{"auto": "theirs", "3": "three"}, savesync.ReasonDownloadStatesFirstSync, map[string]string{"resume.state": "theirs", "3_2026-12-02_08-30-00.state": "three"}},
		{"states agree", map[string]string{"resume.state": "theirs"}, map[string]string{"auto": "theirs"}, savesync.ReasonAdoptMatchesCurrent, map[string]string{"resume.state": "theirs"}},
	}
	for _, c := range cases {
		r := newRunEnv(t)
		put(t, r.root, gameSave, "data")
		for name, body := range c.local {
			putState(t, r, name, body)
		}
		cur := r.snapshot(t, 4, "data")
		slots := map[string]romm.SnapshotState{}
		for slot, body := range c.server {
			name := "resume [2026-12-02_08-30-00-000].state"
			if slot != "auto" {
				name = slot + "_x [2026-12-02_08-30-00-000].state"
			}
			slots[slot] = r.serveState(40+len(slots), name, body)
		}
		r.withStates(cur, "mgba", slots)
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, cur)}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if line.Reason != c.reason {
			t.Fatalf("%s: line %+v", c.name, line)
		}
		var want []string
		for name := range c.files {
			want = append(want, name)
		}
		sort.Strings(want)
		if names := stateNames(t, r); !reflect.DeepEqual(names, want) {
			t.Fatalf("%s: files %v", c.name, names)
		}
		for name, body := range c.files {
			if got := get(t, r.root, statesDir+"/"+name); got != body {
				t.Fatalf("%s: %s = %q", c.name, name, got)
			}
		}
		if get(t, r.root, gameSave) != "data" {
			t.Fatalf("%s: save changed", c.name)
		}
		rec, ok, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
		if c.reason == savesync.ReasonConflictStatesFirstSync {
			if line.Outcome != OutcomeRecorded || ok || len(r.srv.HoldCalls) != 0 {
				t.Fatalf("%s: outcome %s record %+v holds %v", c.name, line.Outcome, rec, r.srv.HoldCalls)
			}
			again := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
			if again.Reason != savesync.ReasonConflictStatesFirstSync || len(r.srv.PushCalls) != 0 {
				t.Fatalf("%s: second run %+v pushes %d", c.name, again, len(r.srv.PushCalls))
			}
			continue
		}
		if line.Outcome != OutcomeDone || !ok || rec.Held != 4 {
			t.Fatalf("%s: outcome %s record %+v", c.name, line.Outcome, rec)
		}
	}
}

func TestAdoptAfterSaveChangeChecksHeldStates(t *testing.T) {
	cases := []struct {
		local  string
		reason savesync.Reason
		after  string
	}{
		{"base", savesync.ReasonDownloadStatesServerAhead, "theirs"},
		{"mine", savesync.ReasonConflictStatesBothChanged, "mine"},
		{"theirs", savesync.ReasonAdoptChangedToCurrent, "theirs"},
	}
	for _, c := range cases {
		r := newRunEnv(t)
		put(t, r.root, gameSave, "new")
		putState(t, r, "3_2026-12-01_10-00-00.state", c.local)
		r.hold(t, "ch-1", 3, "old")
		r.withStates(r.snapshot(t, 3, "old"), "mgba", map[string]romm.SnapshotState{"3": {ID: 30, ContentHash: sum("base")}})
		cur := r.snapshot(t, 4, "new")
		r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(40, "3_x [2026-12-02_08-30-00-000].state", "theirs")})
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if line.Reason != c.reason {
			t.Fatalf("%s: line %+v", c.local, line)
		}
		names := stateNames(t, r)
		if len(names) != 1 || get(t, r.root, statesDir+"/"+names[0]) != c.after {
			t.Fatalf("%s: files %v", c.local, names)
		}
		rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
		wantHeld := 4
		if c.reason == savesync.ReasonConflictStatesBothChanged {
			wantHeld = 3
		}
		if rec.Held != wantHeld || get(t, r.root, gameSave) != "new" {
			t.Fatalf("%s: record %+v", c.local, rec)
		}
	}
}

func TestDownloadCommitsStatesBeforeSaveAndHeals(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "old")
	putState(t, r, "3_2026-12-01_10-00-00.state", "base")
	r.hold(t, "ch-1", 3, "old")
	r.withStates(r.snapshot(t, 3, "old"), "mgba", map[string]romm.SnapshotState{"3": {ID: 30, ContentHash: sum("base")}})
	cur := r.snapshot(t, 4, "new")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(40, "3_x [2026-12-02_08-30-00-000].state", "theirs")})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	dir := r.real(gbaDir)
	if err := os.Chmod(dir, 0555); err != nil {
		t.Fatal(err)
	}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if line.Outcome != OutcomeFailed {
		t.Fatalf("line %+v", line)
	}
	if names := stateNames(t, r); !reflect.DeepEqual(names, []string{"3_2026-12-02_08-30-00.state"}) {
		t.Fatalf("files %v", names)
	}
	rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if get(t, r.root, gameSave) != "old" || rec.Held != 3 {
		t.Fatalf("record %+v", rec)
	}
	line = oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonDownloadServerAhead || line.Outcome != OutcomeDone || get(t, r.root, gameSave) != "new" {
		t.Fatalf("second run %+v", line)
	}
}

func TestRefusedSaveAfterStatesCommitKeepsBackup(t *testing.T) {
	r := newRunEnv(t)
	put(t, r.root, gameSave, "old")
	putState(t, r, "3_2026-12-01_10-00-00.state", "base")
	r.hold(t, "ch-1", 3, "old")
	r.withStates(r.snapshot(t, 3, "old"), "mgba", map[string]romm.SnapshotState{"3": {ID: 30, ContentHash: sum("base")}})
	cur := r.snapshot(t, 4, "not a zip")
	cur.Save.Shape = romm.ShapeMulti
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(40, "3_x [2026-12-02_08-30-00-000].state", "theirs")})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonUnsupported || line.Outcome != OutcomeSkipped || line.Backup == "" {
		t.Fatalf("line %+v", line)
	}
	got, err := os.ReadFile(filepath.Join(line.Backup, "states", "mgba", "3_2026-12-01_10-00-00.state"))
	if err != nil || string(got) != "base" {
		t.Fatalf("backup %q %v", got, err)
	}
}

func TestServerAheadWithChangedStatesConflicts(t *testing.T) {
	cases := []struct {
		name    string
		local   map[string]string
		held    map[string]string
		unknown bool
		reason  savesync.Reason
	}{
		{"numbered slot changed", map[string]string{"3_2026-12-01_10-00-00.state": "mine-new"}, map[string]string{"3": "base"}, false, savesync.ReasonConflictStatesBothChanged},
		{"slot unchanged", map[string]string{"3_2026-12-01_10-00-00.state": "base"}, map[string]string{"3": "base"}, false, savesync.ReasonDownloadServerAhead},
		{"slot already the current's", map[string]string{"3_2026-12-01_10-00-00.state": "theirs"}, map[string]string{"3": "base"}, false, savesync.ReasonDownloadServerAhead},
		{"auto alone changed", map[string]string{"resume.state": "mine-auto", "3_2026-12-01_10-00-00.state": "base"}, map[string]string{"3": "base", "auto": "base-auto"}, false, savesync.ReasonDownloadServerAhead},
		{"held unknown with local states", map[string]string{"3_2026-12-01_10-00-00.state": "base"}, nil, true, savesync.ReasonConflictStatesBothChanged},
		{"held unknown without local states", nil, nil, true, savesync.ReasonDownloadServerAhead},
	}
	for _, c := range cases {
		r := newRunEnv(t)
		put(t, r.root, gameSave, "data")
		for name, body := range c.local {
			putState(t, r, name, body)
		}
		r.hold(t, "ch-1", 3, "data")
		held := map[string]romm.SnapshotState{}
		for slot, body := range c.held {
			held[slot] = romm.SnapshotState{ID: 30 + len(held), ContentHash: sum(body)}
		}
		r.withStates(r.snapshot(t, 3, "data"), "mgba", held)
		if c.unknown {
			r.srv.SnapshotErr = &romm.StatusError{Code: 404}
		}
		cur := r.snapshot(t, 4, "new")
		r.withStates(cur, "mgba", map[string]romm.SnapshotState{"3": r.serveState(40, "3_x [2026-12-02_08-30-00-000].state", "theirs")})
		r.srv.Channel = []romm.Channel{channelFor("ch-1", "Main", 5, cur)}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if line.Reason != c.reason {
			t.Fatalf("%s: line %+v", c.name, line)
		}
		rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
		if c.reason == savesync.ReasonConflictStatesBothChanged {
			if line.Outcome != OutcomeRecorded || rec.Held != 3 || get(t, r.root, gameSave) != "data" || len(r.srv.StateCalls) != 0 {
				t.Fatalf("%s: line %+v record %+v", c.name, line, rec)
			}
			for name, body := range c.local {
				if get(t, r.root, statesDir+"/"+name) != body {
					t.Fatalf("%s: %s replaced", c.name, name)
				}
			}
			cf, ok, _ := r.e.Records.Conflict(context.Background(), "dev-a", 5)
			if !ok || cf.Reason != savesync.ReasonConflictStatesBothChanged || cf.HeldID != 3 || cf.CurrentID != 4 {
				t.Fatalf("%s: conflict %+v", c.name, cf)
			}
			continue
		}
		if line.Outcome != OutcomeDone || rec.Held != 4 || get(t, r.root, gameSave) != "new" {
			t.Fatalf("%s: line %+v record %+v", c.name, line, rec)
		}
	}
}

func TestStandaloneEmulatorIsSaveLayout(t *testing.T) {
	for emulator, want := range map[string]string{"duckstation": "duckstation", "retroarch": "gpsp"} {
		r := newRunEnv(t)
		put(t, r.root, gameSave, "data")
		g := gbaGame()
		g.Emulator = emulator
		l, err := r.e.measureGame(context.Background(), g, nil, PhaseAll)
		if err != nil {
			t.Fatal(err)
		}
		if len(r.units.Collected) == 0 || r.units.Collected[0].Emulator != want || l.Loc.Emulator != want {
			t.Fatalf("%s: layout %+v loc %+v", emulator, r.units.Collected, l.Loc)
		}
	}
}

func TestSaveFailureAfterStagingCommitsNothing(t *testing.T) {
	for _, name := range []string{"fetch", "verify"} {
		r := newRunEnv(t)
		downloadScenario(t, r, time.UTC)
		if name == "fetch" {
			r.srv.DownloadErr = &romm.StatusError{Code: 500}
		} else {
			r.srv.Bodies[4] = []byte("corrupt")
		}
		line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		if line.Outcome != OutcomeFailed || len(r.srv.StateCalls) == 0 || len(r.srv.DownloadCalls) != 1 {
			t.Fatalf("%s: line %+v states %v saves %v", name, line, r.srv.StateCalls, r.srv.DownloadCalls)
		}
		want := []string{"2_2026-11-30_10-00-00.png", "2_2026-11-30_10-00-00.state", "resume.state"}
		if names := stateNames(t, r); !reflect.DeepEqual(names, want) {
			t.Fatalf("%s: files %v", name, names)
		}
		if get(t, r.root, statesDir+"/resume.state") != "myauto" || get(t, r.root, gameSave) != "old" {
			t.Fatalf("%s: local files changed", name)
		}
		saves, err := os.ReadDir(r.real(gbaDir))
		if err != nil || len(saves) != 1 {
			t.Fatalf("%s: save folder %v %v", name, saves, err)
		}
		if temp, _ := os.ReadDir(r.e.TempDir); len(temp) != 0 {
			t.Fatalf("%s: temp %v", name, temp)
		}
		rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
		if rec.Held != 3 || len(r.srv.HoldCalls) != 0 {
			t.Fatalf("%s: record %+v holds %v", name, rec, r.srv.HoldCalls)
		}
	}
}

func TestRememberCoreFailureOnlyWarns(t *testing.T) {
	for _, resolve := range []bool{false, true} {
		r := newRunEnv(t)
		var logged bytes.Buffer
		r.e.Log = slog.New(slog.NewTextHandler(&logged, nil))
		if _, err := r.e.Records.DB.Exec(`CREATE TRIGGER fail_core BEFORE INSERT ON sync_game_cores BEGIN SELECT RAISE(ABORT, 'disk full'); END`); err != nil {
			t.Fatal(err)
		}
		put(t, r.root, gameSave, "mine")
		r.srv.Pushes = []pushResult{{R: written(9)}}
		var line Line
		if resolve {
			r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, r.snapshot(t, 4, "theirs"))}
			if c := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll})); c.Reason != savesync.ReasonConflictFirstSync {
				t.Fatalf("conflict line %+v", c)
			}
			rep, err := r.e.Resolve(context.Background(), stateGame(), ChoiceKeepLocal, false)
			if err != nil {
				t.Fatal(err)
			}
			line = oneLine(t, rep)
		} else {
			line = oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
		}
		if line.Outcome != OutcomeDone || line.Error != "" {
			t.Fatalf("resolve %v: line %+v", resolve, line)
		}
		if rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5); rec.Held != 9 {
			t.Fatalf("resolve %v: record %+v", resolve, rec)
		}
		if !strings.Contains(logged.String(), "level=WARN") || !strings.Contains(logged.String(), "disk full") {
			t.Fatalf("resolve %v: log %q", resolve, logged.String())
		}
	}
}

func TestStatesOnlyKeepLocalRecordsCarriedSave(t *testing.T) {
	r := newRunEnv(t)
	putState(t, r, "3_2026-12-01_10-00-00.state", "mine")
	cur := r.snapshot(t, 4, "theirs")
	r.withStates(cur, "mgba", map[string]romm.SnapshotState{"auto": {ID: 1, ContentHash: sum("a")}})
	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, cur)}
	if c := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll})); c.Reason != savesync.ReasonConflictStatesFirstSync {
		t.Fatalf("conflict line %+v", c)
	}
	carried := r.snapshot(t, 9, "theirs")
	r.withStates(carried, "mgba", map[string]romm.SnapshotState{"3": {ID: 2, ContentHash: sum("mine")}})
	r.srv.Pushes = []pushResult{{R: romm.PushResult{Kind: romm.PushWritten, Snapshot: carried}}}
	rep, err := r.e.Resolve(context.Background(), stateGame(), ChoiceKeepLocal, false)
	if err != nil {
		t.Fatal(err)
	}
	if line := oneLine(t, rep); line.Outcome != OutcomeDone {
		t.Fatalf("resolve line %+v", line)
	}
	if m := lastPush(t, r).Manifest; m.Save != nil {
		t.Fatalf("manifest save %+v", m.Save)
	}
	rec, _, _ := r.e.Records.Record(context.Background(), "dev-a", 5)
	if rec.Held != 9 || rec.Hashes != hashOf(t, []byte("theirs")) || rec.Shape != romm.ShapeSingle || rec.Format != romm.FormatNative {
		t.Fatalf("record after keep local %+v", rec)
	}

	r.srv.Channel = []romm.Channel{channelFor("ch-1", "default", 5, carried)}
	line := oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonDownloadLocalMissing || line.Outcome != OutcomeDone {
		t.Fatalf("download line %+v", line)
	}
	placed := "mnt/SDCARD/Saves/GBA/Game.srm"
	if got := get(t, r.root, placed); got != "theirs" {
		t.Fatalf("save %q", got)
	}
	if get(t, r.root, statesDir+"/3_2026-12-01_10-00-00.state") != "mine" {
		t.Fatal("state replaced")
	}

	put(t, r.root, placed, "mine-later")
	r.srv.Pushes = []pushResult{{R: written(10)}}
	line = oneLine(t, r.run(t, []Game{stateGame()}, RunOptions{Phase: PhaseAll}))
	if line.Reason != savesync.ReasonPushLocalChanged || line.Outcome != OutcomeDone {
		t.Fatalf("push line %+v", line)
	}
	m := lastPush(t, r).Manifest
	if m.ExpectedCurrentID == nil || *m.ExpectedCurrentID != 9 || m.Save == nil || m.Save.Hash != sum("mine-later") {
		t.Fatalf("manifest %+v", m)
	}
}
