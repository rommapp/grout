package romm

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

const snapshotJSON = `{"id":ID,"digest":"sha256:ab","kind":"KIND","parent_snapshot_id":null,"channel_id":"0b6f9c1e-2f0a-4c55-9d1f-3a6e1c2b4d5f","author_user_id":1,"device":{"id":"d1","name":"Pocket","client":"grout","is_own":true},"emulator":null,"rom_id":4,"rom_sha1":null,"save_target":null,"is_hardcore":false,"is_pinned":false,"pin_count":0,"is_public":false,"created_at":"2026-11-24T12:00:00Z","held_by":[],"save":{"id":3,"file_name":"Game [2026-11-24_12-00-00-000].srm","file_size_bytes":3,"content_hash":"900150983cd24fb0d6963f7d28e17f72","identity_hash":"900150983cd24fb0d6963f7d28e17f72","shape":"SINGLE","format":"native","emulator":null,"emulator_version":null,"core":null,"core_version":null,"download_path":"/api/saves/3/content?timestamp=1&name=Game.srm","screenshot":null},"states":{},"thumbnail":null}`

func snap(id int, kind string) string {
	return strings.NewReplacer("ID", strconv.Itoa(id), "KIND", kind).Replace(snapshotJSON)
}

func TestManifestAlwaysSendsExpectedAndNeverParentOrStates(t *testing.T) {
	m := Manifest{RomFileID: 7, ChannelID: "0b6f9c1e-2f0a-4c55-9d1f-3a6e1c2b4d5f", Label: "default",
		Save: &ManifestSave{Hash: "900150983cd24fb0d6963f7d28e17f72", Shape: ShapeSingle, Format: FormatNative}}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, want := range []string{`"expected_current_id":null`, `"rom_file_id":7`, `"label":"default"`,
		`"save":{"hash":"900150983cd24fb0d6963f7d28e17f72","shape":"SINGLE","format":"native"}`, `"is_hardcore":false`} {
		if !strings.Contains(s, want) {
			t.Fatalf("%s missing %s", s, want)
		}
	}
	for _, absent := range []string{"parent_snapshot_id", "states", "approve_hardcore_downgrade"} {
		if strings.Contains(s, absent) {
			t.Fatalf("%s has %s", s, absent)
		}
	}
	id := 42
	m.ExpectedCurrentID = &id
	b, _ = json.Marshal(m)
	if !strings.Contains(string(b), `"expected_current_id":42`) || strings.Contains(string(b), "parent_snapshot_id") {
		t.Fatal(string(b))
	}
}

func TestManifestSendsParentWhenNamed(t *testing.T) {
	parent := 9
	b, err := json.Marshal(Manifest{RomFileID: 7, ChannelID: "c", ParentSnapshotID: &parent})
	if err != nil {
		t.Fatal(err)
	}
	if s := string(b); !strings.Contains(s, `"expected_current_id":null`) || !strings.Contains(s, `"parent_snapshot_id":9`) {
		t.Fatal(s)
	}
}

func TestParsePushResponse(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		kind   PushKind
		check  func(t *testing.T, r PushResult)
	}{
		{"written", 201, snap(12, "channel"), PushWritten, func(t *testing.T, r PushResult) {
			if r.Snapshot == nil || r.Snapshot.ID != 12 || r.Snapshot.Save == nil || r.Snapshot.Save.Shape != ShapeSingle {
				t.Fatalf("%+v", r.Snapshot)
			}
		}},
		{"unchanged", 200, snap(9, "channel"), PushUnchanged, func(t *testing.T, r PushResult) {
			if r.Snapshot == nil || r.Snapshot.ID != 9 {
				t.Fatalf("%+v", r.Snapshot)
			}
		}},
		{"missing", 400, `{"missing":["save"]}`, PushMissing, func(t *testing.T, r PushResult) {
			if len(r.Missing) != 1 || r.Missing[0] != "save" {
				t.Fatalf("%v", r.Missing)
			}
		}},
		{"parent not found", 404, `{"detail":"Parent snapshot not found"}`, PushParentNotFound, nil},
		{"moved from older", 409, `{"current":` + snap(9, "channel") + `,"branch":` + snap(13, "branch") + `,"reason":"moved_from_older"}`, PushMoved, func(t *testing.T, r PushResult) {
			if r.Current == nil || r.Current.ID != 9 || r.Snapshot == nil || r.Snapshot.ID != 13 || r.Reason != ReasonMovedFromOlder {
				t.Fatalf("%+v", r)
			}
		}},
		{"moved onto empty", 409, `{"current":null,"branch":` + snap(13, "branch") + `,"reason":"moved"}`, PushMoved, func(t *testing.T, r PushResult) {
			if r.Current != nil || r.Reason != ReasonMoved {
				t.Fatalf("%+v", r)
			}
		}},
		{"hardcore downgrade", 409, `{"hardcore_downgrade":true}`, PushHardcoreDowngrade, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := ParsePushResponse(c.status, []byte(c.body))
			if err != nil {
				t.Fatal(err)
			}
			if r.Kind != c.kind {
				t.Fatalf("kind = %s", r.Kind)
			}
			if c.check != nil {
				c.check(t, r)
			}
		})
	}
}

