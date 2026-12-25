package fakeromm

import (
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
)

func TestFakeServerPagingAndUpdatedAfter(t *testing.T) {
	f := New(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Platforms = []romm.Platform{{ID: 1, Slug: "gb"}, {ID: 2, Slug: "gba"}}
	for i := 1; i <= 5; i++ {
		f.Roms = append(f.Roms, romm.Rom{ID: i, PlatformID: 1, UpdatedAt: base.Add(time.Duration(i) * time.Hour)})
	}
	f.Roms = append(f.Roms, romm.Rom{ID: 9, PlatformID: 2, UpdatedAt: base})
	ctx := context.Background()

	page, err := f.Client.Roms(ctx, romm.RomsQuery{PlatformID: 1, Limit: 2, Offset: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 2 || page.Items[0].ID != 3 || page.Items[1].ID != 4 {
		t.Fatalf("page = %+v", page.Items)
	}

	last, err := f.Client.Roms(ctx, romm.RomsQuery{PlatformID: 1, Limit: 2, Offset: 4})
	if err != nil || len(last.Items) != 1 {
		t.Fatalf("last = %+v err = %v", last.Items, err)
	}

	cursor := base.Add(3 * time.Hour).Format(time.RFC3339Nano)
	after, err := f.Client.Roms(ctx, romm.RomsQuery{PlatformID: 1, UpdatedAfter: cursor, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Items) != 2 || after.Items[0].ID != 4 {
		t.Fatalf("strict updated_after returned %+v", after.Items)
	}

	if f.RomPages(1) != 3 {
		t.Fatalf("romPages = %d", f.RomPages(1))
	}
	if len(f.CallsTo("/api/roms")) != 3 {
		t.Fatalf("calls = %+v", f.Calls())
	}
}

func TestFakeServerIdentifiersAndCollections(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	f.Platforms = []romm.Platform{{ID: 3}, {ID: 1}}
	f.Roms = []romm.Rom{{ID: 7, PlatformID: 1}, {ID: 2, PlatformID: 1}}
	f.Collections[romm.CollectionRegular] = []Collection{
		{ID: "10", Name: "a", RomIDs: []int{2}, UpdatedAt: base},
		{ID: "11", Name: "b", RomIDs: []int{7}, UpdatedAt: base.Add(time.Hour)},
	}
	f.Collections[romm.CollectionVirtual] = []Collection{{ID: "abc", Name: "v", RomIDs: []int{2}, UpdatedAt: base}}

	ids, err := f.Client.RomIDs(ctx)
	if err != nil || !reflect.DeepEqual(ids, []int{2, 7}) {
		t.Fatalf("rom ids = %v err = %v", ids, err)
	}
	pids, err := f.Client.PlatformIDs(ctx)
	if err != nil || !reflect.DeepEqual(pids, []int{3, 1}) {
		t.Fatalf("platform ids = %v err = %v", pids, err)
	}
	cids, err := f.Client.CollectionIDs(ctx, romm.CollectionRegular)
	if err != nil || !reflect.DeepEqual(cids, []string{"10", "11"}) {
		t.Fatalf("collection ids = %v err = %v", cids, err)
	}
	vids, err := f.Client.CollectionIDs(ctx, romm.CollectionVirtual)
	if err != nil || !reflect.DeepEqual(vids, []string{"abc"}) {
		t.Fatalf("virtual ids = %v err = %v", vids, err)
	}
	cols, err := f.Client.Collections(ctx, romm.CollectionRegular, base.Format(time.RFC3339Nano))
	if err != nil || len(cols) != 1 || cols[0].RemoteID != "11" {
		t.Fatalf("collections = %+v err = %v", cols, err)
	}
	virt, err := f.Client.Collections(ctx, romm.CollectionVirtual, "")
	if err != nil || len(virt) != 1 || virt[0].RemoteID != "abc" {
		t.Fatalf("virtual = %+v err = %v", virt, err)
	}
}

func TestFakeServerFailureAndHook(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	f.Roms = []romm.Rom{{ID: 1, PlatformID: 5}}
	f.SetFailAfter(5, 2)
	var seen []int
	f.SetBeforePage(func(platformID, offset int) { seen = append(seen, offset) })

	if _, err := f.Client.Roms(ctx, romm.RomsQuery{PlatformID: 5, Limit: 1}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Client.Roms(ctx, romm.RomsQuery{PlatformID: 5, Limit: 1, Offset: 1}); err == nil {
		t.Fatal("second page should fail")
	}
	if !reflect.DeepEqual(seen, []int{0, 1}) {
		t.Fatalf("hook saw %v", seen)
	}

	f.FailPath("/api/platforms")
	if _, err := f.Client.Platforms(ctx); err == nil {
		t.Fatal("forced path should fail")
	}
}

func TestFakeHeartbeatNeedsNoSignIn(t *testing.T) {
	ctx := context.Background()

	f := New(t)
	f.SetUnauthorized(true)
	if _, err := f.Client.Heartbeat(ctx); err != nil {
		t.Fatalf("unauthorized server: %v", err)
	}

	g := New(t)
	g.RejectToken("tok")
	c := romm.New(romm.Options{BaseURL: g.URL(), AuthHeader: "Bearer tok"})
	if _, err := c.Heartbeat(ctx); err != nil {
		t.Fatalf("rejected token: %v", err)
	}
	if _, err := c.Platforms(ctx); !romm.IsUnauthorized(err) {
		t.Fatalf("other paths must stay unauthorized: %v", err)
	}
}

func TestFakeServerContentDetailAndFirmware(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	f.Roms = []romm.Rom{{ID: 1, PlatformID: 2, Name: "plain"}, {ID: 2, PlatformID: 2, Name: "listed"}}
	f.Details = map[int]romm.RomDetail{2: {Rom: romm.Rom{ID: 2, Name: "detailed"}, PathManual: "m.pdf"}}
	f.Content = map[int][]byte{1: []byte("rom-bytes")}
	f.FirmwareList = []romm.Firmware{{ID: 5, PlatformID: 2, FileName: "bios.bin"}, {ID: 6, PlatformID: 3, FileName: "other.bin"}}
	f.FirmwareContent = map[int][]byte{5: []byte("bios")}

	d, err := f.Client.RomDetail(ctx, 1)
	if err != nil || d.Name != "plain" {
		t.Fatalf("fallback detail = %+v err = %v", d.Rom, err)
	}
	d, err = f.Client.RomDetail(ctx, 2)
	if err != nil || d.Name != "detailed" || d.PathManual != "m.pdf" {
		t.Fatalf("detail = %+v err = %v", d, err)
	}
	if _, err := f.Client.RomDetail(ctx, 99); !romm.IsNotFound(err) {
		t.Fatalf("missing detail err = %v", err)
	}

	body, err := f.Client.Download(ctx, romm.RomContentPath(1, "a b.gb"), url.Values{"file_ids": {"3,4"}, "purpose": {"download"}})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != "rom-bytes" || body.Size != 9 {
		t.Fatalf("data = %q size = %d", data, body.Size)
	}
	calls := f.CallsTo("/api/roms/1/content/a b.gb")
	if len(calls) != 1 || !strings.Contains(calls[0].Query, "file_ids=3%2C4") {
		t.Fatalf("calls = %+v", calls)
	}
	if _, err := f.Client.Download(ctx, romm.RomContentPath(7, "x"), nil); !romm.IsNotFound(err) {
		t.Fatalf("missing content err = %v", err)
	}

	list, err := f.Client.PlatformFirmware(ctx, 2)
	if err != nil || len(list) != 1 || list[0].ID != 5 {
		t.Fatalf("firmware = %+v err = %v", list, err)
	}
	body, err = f.Client.Download(ctx, romm.FirmwareContentPath(5, "bios.bin"), nil)
	if err != nil {
		t.Fatal(err)
	}
	data, _ = io.ReadAll(body)
	body.Close()
	if string(data) != "bios" || body.Size != 4 {
		t.Fatalf("firmware data = %q size = %d", data, body.Size)
	}
}

func TestFakeServerContentDelayHonorsCancel(t *testing.T) {
	f := New(t)
	f.Content = map[int][]byte{1: []byte("x")}
	f.SetContentDelay(5 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := f.Client.Download(ctx, romm.RomContentPath(1, "x"), nil); err == nil {
		t.Fatal("expected cancellation")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("delay did not honor cancel")
	}
}

func TestFakeServerServesAssets(t *testing.T) {
	f := New(t)
	f.Assets = map[string][]byte{"/assets/romm/resources/a.png": []byte("img")}
	body, err := f.Client.Download(context.Background(), "/assets/romm/resources/a.png", nil)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(body)
	body.Close()
	if string(data) != "img" || body.Size != 3 {
		t.Fatalf("data = %q size = %d", data, body.Size)
	}
	if _, err := f.Client.Download(context.Background(), "/assets/romm/resources/none.png", nil); !romm.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

func pushPart(name string, data []byte) []romm.PushPart {
	return []romm.PushPart{{Name: "save", FileName: name, Open: func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}}}
}

func saveManifest(channel string, data []byte, hardcore bool) romm.Manifest {
	sum := md5.Sum(data)
	return romm.Manifest{
		RomFileID:  42,
		ChannelID:  channel,
		Label:      "main",
		Save:       &romm.ManifestSave{Hash: hex.EncodeToString(sum[:]), Shape: romm.ShapeSingle, Format: romm.FormatNative},
		IsHardcore: hardcore,
		Emulator:   "emu",
		Core:       "core",
	}
}

func TestFakePushCreatesChannel(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	res, err := f.Client.Push(ctx, "dev", saveManifest("c1", data, false), pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != romm.PushWritten || res.Snapshot.ID != 1 || res.Snapshot.Save.ID != 1 {
		t.Fatalf("res = %+v", res)
	}
	if res.Snapshot.Save.DownloadPath != "/api/saves/1/content?name=a.srm" {
		t.Fatalf("download path = %q", res.Snapshot.Save.DownloadPath)
	}
	chans, err := f.Client.Channels(ctx, "dev", []int{42})
	if err != nil || len(chans) != 1 {
		t.Fatalf("channels = %+v err = %v", chans, err)
	}
	c := chans[0]
	if c.ID != "c1" || !c.IsOwn || c.RomFileID == nil || *c.RomFileID != 42 || c.CurrentSnapshotID == nil || *c.CurrentSnapshotID != 1 || c.Current == nil || c.Current.ID != 1 {
		t.Fatalf("channel = %+v", c)
	}
	other, err := f.Client.Channels(ctx, "dev", []int{7})
	if err != nil || len(other) != 0 {
		t.Fatalf("other = %+v err = %v", other, err)
	}
}

func TestFakePushMissingThenPart(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	m := saveManifest("c1", data, false)
	res, err := f.Client.Push(ctx, "dev", m, nil)
	if err != nil || res.Kind != romm.PushMissing || !reflect.DeepEqual(res.Missing, []string{"save"}) {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	res, err = f.Client.Push(ctx, "dev", m, pushPart("a.srm", data))
	if err != nil || res.Kind != romm.PushWritten {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	next := []byte("save two")
	m2 := saveManifest("c1", next, false)
	id := res.Snapshot.ID
	m2.ExpectedCurrentID = &id
	res, err = f.Client.Push(ctx, "dev", m2, pushPart("a.srm", next))
	if err != nil || res.Kind != romm.PushWritten || res.Snapshot.ID != 2 || res.Snapshot.Save.ID != 2 {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	back := saveManifest("c1", data, false)
	id = res.Snapshot.ID
	back.ExpectedCurrentID = &id
	res, err = f.Client.Push(ctx, "dev", back, nil)
	if err != nil || res.Kind != romm.PushWritten || res.Snapshot.ID != 3 || res.Snapshot.Save.ContentHash != m.Save.Hash {
		t.Fatalf("res = %+v err = %v", res, err)
	}
}

func TestFakePushUnchanged(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	m := saveManifest("c1", data, false)
	first, err := f.Client.Push(ctx, "dev", m, pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	id := first.Snapshot.ID
	m.ExpectedCurrentID = &id
	for _, part := range [][]romm.PushPart{nil, pushPart("a.srm", data)} {
		res, err := f.Client.Push(ctx, "dev", m, part)
		if err != nil || res.Kind != romm.PushUnchanged || res.Snapshot.ID != id {
			t.Fatalf("res = %+v err = %v", res, err)
		}
	}
	hc := m
	hc.IsHardcore = true
	res, err := f.Client.Push(ctx, "dev", hc, nil)
	if err != nil || res.Kind != romm.PushWritten || res.Snapshot.ID != 2 || !res.Snapshot.IsHardcore {
		t.Fatalf("res = %+v err = %v", res, err)
	}
}

func TestFakePushMoved(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	first, err := f.Client.Push(ctx, "dev", saveManifest("c1", data, false), pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	stale := []byte("stale")
	m := saveManifest("c1", stale, false)
	res, err := f.Client.Push(ctx, "dev", m, pushPart("a.srm", stale))
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != romm.PushMoved || res.Reason != romm.ReasonMoved || res.Current.ID != first.Snapshot.ID || res.Snapshot.ID != 2 || res.Snapshot.Kind != romm.KindBranch {
		t.Fatalf("res = %+v", res)
	}
	chans, _ := f.Client.Channels(ctx, "dev", []int{42})
	if *chans[0].CurrentSnapshotID != first.Snapshot.ID {
		t.Fatalf("current moved: %+v", chans[0])
	}
}

func TestFakePushHardcoreDowngrade(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	first, err := f.Client.Push(ctx, "dev", saveManifest("c1", data, true), pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	next := []byte("save two")
	m := saveManifest("c1", next, false)
	id := first.Snapshot.ID
	m.ExpectedCurrentID = &id
	res, err := f.Client.Push(ctx, "dev", m, pushPart("a.srm", next))
	if err != nil || res.Kind != romm.PushHardcoreDowngrade {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	m.ApproveHardcoreDowngrade = true
	res, err = f.Client.Push(ctx, "dev", m, pushPart("a.srm", next))
	if err != nil || res.Kind != romm.PushWritten || res.Snapshot.IsHardcore {
		t.Fatalf("res = %+v err = %v", res, err)
	}
}

func TestFakePushAfterSeededIDs(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	seeded := []byte("seeded")
	sum := md5.Sum(seeded)
	seedID, saveID, rf := 5, 3, 42
	f.Mutate(func() {
		f.Saves[saveID] = seeded
		f.Channels = []romm.Channel{{
			ID:                "c1",
			RomFileID:         &rf,
			CurrentSnapshotID: &seedID,
			Current: &romm.Snapshot{
				ID:   seedID,
				Save: &romm.SnapshotSave{ID: saveID, ContentHash: hex.EncodeToString(sum[:])},
			},
		}}
	})
	next := []byte("next")
	m := saveManifest("c1", next, false)
	m.ExpectedCurrentID = &seedID
	res, err := f.Client.Push(ctx, "dev", m, pushPart("a.srm", next))
	if err != nil || res.Kind != romm.PushWritten {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	if res.Snapshot.ID != 6 || res.Snapshot.Save.ID != 4 {
		t.Fatalf("snapshot = %d save = %d", res.Snapshot.ID, res.Snapshot.Save.ID)
	}
	f.Mutate(func() {
		if !bytes.Equal(f.Saves[saveID], seeded) || !bytes.Equal(f.Saves[4], next) {
			t.Errorf("saves = %v", f.Saves)
		}
	})
}

func TestFakeHoldAndDownload(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	first, err := f.Client.Push(ctx, "dev", saveManifest("c1", data, false), pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := f.Client.Hold(ctx, "dev2", first.Snapshot.ID)
	if err != nil || snap.ID != first.Snapshot.ID {
		t.Fatalf("snap = %+v err = %v", snap, err)
	}
	f.Mutate(func() {
		if f.Held["dev2"]["c1"] != first.Snapshot.ID {
			t.Errorf("held = %+v", f.Held)
		}
	})
	body, err := f.Client.DownloadSave(ctx, *snap.Save)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	got, err := io.ReadAll(body)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("got = %q err = %v", got, err)
	}
	if _, err := f.Client.Hold(ctx, "dev2", 99); err == nil {
		t.Fatal("expected error for unknown snapshot")
	}
}

func TestFakeServerSavesByRom(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	none, err := f.Client.Saves(ctx, []int{1})
	if err != nil || len(none) != 0 {
		t.Fatalf("saves = %+v err = %v", none, err)
	}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	f.AddSave(1, romm.Save{ID: 414, FileName: "a.sav", UpdatedAt: at}, []byte("a"))
	f.AddSave(2, romm.Save{ID: 300, FileName: "b.sav", UpdatedAt: at}, []byte("b"))
	f.AddSave(3, romm.Save{ID: 500, FileName: "c.sav", UpdatedAt: at}, []byte("c"))
	got, err := f.Client.Saves(ctx, []int{1, 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != 414 || got[0].RomID != 1 || got[1].ID != 300 || got[1].RomID != 2 || !got[0].UpdatedAt.Equal(at) {
		t.Fatalf("saves = %+v", got)
	}
	if string(f.Saves[414]) != "a" || f.saveNames[414] != "a.sav" {
		t.Fatalf("stored %q %q", f.Saves[414], f.saveNames[414])
	}
	if q := f.CallsTo("/api/saves")[1].Query; q != "rom_ids=1&rom_ids=2" {
		t.Fatalf("query = %q", q)
	}
}

func copyManifest(channel string, copyOf int) romm.Manifest {
	return romm.Manifest{RomFileID: 42, ChannelID: channel, Label: "default", Save: &romm.ManifestSave{CopyOf: copyOf}}
}

func TestFakePushCopyOf(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	legacy := []byte("legacy bytes")
	f.AddSave(1, romm.Save{ID: 414, FileName: "old.sav"}, legacy)
	res, err := f.Client.Push(ctx, "dev", copyManifest("c1", 414), nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Kind != romm.PushWritten || res.Snapshot.Save == nil {
		t.Fatalf("res = %+v", res)
	}
	save := res.Snapshot.Save
	sum := md5.Sum(legacy)
	if save.ID == 414 || save.Format != "" || save.Shape != "" || save.ContentHash != hex.EncodeToString(sum[:]) || save.FileName != "old.sav" {
		t.Fatalf("save = %+v", save)
	}
	if string(f.Saves[save.ID]) != string(legacy) || string(f.Saves[414]) != string(legacy) {
		t.Fatalf("saves = %q %q", f.Saves[save.ID], f.Saves[414])
	}
	chans, err := f.Client.Channels(ctx, "dev", []int{42})
	if err != nil || len(chans) != 1 || chans[0].ID != "c1" || chans[0].Current == nil || chans[0].Current.ID != res.Snapshot.ID {
		t.Fatalf("channels = %+v err = %v", chans, err)
	}
}

func TestFakePushCopyOfExpectedCurrent(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	f.AddSave(1, romm.Save{ID: 414, FileName: "old.sav"}, []byte("legacy"))
	data := []byte("save one")
	first, err := f.Client.Push(ctx, "dev", saveManifest("c1", data, false), pushPart("a.srm", data))
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.Client.Push(ctx, "dev", copyManifest("c1", 414), nil)
	if err != nil || res.Kind != romm.PushMoved || res.Current.ID != first.Snapshot.ID {
		t.Fatalf("res = %+v err = %v", res, err)
	}
	m := copyManifest("c1", 414)
	id := first.Snapshot.ID
	m.ExpectedCurrentID = &id
	res, err = f.Client.Push(ctx, "dev", m, nil)
	if err != nil || res.Kind != romm.PushWritten || res.Snapshot.ParentSnapshotID == nil || *res.Snapshot.ParentSnapshotID != id {
		t.Fatalf("res = %+v err = %v", res, err)
	}
}

func TestFakePushCopyOfUnknown(t *testing.T) {
	f := New(t)
	_, err := f.Client.Push(context.Background(), "dev", copyManifest("c1", 999), nil)
	var se *romm.StatusError
	if !errors.As(err, &se) || se.Code != 404 {
		t.Fatalf("err = %v", err)
	}
	if len(f.Channels) != 0 {
		t.Fatalf("channels = %+v", f.Channels)
	}
}

func TestFakePushCopyOfUnknownChannel(t *testing.T) {
	f := New(t)
	f.AddSave(1, romm.Save{ID: 414}, []byte("legacy"))
	m := copyManifest("nope", 414)
	m.Label = ""
	_, err := f.Client.Push(context.Background(), "dev", m, nil)
	var se *romm.StatusError
	if !errors.As(err, &se) || se.Code != 404 {
		t.Fatalf("err = %v", err)
	}
}

func bytesPart(name, file string, data []byte) romm.PushPart {
	return romm.PushPart{Name: name, FileName: file, Open: func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader(data)), nil
	}}
}

func hashOf(data []byte) string {
	sum := md5.Sum(data)
	return hex.EncodeToString(sum[:])
}

func readAll(t *testing.T, body *romm.Body, err error) string {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	data, err := io.ReadAll(body)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func mustPush(t *testing.T, f *Server, m romm.Manifest, kind romm.PushKind, parts ...romm.PushPart) romm.PushResult {
	t.Helper()
	res, err := f.Client.Push(context.Background(), "dev", m, parts)
	if err != nil || res.Kind != kind {
		t.Fatalf("res = %+v err = %v, want %s", res, err, kind)
	}
	return res
}

func stateHashes(s *romm.Snapshot) map[string]map[string]string {
	out := map[string]map[string]string{}
	for core, slots := range s.States {
		out[core] = map[string]string{}
		for slot, st := range slots {
			out[core][slot] = st.ContentHash
		}
	}
	return out
}

var (
	saveData = []byte("save one")
	autoData = []byte("state auto")
	slotData = []byte("state one")
)

func stateManifest(expected *romm.Snapshot, states map[string]map[string]string) romm.Manifest {
	m := saveManifest("c1", saveData, false)
	m.Core = "mgba"
	m.CoreVersion = "0.10"
	m.EmulatorVersion = "1.19"
	m.States = states
	if expected != nil {
		m.ExpectedCurrentID = &expected.ID
	}
	return m
}

func seedBank(t *testing.T, f *Server) *romm.Snapshot {
	t.Helper()
	bank := map[string]map[string]string{"mgba": {"auto": hashOf(autoData), "1": hashOf(slotData)}}
	return mustPush(t, f, stateManifest(nil, bank), romm.PushWritten,
		bytesPart("save", "a.srm", saveData),
		bytesPart(romm.StatePartName("mgba", "auto"), "a.state.auto", autoData),
		bytesPart(romm.ScreenshotPartName("mgba", "auto"), "a.png", []byte("shot")),
		bytesPart(romm.StatePartName("mgba", "1"), "a.state1", slotData),
	).Snapshot
}

func TestFakePushStoresAndServesStates(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	first := seedBank(t, f)

	got, err := f.Client.Snapshot(ctx, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	auto := got.States["mgba"]["auto"]
	if auto.ContentHash != hashOf(autoData) || auto.FileName != "a.state.auto" || auto.FileSizeBytes != int64(len(autoData)) || auto.CoreVersion != "0.10" || auto.EmulatorVersion != "1.19" {
		t.Fatalf("auto = %+v", auto)
	}
	body, err := f.Client.DownloadState(ctx, auto)
	if data := readAll(t, body, err); data != string(autoData) {
		t.Fatalf("state = %q", data)
	}
	if auto.Screenshot == nil || got.States["mgba"]["1"].Screenshot != nil {
		t.Fatalf("screenshots = %+v", got.States["mgba"])
	}
	body, err = f.Client.DownloadScreenshot(ctx, *auto.Screenshot)
	if data := readAll(t, body, err); data != "shot" {
		t.Fatalf("screenshot = %q", data)
	}
	chans, err := f.Client.Channels(ctx, "dev", []int{42})
	if err != nil || len(chans) != 1 || len(chans[0].Current.States["mgba"]) != 2 {
		t.Fatalf("channels = %+v err = %v", chans, err)
	}
}

func TestFakePushMissingStates(t *testing.T) {
	f := New(t)
	bank := map[string]map[string]string{"mgba": {"auto": hashOf(autoData), "1": hashOf(autoData), "2": hashOf(slotData)}}
	res := mustPush(t, f, stateManifest(nil, bank), romm.PushMissing)
	want := []string{"save", "state:mgba:1", "state:mgba:2", "state:mgba:auto"}
	if !reflect.DeepEqual(res.Missing, want) {
		t.Fatalf("missing = %v", res.Missing)
	}
	res = mustPush(t, f, stateManifest(nil, bank), romm.PushWritten,
		bytesPart("save", "a.srm", saveData),
		bytesPart("state:mgba:1", "a.state1", autoData),
		bytesPart("state:mgba:2", "a.state2", slotData),
	)
	states := res.Snapshot.States["mgba"]
	if states["auto"].ID != states["1"].ID || states["2"].ID == states["1"].ID {
		t.Fatalf("states = %+v", states)
	}
}

func TestFakePushRejectsWrongStateBytesAndUnknownParts(t *testing.T) {
	f := New(t)
	bank := map[string]map[string]string{"mgba": {"auto": hashOf(autoData)}}
	for name, c := range map[string]struct {
		part romm.PushPart
		code int
	}{
		"mismatch": {bytesPart("state:mgba:auto", "a.state", slotData), 422},
		"unknown":  {bytesPart("state:mgba", "a.state", autoData), 400},
	} {
		_, err := f.Client.Push(context.Background(), "dev", stateManifest(nil, bank), []romm.PushPart{bytesPart("save", "a.srm", saveData), c.part})
		var se *romm.StatusError
		if !errors.As(err, &se) || se.Code != c.code {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if len(f.Channels) != 0 {
		t.Fatalf("channels = %+v", f.Channels)
	}
}

func TestFakePushResolvesBanks(t *testing.T) {
	f := New(t)
	first := seedBank(t, f)
	other := []byte("snes state")

	second := mustPush(t, f, stateManifest(first, map[string]map[string]string{"snes9x": {"auto": hashOf(other)}}), romm.PushWritten,
		bytesPart("state:snes9x:auto", "b.state", other)).Snapshot
	want := map[string]map[string]string{
		"mgba":   {"auto": hashOf(autoData), "1": hashOf(slotData)},
		"snes9x": {"auto": hashOf(other)},
	}
	if !reflect.DeepEqual(stateHashes(second), want) {
		t.Fatalf("carried = %v", stateHashes(second))
	}
	if second.States["snes9x"]["auto"].CoreVersion != "" {
		t.Fatalf("core version = %+v", second.States["snes9x"]["auto"])
	}

	third := mustPush(t, f, stateManifest(second, map[string]map[string]string{"mgba": {"1": hashOf(slotData)}}), romm.PushWritten).Snapshot
	want["mgba"] = map[string]string{"1": hashOf(slotData)}
	if !reflect.DeepEqual(stateHashes(third), want) {
		t.Fatalf("replaced = %v", stateHashes(third))
	}

	fourth := mustPush(t, f, stateManifest(third, map[string]map[string]string{"mgba": {}}), romm.PushWritten).Snapshot
	delete(want, "mgba")
	if !reflect.DeepEqual(stateHashes(fourth), want) {
		t.Fatalf("deleted = %v", stateHashes(fourth))
	}

	hc := stateManifest(fourth, nil)
	hc.IsHardcore = true
	fifth := mustPush(t, f, hc, romm.PushWritten).Snapshot
	if len(fifth.States) != 0 || fifth.Save == nil {
		t.Fatalf("hardcore = %+v", fifth)
	}
}

func TestFakePushNamedParentCarriesBank(t *testing.T) {
	f := New(t)
	first := seedBank(t, f)
	other := []byte("snes state")
	m := stateManifest(nil, map[string]map[string]string{"snes9x": {"auto": hashOf(other)}})
	m.ChannelID = "c2"
	m.ParentSnapshotID = &first.ID
	got := mustPush(t, f, m, romm.PushWritten, bytesPart("state:snes9x:auto", "b.state", other)).Snapshot
	want := map[string]map[string]string{
		"mgba":   {"auto": hashOf(autoData), "1": hashOf(slotData)},
		"snes9x": {"auto": hashOf(other)},
	}
	if !reflect.DeepEqual(stateHashes(got), want) || got.ParentSnapshotID == nil || *got.ParentSnapshotID != first.ID {
		t.Fatalf("carried = %v parent = %v", stateHashes(got), got.ParentSnapshotID)
	}
}

func TestFakePushStatesDecideUnchanged(t *testing.T) {
	f := New(t)
	first := seedBank(t, f)

	same := mustPush(t, f, stateManifest(first, nil), romm.PushUnchanged).Snapshot
	listed := mustPush(t, f, stateManifest(first, map[string]map[string]string{"mgba": {"auto": hashOf(autoData), "1": hashOf(slotData)}}), romm.PushUnchanged).Snapshot
	if same.ID != first.ID || listed.ID != first.ID {
		t.Fatalf("ids = %d %d", same.ID, listed.ID)
	}
	stale := stateManifest(nil, nil)
	stale.States = map[string]map[string]string{"mgba": {"auto": hashOf(autoData), "1": hashOf(slotData)}}
	if res := mustPush(t, f, stale, romm.PushUnchanged); res.Snapshot.ID != first.ID {
		t.Fatalf("res = %+v", res)
	}
	shot := mustPush(t, f, stateManifest(first, nil), romm.PushUnchanged, bytesPart("state:mgba:1:screenshot", "b.png", []byte("late"))).Snapshot
	ref := shot.States["mgba"]["1"].Screenshot
	if ref == nil {
		t.Fatalf("no screenshot: %+v", shot.States["mgba"]["1"])
	}
	body, err := f.Client.DownloadScreenshot(context.Background(), *ref)
	if data := readAll(t, body, err); data != "late" {
		t.Fatalf("screenshot = %q", data)
	}
	changed := mustPush(t, f, stateManifest(first, map[string]map[string]string{"mgba": {"1": hashOf(slotData)}}), romm.PushWritten).Snapshot
	if changed.Digest == first.Digest || changed.ID == first.ID {
		t.Fatalf("changed = %+v", changed)
	}
}

func TestFakePushDigestMatchesRomM(t *testing.T) {
	f := New(t)
	snap := mustPush(t, f, stateManifest(nil, map[string]map[string]string{"mgba": {"auto": hashOf(autoData)}}), romm.PushWritten,
		bytesPart("save", "a.srm", saveData), bytesPart("state:mgba:auto", "a.state", autoData)).Snapshot
	if snap.Digest != "sha256:7c3b73ae4e7c2c4031fa971655f478b3668b7df660daa78310c911978a258df8" {
		t.Fatalf("digest = %q", snap.Digest)
	}
}

func postManifest(t *testing.T, f *Server, manifest string) (int, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("manifest", manifest)
	_ = mw.Close()
	resp, err := http.Post(f.URL()+"/api/snapshots?device_id=dev", mw.FormDataContentType(), &body)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, out
}

func TestFakePushNullAndOmittedSave(t *testing.T) {
	f := New(t)
	first := seedBank(t, f)

	m := stateManifest(first, map[string]map[string]string{"mgba": {"1": hashOf(slotData)}})
	m.Save = nil
	second := mustPush(t, f, m, romm.PushWritten).Snapshot
	if second.Save == nil || second.Save.ContentHash != hashOf(saveData) || len(second.States["mgba"]) != 1 {
		t.Fatalf("second = %+v", second)
	}

	status, raw := postManifest(t, f, fmt.Sprintf(`{"rom_file_id":42,"channel_id":"c1","expected_current_id":%d,"save":null}`, second.ID))
	var third romm.Snapshot
	if err := json.Unmarshal(raw, &third); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusCreated || third.Save != nil || len(third.States["mgba"]) != 1 {
		t.Fatalf("status = %d third = %+v", status, third)
	}

	status, raw = postManifest(t, f, fmt.Sprintf(`{"rom_file_id":42,"channel_id":"c1","expected_current_id":%d,"states":{"mgba":{}}}`, first.ID))
	var got struct {
		Branch romm.Snapshot `json:"branch"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	if status != http.StatusConflict || got.Branch.Save == nil || got.Branch.Save.ContentHash != hashOf(saveData) || len(got.Branch.States) != 0 {
		t.Fatalf("status = %d branch = %+v", status, got.Branch)
	}
}

func TestFakeSnapshotReadRecordsNoHold(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	first := seedBank(t, f)
	if _, err := f.Client.Snapshot(ctx, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Client.Hold(ctx, "", first.ID); err == nil {
		t.Fatal("hold without a device should fail")
	}
	f.Mutate(func() {
		if len(f.Held) != 0 {
			t.Errorf("held = %+v", f.Held)
		}
	})
}

func TestFakeSeedStates(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	data := []byte("save one")
	first := mustPush(t, f, saveManifest("c1", data, false), romm.PushWritten, bytesPart("save", "a.srm", data)).Snapshot
	f.SeedStates("c1", "mgba", map[string][]byte{"auto": autoData})

	seeded, err := f.Client.Channels(ctx, "dev", []int{42})
	if err != nil || len(seeded) != 1 || seeded[0].Current == nil {
		t.Fatalf("channels = %+v err = %v", seeded, err)
	}
	got := *seeded[0].Current
	if got.ID == first.ID || *seeded[0].CurrentSnapshotID != got.ID || got.ParentSnapshotID == nil || *got.ParentSnapshotID != first.ID {
		t.Fatalf("current = %+v", got)
	}
	if !reflect.DeepEqual(stateHashes(&got), map[string]map[string]string{"mgba": {"auto": hashOf(autoData)}}) || got.Digest == first.Digest {
		t.Fatalf("got = %+v", got)
	}
	old, err := f.Client.Snapshot(ctx, first.ID)
	if err != nil || old.Digest != first.Digest || len(old.States) != 0 {
		t.Fatalf("old = %+v err = %v", old, err)
	}
	body, err := f.Client.DownloadState(ctx, got.States["mgba"]["auto"])
	if d := readAll(t, body, err); d != string(autoData) {
		t.Fatalf("state = %q", d)
	}
	m := stateManifest(&got, map[string]map[string]string{"mgba": {"auto": hashOf(autoData)}})
	m.Core = "core"
	mustPush(t, f, m, romm.PushUnchanged)

	only := 50
	rf, other := 7, 8
	channelID := "seeded"
	f.Mutate(func() {
		f.Channels = append(f.Channels, romm.Channel{ID: channelID, RomFileID: &other, CurrentSnapshotID: &only, Current: &romm.Snapshot{ID: only, Digest: "before", ChannelID: &channelID}})
	})
	f.SeedStates(channelID, "mgba", map[string][]byte{"auto": autoData})
	kept, err := f.Client.Snapshot(ctx, only)
	if err != nil || kept.Digest != "before" || len(kept.States) != 0 {
		t.Fatalf("kept = %+v err = %v", kept, err)
	}

	f.Mutate(func() { f.Channels = append(f.Channels, romm.Channel{ID: "empty", RomFileID: &rf}) })
	f.SeedStates("empty", "mgba", map[string][]byte{"auto": autoData})
	chans, err := f.Client.Channels(ctx, "dev", []int{7})
	if err != nil || len(chans) != 1 || chans[0].Current == nil || chans[0].Current.Save != nil || len(chans[0].Current.States["mgba"]) != 1 {
		t.Fatalf("channels = %+v err = %v", chans, err)
	}
}

func TestFakePushRejectsWrongSaveBytes(t *testing.T) {
	f := New(t)
	_, err := f.Client.Push(context.Background(), "dev", saveManifest("c1", saveData, false), []romm.PushPart{bytesPart("save", "a.srm", slotData)})
	var se *romm.StatusError
	if !errors.As(err, &se) || se.Code != 422 {
		t.Fatalf("err = %v", err)
	}
	if len(f.Channels) != 0 || len(f.Saves) != 0 {
		t.Fatalf("channels = %+v saves = %v", f.Channels, f.Saves)
	}
}

func TestFakePushUnknownParentIsNotFound(t *testing.T) {
	f := New(t)
	first := seedBank(t, f)
	missing := 999
	named := stateManifest(first, nil)
	named.ParentSnapshotID = &missing
	mustPush(t, f, named, romm.PushParentNotFound)
	expected := stateManifest(nil, nil)
	expected.ExpectedCurrentID = &missing
	mustPush(t, f, expected, romm.PushParentNotFound)
	named.ParentSnapshotID = nil
	if res := mustPush(t, f, named, romm.PushUnchanged); res.Snapshot.ID != first.ID {
		t.Fatalf("res = %+v", res)
	}
}

func TestFakeReportRefusesUnclaimedForeignAndFinishedInstalls(t *testing.T) {
	f := New(t)
	ctx := context.Background()
	id := f.QueueInstall("d", 7, []int{70})
	status := func(err error) int {
		var se *romm.StatusError
		if !errors.As(err, &se) {
			return 0
		}
		return se.Code
	}

	if err := f.Client.ReportInstall(ctx, "d", id, romm.InstallDone, ""); status(err) != http.StatusConflict {
		t.Fatalf("unclaimed err = %v", err)
	}
	if _, err := f.Client.ClaimInstalls(ctx, "d"); err != nil {
		t.Fatal(err)
	}
	if err := f.Client.ReportInstall(ctx, "other", id, romm.InstallDone, ""); !romm.IsNotFound(err) {
		t.Fatalf("foreign err = %v", err)
	}
	if err := f.Client.ReportInstall(ctx, "d", id, romm.InstallDone, ""); err != nil {
		t.Fatal(err)
	}
	if err := f.Client.ReportInstall(ctx, "d", id, romm.InstallDone, ""); !romm.IsNotFound(err) {
		t.Fatalf("finished err = %v", err)
	}
	if got := f.Installs("d"); len(got) != 1 || got[0].Status != romm.InstallDone || len(f.Reports()) != 1 {
		t.Fatalf("installs = %+v reports = %+v", got, f.Reports())
	}
}
