package romm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChannelsQuery(t *testing.T) {
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.Write([]byte(`[{"id":"c1","current":{"id":1,"save":{"content_hash":"abc"}}},{"id":"c2"}]`))
	}))
	defer srv.Close()
	chs, err := New(Options{BaseURL: srv.URL}).Channels(context.Background(), "dev", []int{7, 9})
	if err != nil {
		t.Fatal(err)
	}
	q := got.URL.Query()
	if got.URL.Path != "/api/channels" || strings.Join(q["rom_file_id"], ",") != "7,9" || q.Get("device_id") != "dev" {
		t.Fatalf("url=%s", got.URL)
	}
	if len(chs) != 2 || chs[0].Current.Save.ContentHash != "abc" {
		t.Fatalf("chs=%+v", chs)
	}
}

func TestPushManifestOnly(t *testing.T) {
	var got map[string]any
	var hasSave bool
	var devQ string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		devQ = r.URL.Query().Get("device_id")
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		json.Unmarshal([]byte(r.FormValue("manifest")), &got)
		_, hasSave = r.MultipartForm.File["save"]
		w.WriteHeader(201)
		w.Write([]byte(`{"id":3,"kind":"channel"}`))
	}))
	defer srv.Close()
	m := Manifest{RomFileID: 7, ChannelID: "c1", Label: "default", ExpectedCurrentID: nil, Save: &ManifestSave{Hash: "h", Shape: ShapeSingle, Format: FormatNeutral}, IsHardcore: true}
	res, err := New(Options{BaseURL: srv.URL}).Push(context.Background(), "dev", m, nil)
	if err != nil || res.Kind != PushWritten || res.Snapshot == nil || res.Snapshot.ID != 3 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if v, ok := got["expected_current_id"]; !ok || v != nil {
		t.Fatalf("expected_current_id=%v ok=%v", v, ok)
	}
	if got["is_hardcore"] != true {
		t.Fatalf("is_hardcore=%v", got["is_hardcore"])
	}
	if _, ok := got["parent_snapshot_id"]; ok {
		t.Fatal("parent_snapshot_id present")
	}
	if _, ok := got["states"]; ok {
		t.Fatal("states present")
	}
	if hasSave || devQ != "dev" {
		t.Fatalf("hasSave=%v dev=%q", hasSave, devQ)
	}
}

func TestPushSendsSavePart(t *testing.T) {
	var name string
	var data []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Error(err)
			return
		}
		fhs := r.MultipartForm.File["save"]
		if len(fhs) != 1 {
			t.Errorf("parts=%d", len(fhs))
			return
		}
		name = fhs[0].Filename
		f, _ := fhs[0].Open()
		data, _ = io.ReadAll(f)
		f.Close()
		w.WriteHeader(201)
		w.Write([]byte(`{"id":4}`))
	}))
	defer srv.Close()
	part := PushPart{Name: "save", FileName: "save.sram", Open: func() (io.ReadCloser, error) {
		return io.NopCloser(bytes.NewReader([]byte("SAVEDATA"))), nil
	}}
	res, err := New(Options{BaseURL: srv.URL}).Push(context.Background(), "dev", Manifest{RomFileID: 1, ChannelID: "c"}, []PushPart{part})
	if err != nil || res.Kind != PushWritten {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if name != "save.sram" || string(data) != "SAVEDATA" {
		t.Fatalf("name=%q data=%q", name, data)
	}
}

func TestPushConflictOverFourKiB(t *testing.T) {
	pad := strings.Repeat("x", 5000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		w.Write([]byte(`{"pad":"` + pad + `","current":{"id":1},"branch":{"id":2},"reason":"moved"}`))
	}))
	defer srv.Close()
	res, err := New(Options{BaseURL: srv.URL}).Push(context.Background(), "dev", Manifest{}, nil)
	if err != nil || res.Kind != PushMoved || res.Snapshot.ID != 2 || res.Current.ID != 1 {
		t.Fatalf("res=%+v err=%v", res, err)
	}
}

func TestPushUnauthorized(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		w.Write([]byte("nope"))
	}))
	defer srv.Close()
	_, err := New(Options{BaseURL: srv.URL}).Push(context.Background(), "dev", Manifest{}, nil)
	if !IsUnauthorized(err) {
		t.Fatalf("err=%v", err)
	}
}

func TestHoldQuery(t *testing.T) {
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.Write([]byte(`{"id":42,"digest":"d"}`))
	}))
	defer srv.Close()
	s, err := New(Options{BaseURL: srv.URL}).Hold(context.Background(), "dev", 42)
	if err != nil || s.ID != 42 {
		t.Fatalf("s=%+v err=%v", s, err)
	}
	q := got.URL.Query()
	if got.URL.Path != "/api/snapshots/42" || q.Get("hold") != "true" || q.Get("device_id") != "dev" {
		t.Fatalf("url=%s", got.URL)
	}
}