func TestParsePushUnknownIsStatusError(t *testing.T) {
	cases := []struct {
		status int
		body   string
	}{
		{409, `{"detail":"x"}`},
		{409, `{"hardcore_downgrade":false}`},
		{409, `{"current":null,"branch":` + snap(13, "branch") + `,"reason":"sideways"}`},
		{400, `{"detail":"bad"}`},
		{400, `{"missing":[]}`},
		{404, `{"detail":"ROM file not found"}`},
		{422, `{"save":"nope"}`},
		{500, ``},
	}
	for _, c := range cases {
		_, err := ParsePushResponse(c.status, []byte(c.body))
		var se *StatusError
		if !errors.As(err, &se) || se.Code != c.status {
			t.Fatalf("%d %s: err = %v", c.status, c.body, err)
		}
	}
}

func TestChannelDecodes(t *testing.T) {
	body := `{"id":"0b6f9c1e-2f0a-4c55-9d1f-3a6e1c2b4d5f","label":"default","is_public":false,"is_hardcore":true,"is_own":true,"owner_username":"me","current_snapshot_id":12,"rom_id":4,"rom_file_id":31,"created_at":"2026-11-20T10:00:00Z","updated_at":"2026-11-24T12:00:00Z","current":` + snap(12, "channel") + `,"snapshot_count":3}`
	var c Channel
	if err := json.Unmarshal([]byte(body), &c); err != nil {
		t.Fatal(err)
	}
	if c.ID != "0b6f9c1e-2f0a-4c55-9d1f-3a6e1c2b4d5f" || c.Label != "default" || !c.IsHardcore || !c.IsOwn ||
		c.RomFileID == nil || *c.RomFileID != 31 || c.CurrentSnapshotID == nil || *c.CurrentSnapshotID != 12 {
		t.Fatalf("%+v", c)
	}
	if c.Current == nil || c.Current.Save == nil {
		t.Fatal("no current save")
	}
	s := c.Current.Save
	if s.ContentHash != "900150983cd24fb0d6963f7d28e17f72" || s.IdentityHash != "900150983cd24fb0d6963f7d28e17f72" ||
		s.Shape != ShapeSingle || s.Format != FormatNative || s.DownloadPath == "" {
		t.Fatalf("%+v", s)
	}
	if c.Current.Device == nil || c.Current.Device.Name == nil || *c.Current.Device.Name != "Pocket" {
		t.Fatalf("%+v", c.Current.Device)
	}
}

func TestEnumListsAreComplete(t *testing.T) {
	if len(SaveShapes()) != 3 || len(SaveFormats()) != 2 || len(SnapshotKinds()) != 3 || len(ConflictReasons()) != 2 || len(PushKinds()) != 6 {
		t.Fatal("enum list sizes")
	}
}

func TestSnapshotsQuery(t *testing.T) {
	var got url.Values
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.Query()
		w.Write([]byte("[" + snap(5, "channel") + "]"))
	}))
	defer srv.Close()
	c := New(Options{BaseURL: srv.URL})
	out, err := c.Snapshots(context.Background(), "c1", 20, 0)
	if err != nil || len(out) != 1 || out[0].ID != 5 {
		t.Fatalf("%+v %v", out, err)
	}
	if got.Get("channel_id") != "c1" || got.Get("limit") != "20" || got.Has("cursor") || got.Has("device_id") {
		t.Fatalf("%v", got)
	}
	if _, err := c.Snapshots(context.Background(), "c1", 20, 41); err != nil {
		t.Fatal(err)
	}
	if got.Get("cursor") != "41" {
		t.Fatalf("%v", got)
	}
}

func TestSnapshotDecodesTimelineFields(t *testing.T) {
	body := strings.NewReplacer(
		`"held_by":[]`, `"held_by":[{"device":{"id":"d2","name":"Deck","client":"grout","is_own":false},"synced_at":"2026-11-25T08:30:00Z"}]`,
		`"emulator_version":null`, `"emulator_version":"1.2.3"`,
		`"core_version":null`, `"core_version":"4.5"`,
		`"screenshot":null`, `"screenshot":{"id":9,"download_path":"/api/screenshots/9/content"}`,
		`"thumbnail":null`, `"thumbnail":{"id":10,"download_path":"/api/screenshots/10/content"}`,
	).Replace(snap(7, "channel"))
	var s Snapshot
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	if len(s.HeldBy) != 1 || s.HeldBy[0].Device.Name == nil || *s.HeldBy[0].Device.Name != "Deck" ||
		s.HeldBy[0].SyncedAt.Format("2006-01-02T15:04:05Z") != "2026-11-25T08:30:00Z" {
		t.Fatalf("%+v", s.HeldBy)
	}
	if s.Save == nil || s.Save.EmulatorVersion != "1.2.3" || s.Save.CoreVersion != "4.5" ||
		s.Save.Screenshot == nil || s.Save.Screenshot.ID != 9 || s.Save.Screenshot.DownloadPath != "/api/screenshots/9/content" {
		t.Fatalf("%+v", s.Save)
	}
	if s.Thumbnail == nil || s.Thumbnail.ID != 10 || s.Thumbnail.DownloadPath != "/api/screenshots/10/content" {
		t.Fatalf("%+v", s.Thumbnail)
	}
}