func TestDownloadSaveUsesDownloadPath(t *testing.T) {
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.Write([]byte("bytes"))
	}))
	defer srv.Close()
	c := New(Options{BaseURL: srv.URL, AuthHeader: "Bearer t"})
	body, err := c.DownloadSave(context.Background(), SnapshotSave{DownloadPath: "/api/saves/5/content?timestamp=2026-11-01T00%3A00%3A00&name=a%20b.srm"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(body)
	body.Close()
	q := got.URL.Query()
	if string(b) != "bytes" || got.URL.Path != "/api/saves/5/content" || q.Get("name") != "a b.srm" || q.Get("timestamp") != "2026-11-01T00:00:00" {
		t.Fatalf("url=%s body=%q", got.URL, b)
	}
	if got.Header.Get("Authorization") != "Bearer t" || q.Has("device_id") {
		t.Fatalf("auth=%q q=%v", got.Header.Get("Authorization"), q)
	}
}

func TestPushWritesNamedParts(t *testing.T) {
	var names []string
	bodies := map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mr, err := r.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(p)
			names = append(names, p.FormName())
			bodies[p.FormName()] = p.FileName() + "|" + string(data)
		}
		w.WriteHeader(201)
		w.Write([]byte(`{"id":5}`))
	}))
	defer srv.Close()
	part := func(name, file, data string) PushPart {
		return PushPart{Name: name, FileName: file, Open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(data)), nil
		}}
	}
	res, err := New(Options{BaseURL: srv.URL}).Push(context.Background(), "dev", Manifest{}, []PushPart{
		part(StatePartName("mgba", "auto"), "game.state", "STATE"),
		part(ScreenshotPartName("mgba", "auto"), "game.png", "PNG"),
	})
	if err != nil || res.Kind != PushWritten {
		t.Fatalf("res=%+v err=%v", res, err)
	}
	if got := strings.Join(names, ","); got != "manifest,state:mgba:auto,state:mgba:auto:screenshot" {
		t.Fatalf("names=%s", got)
	}
	if bodies["state:mgba:auto"] != "game.state|STATE" || bodies["state:mgba:auto:screenshot"] != "game.png|PNG" {
		t.Fatalf("bodies=%v", bodies)
	}
}

func TestSnapshotGetSendsNoDeviceID(t *testing.T) {
	var got http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = *r
		w.Write([]byte(`{"id":42,"digest":"d"}`))
	}))
	defer srv.Close()
	s, err := New(Options{BaseURL: srv.URL}).Snapshot(context.Background(), 42)
	if err != nil || s.ID != 42 {
		t.Fatalf("s=%+v err=%v", s, err)
	}
	if got.Method != http.MethodGet || got.URL.Path != "/api/snapshots/42" || got.URL.RawQuery != "" {
		t.Fatalf("%s %s", got.Method, got.URL)
	}
}

func TestDownloadStateAndScreenshotUseDownloadPath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.RequestURI())
		w.Write([]byte("bytes"))
	}))
	defer srv.Close()
	c := New(Options{BaseURL: srv.URL})
	for _, open := range []func() (*Body, error){
		func() (*Body, error) {
			return c.DownloadState(context.Background(), SnapshotState{DownloadPath: "/api/states/5/content?timestamp=1"})
		},
		func() (*Body, error) {
			return c.DownloadScreenshot(context.Background(), ScreenshotRef{DownloadPath: "/api/screenshots/9/content?timestamp=2"})
		},
	} {
		body, err := open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(body)
		body.Close()
		if string(b) != "bytes" {
			t.Fatalf("body=%q", b)
		}
	}
	if got := strings.Join(paths, " "); got != "/api/states/5/content?timestamp=1 /api/screenshots/9/content?timestamp=2" {
		t.Fatalf("paths=%s", got)
	}
}

func TestOnResponseCalledForSuccessfulPushOnly(t *testing.T) {
	status := http.StatusCreated
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(status)
		w.Write([]byte(`{"id":3}`))
	}))
	defer srv.Close()
	calls := 0
	c := New(Options{BaseURL: srv.URL, OnResponse: func() { calls++ }})

	if _, err := c.Push(context.Background(), "dev", Manifest{}, nil); err != nil || calls != 1 {
		t.Fatalf("calls = %d err = %v", calls, err)
	}
	status = http.StatusInternalServerError
	if _, err := c.Push(context.Background(), "dev", Manifest{}, nil); err == nil || calls != 1 {
		t.Fatalf("calls = %d err = %v", calls, err)
	}
}