func TestChannelDecodesSnapshotCount(t *testing.T) {
	var c Channel
	if err := json.Unmarshal([]byte(`{"id":"c1","label":"default","snapshot_count":17}`), &c); err != nil {
		t.Fatal(err)
	}
	if c.SnapshotCount != 17 {
		t.Fatalf("%+v", c)
	}
}

func TestManifestSaveCopyOf(t *testing.T) {
	b, err := json.Marshal(Manifest{RomFileID: 435, ChannelID: "c", Label: "default", Save: &ManifestSave{CopyOf: 414}})
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"save":{"copy_of":414}`) || strings.Contains(s, `"hash"`) {
		t.Fatalf("got %s", s)
	}
}

func TestManifestSaveUnchanged(t *testing.T) {
	b, err := json.Marshal(Manifest{RomFileID: 1, ChannelID: "c", Save: &ManifestSave{Hash: "h", Shape: ShapeSingle, Format: FormatNative}})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"rom_file_id":1,"channel_id":"c","expected_current_id":null,"save":{"hash":"h","shape":"SINGLE","format":"native"},"is_hardcore":false}`
	if string(b) != want {
		t.Fatalf("got %s", b)
	}
}

func TestManifestSaveRoundTrip(t *testing.T) {
	for _, in := range []ManifestSave{{CopyOf: 414}, {Hash: "h", Shape: ShapeSingle, Format: FormatNative}} {
		b, err := json.Marshal(Manifest{Save: &in})
		if err != nil {
			t.Fatal(err)
		}
		var out Manifest
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		if out.Save == nil || *out.Save != in {
			t.Fatalf("got %+v from %s", out.Save, b)
		}
	}
}

func TestSnapshotDecodesStates(t *testing.T) {
	body := strings.Replace(snap(7, "channel"), `"states":{}`, `"states":{"mgba":{"auto":{"id":20,"file_name":"g.state.auto","file_size_bytes":8,"content_hash":"aa","emulator_version":null,"core_version":null,"download_path":"/api/states/20/content","screenshot":null},"3":{"id":21,"file_name":"g.state3","file_size_bytes":9,"content_hash":"bb","emulator_version":"1.2","core_version":"0.10","download_path":"/api/states/21/content","screenshot":{"id":9,"download_path":"/api/screenshots/9/content"}}}}`, 1)
	var s Snapshot
	if err := json.Unmarshal([]byte(body), &s); err != nil {
		t.Fatal(err)
	}
	st := s.States["mgba"]["3"]
	if st.ContentHash != "bb" || st.DownloadPath != "/api/states/21/content" {
		t.Fatalf("%+v", st)
	}
	if st.ID != 21 || st.FileName != "g.state3" || st.FileSizeBytes != 9 || st.EmulatorVersion != "1.2" || st.CoreVersion != "0.10" ||
		st.Screenshot == nil || st.Screenshot.ID != 9 {
		t.Fatalf("%+v", st)
	}
	if s.States["mgba"]["auto"].Screenshot != nil {
		t.Fatalf("%+v", s.States["mgba"]["auto"])
	}
}

func TestManifestOmitsStatesWhenEmpty(t *testing.T) {
	for _, states := range []map[string]map[string]string{nil, {}} {
		b, err := json.Marshal(Manifest{States: states})
		if err != nil {
			t.Fatal(err)
		}
		for _, absent := range []string{"states", "emulator_version", "core_version"} {
			if strings.Contains(string(b), absent) {
				t.Fatalf("%s has %s", b, absent)
			}
		}
	}
}

func TestManifestSendsStatesAndOmitsAbsentSave(t *testing.T) {
	b, err := json.Marshal(Manifest{States: map[string]map[string]string{"mgba": {"auto": "hh"}}, EmulatorVersion: "1.2", CoreVersion: "0.10"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"states":{"mgba":{"auto":"hh"}}`, `"emulator_version":"1.2"`, `"core_version":"0.10"`} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("%s missing %s", b, want)
		}
	}
	if strings.Contains(string(b), `"save"`) {
		t.Fatalf("%s names the save", b)
	}
}
