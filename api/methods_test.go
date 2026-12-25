package api

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rommapp/grout/core/auth"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/test/fakeromm"
)

var tableMethods = []string{
	"status",
	"settings.get",
	"settings.set_host",
	"settings.set_directory_mapping",
	"library.refresh",
	"library.scan",
	"library.platforms",
	"library.games",
	"library.filter_values",
	"library.dims",
	"library.collections",
	"library.collection_platforms",
	"library.game_state",
	"auth.pair_start",
	"auth.pair_wait",
	"auth.exchange_code",
	"auth.logout",
	"device.register",
	"settings.update",
	"fetch.game",
	"fetch.art",
	"fetch.bios",
	"library.bios",
	"library.game_files",
	"gamelist.refresh",
	"exit_actions.list",
	"exit_actions.run",
	"sync.run",
	"sync.legacy",
	"sync.resolve",
	"sync.choose_channel",
	"sync.channels",
	"sync.history",
	"sync.history_run",
	"sync.conflicts",
	"sync.timeline",
	"installs.watch",
	"installs.check",
	"installs.activity",
}

var pairWaitKeys = []string{"outcome", "username", "device_id", "token_expires_at"}

func checkLoggedOutSettings(t *testing.T, raw json.RawMessage) {
	t.Helper()
	wantKeys(t, "settings", raw, settingsKeys...)
	if !strings.Contains(string(raw), `"has_token":false`) {
		t.Fatalf("settings = %s", raw)
	}
}

func approvedReply(token string) fakeromm.TokenReply {
	return fakeromm.TokenReply{Token: romm.DeviceToken{
		AccessToken: token,
		DeviceID:    "dev-9",
		Scopes:      romm.Scopes,
		ExpiresAt:   "2027-01-01T00:00:00Z",
	}}
}

func exchangeToken() romm.ClientToken {
	return romm.ClientToken{
		ID:        4,
		Name:      "living room",
		Scopes:    romm.Scopes,
		ExpiresAt: "2027-02-01T00:00:00Z",
		DeviceID:  "dev-3",
		RawToken:  "raw-1",
	}
}

func instantOptions(t *testing.T, dataDir string) OpenOptions {
	t.Helper()
	o := testOpenOptions(t, dataDir)
	o.timing = auth.Timing{Sleep: func(ctx context.Context, d time.Duration) error { return ctx.Err() }}
	return o
}

func hostServer(t *testing.T, srv *fakeromm.Server, o OpenOptions) *Server {
	t.Helper()
	if err := config.Save(o.DataDir, &config.Config{}); err != nil {
		t.Fatal(err)
	}
	s, err := Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	mustOK(t, s, "settings.set_host", fmt.Sprintf(`{"root_uri":%q}`, srv.URL()))
	return s
}

func fixtureServer(t *testing.T) *fakeromm.Server {
	t.Helper()
	srv := fakeromm.New(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	srv.Platforms = []romm.Platform{
		{ID: 1, Slug: "gba", FSSlug: "gba", Name: "Game Boy Advance", RomCount: 2, UpdatedAt: base},
		{ID: 2, Slug: "snes", FSSlug: "snes", Name: "Super Nintendo", RomCount: 1, UpdatedAt: base},
	}
	srv.Roms = append(fakeromm.Roms(1, 1, 2, base), fakeromm.Roms(2, 3, 1, base)...)
	srv.Collections[romm.CollectionRegular] = []fakeromm.Collection{{ID: "7", Name: "Favorites", RomIDs: []int{1, 3}, UpdatedAt: base}}
	return srv
}

func connectedServer(t *testing.T, srv *fakeromm.Server) *Server {
	t.Helper()
	return connectedServerWith(t, srv, "testfw")
}

func connectedServerWith(t *testing.T, srv *fakeromm.Server, firmwareID string) *Server {
	t.Helper()
	dir := t.TempDir()
	if err := config.Save(dir, &config.Config{ShowRegularCollections: true}); err != nil {
		t.Fatal(err)
	}
	o := instantOptions(t, dir)
	o.Firmware.ID = firmwareID
	s, err := Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	mustOK(t, s, "settings.set_host", fmt.Sprintf(`{"root_uri":%q,"token":"secret-token"}`, srv.URL()))
	mustOK(t, s, "settings.set_directory_mapping", `{"fs_slug":"gba","slug":"gba","enabled":true}`)
	mustOK(t, s, "settings.set_directory_mapping", `{"fs_slug":"snes","slug":"snes","enabled":true}`)
	return s
}

func keysOf(t *testing.T, raw json.RawMessage) []string {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decoding object %s: %v", raw, err)
	}
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func field(t *testing.T, raw json.RawMessage, name string) json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decoding object %s: %v", raw, err)
	}
	v, ok := m[name]
	if !ok {
		t.Fatalf("%s has no %q", raw, name)
	}
	return v
}

func items(t *testing.T, raw json.RawMessage) []json.RawMessage {
	t.Helper()
	var out []json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("decoding array %s: %v", raw, err)
	}
	return out
}

func wantKeys(t *testing.T, what string, raw json.RawMessage, want ...string) {
	t.Helper()
	want = slices.Clone(want)
	sort.Strings(want)
	if got := keysOf(t, raw); !reflect.DeepEqual(got, want) {
		t.Fatalf("%s keys = %v, want %v", what, got, want)
	}
}

func wantEachKeys(t *testing.T, what string, raw json.RawMessage, n int, want ...string) {
	t.Helper()
	list := items(t, raw)
	if len(list) != n {
		t.Fatalf("%s = %s, want %d items", what, raw, n)
	}
	for _, it := range list {
		wantKeys(t, what, it, want...)
	}
}

var settingsKeys = []string{
	"hosts", "directory_mappings", "show_regular_collections", "show_smart_collections",
	"show_virtual_collections", "downloaded_games", "api_timeout", "download_timeout", "log_level", "platform_order",
	"download_art", "unzip_downloads", "art_kind", "download_art_screenshot_preview", "download_splash_art", "additional_downloads", "gamelist_omits_region",
	"save_backup_limit",
}

var hostKeys = []string{"display_name", "root_uri", "port", "username", "has_token", "token_name", "token_expires_at", "device_id", "device_name", "insecure_skip_verify"}

var platformKeys = []string{"id", "slug", "fs_slug", "name", "rom_count", "enabled", "proposed", "rom_dirs"}

var refreshKeys = []string{"platforms", "games", "collections", "deleted", "failed_platforms", "collection_errors", "purge_error"}

var scanKeys = []string{"files", "matched", "platforms", "skipped_folders"}

func checkSettings(t *testing.T, raw json.RawMessage) {
	t.Helper()
	wantKeys(t, "settings", raw, settingsKeys...)
	wantEachKeys(t, "host", field(t, raw, "hosts"), 1, hostKeys...)
	maps := field(t, raw, "directory_mappings")
	for _, slug := range keysOf(t, maps) {
		wantKeys(t, "mapping", field(t, maps, slug), "slug", "relative_path")
	}
	var timeout int
	if err := json.Unmarshal(field(t, raw, "api_timeout"), &timeout); err != nil || timeout != 30 {
		t.Fatalf("api_timeout = %s", field(t, raw, "api_timeout"))
	}
}

func TestEveryMethodRoundTrip(t *testing.T) {
	if got := Methods(); !reflect.DeepEqual(got, tableMethods) {
		t.Fatalf("methods = %v", got)
	}
	srv := biosServer(t)
	srv.SetTokenReplies(approvedReply("tok-1"))
	srv.AddExchangeCode("ABCD2345", exchangeToken())
	s := connectedServer(t, srv)

	cases := map[string]struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{
		"status": {"", func(t *testing.T, raw json.RawMessage) {
			wantKeys(t, "status", raw, "config_source", "host", "server_version", "snapshots")
		}},
		"settings.get":      {"", checkSettings},
		"settings.set_host": {fmt.Sprintf(`{"display_name":"Home","root_uri":%q,"port":0,"username":"me","token":"secret-token","insecure_skip_verify":false}`, srv.URL()), checkSettings},
		"settings.set_directory_mapping": {`{"fs_slug":"gba","slug":"gba","relative_path":"","enabled":true}`, func(t *testing.T, raw json.RawMessage) {
			checkSettings(t, raw)
			wantKeys(t, "directory_mappings", field(t, raw, "directory_mappings"), "gba", "snes")
		}},
		"library.refresh": {`{"full":true,"scan":true}`, func(t *testing.T, raw json.RawMessage) {
			wantKeys(t, "refresh result", raw, "refresh", "scan")
			wantKeys(t, "refresh", field(t, raw, "refresh"), refreshKeys...)
			wantKeys(t, "scan", field(t, raw, "scan"), scanKeys...)
		}},
		"library.scan": {"", func(t *testing.T, raw json.RawMessage) {
			wantKeys(t, "scan", raw, scanKeys...)
		}},
		"library.platforms": {`{"all":true}`, func(t *testing.T, raw json.RawMessage) {
			wantEachKeys(t, "platform", raw, 2, platformKeys...)
		}},
		"library.games": {`{"platform_id":0,"collection":null,"search":"","filters":{},"hide_downloaded":false,"offset":0,"limit":0}`, func(t *testing.T, raw json.RawMessage) {
			wantKeys(t, "games result", raw, "total", "games")
			wantEachKeys(t, "game", field(t, raw, "games"), 3, "id", "platform_id", "name", "kind", "state")
			for _, g := range items(t, field(t, raw, "games")) {
				if st := string(field(t, g, "state")); st != `"not_downloaded"` {
					t.Fatalf("state = %s", st)
				}
				if k := string(field(t, g, "kind")); k != `"single"` {
					t.Fatalf("kind = %s", k)
				}
			}
		}},
		"library.filter_values": {`{"query":{"platform_id":1},"dim":"genre"}`, func(t *testing.T, raw json.RawMessage) {
			items(t, raw)
		}},
		"library.dims": {"", func(t *testing.T, raw json.RawMessage) {
			var dims []string
			if err := json.Unmarshal(raw, &dims); err != nil || len(dims) != len(library.Dims()) || dims[0] != "genre" {
				t.Fatalf("dims = %s", raw)
			}
		}},
		"library.collections": {"", func(t *testing.T, raw json.RawMessage) {
			wantEachKeys(t, "collection", raw, 1, "kind", "remote_id", "name", "games")
			c := items(t, raw)[0]
			if string(field(t, c, "kind")) != `"regular"` || string(field(t, c, "remote_id")) != `"7"` || string(field(t, c, "games")) != "2" {
				t.Fatalf("collection = %s", c)
			}
		}},
		"library.collection_platforms": {`{"kind":"regular","remote_id":"7"}`, func(t *testing.T, raw json.RawMessage) {
			wantEachKeys(t, "platform", raw, 2, platformKeys...)
		}},
		"library.game_state": {`{"game_id":1}`, func(t *testing.T, raw json.RawMessage) {
			wantKeys(t, "game_state", raw, "state")
			if st := string(field(t, raw, "state")); st != `"not_downloaded"` {
				t.Fatalf("state = %s", st)
			}
		}},
	}
	cases["auth.pair_start"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"device_name":"slot"}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "pair start", raw, "user_code", "verification_url", "expires_at")
	}}
	cases["auth.pair_wait"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "pair wait", raw, pairWaitKeys...)
	}}
	cases["auth.exchange_code"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"code":"ABCD2345"}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "exchange", raw, "username", "device_id", "token_expires_at", "scopes")
	}}
	cases["device.register"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"name":"slot"}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "device", raw, "device_id", "name")
	}}
	cases["settings.update"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"show_regular_collections":true,"show_smart_collections":false,"show_virtual_collections":false,"downloaded_games":"mark","api_timeout":30,"download_timeout":600,"log_level":"INFO","platform_order":["gba"]}`, checkSettings}
	cases["fetch.game"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "fetch.game", raw, "game_id", "file_id", "rom_dir", "launch_path", "placed", "art", "gamelist")
	}}
	cases["fetch.art"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "fetch.art", raw, "written", "failed", "gamelist")
	}}
	cases["fetch.bios"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"platform_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "fetch.bios", raw, "files")
	}}
	cases["library.bios"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"platform_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantEachKeys(t, "bios file", raw, 1, "firmware_id", "file_name", "paths", "check", "is_verified", "present")
	}}
	cases["library.game_files"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantEachKeys(t, "game file", raw, 1, "id", "file_name", "size_bytes", "category", "on_card")
	}}
	cases["gamelist.refresh"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "gamelist.refresh", raw, "games", "written", "failed")
	}}
	cases["exit_actions.list"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "exit_actions.list", raw, "actions")
	}}
	cases["exit_actions.run"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "exit_actions.run", raw, "ran", "failed")
	}}
	cases["sync.run"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1,"dry_run":true}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "sync.run", raw, "phase", "dry_run", "run_id", "lines")
	}}
	cases["sync.legacy"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "sync.legacy", raw, "games")
	}}
	cases["sync.resolve"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1,"choice":"keep_local","dry_run":true}`, nil}
	cases["sync.choose_channel"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1,"channel_id":"nope"}`, nil}
	cases["sync.channels"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "sync.channels", raw, "channels")
	}}
	cases["sync.history"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		if string(raw) != "[]" {
			t.Fatalf("sync.history = %s", raw)
		}
	}}
	cases["sync.history_run"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"id":"nope"}`, nil}
	cases["sync.conflicts"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", func(t *testing.T, raw json.RawMessage) {
		if string(raw) != "[]" {
			t.Fatalf("sync.conflicts = %s", raw)
		}
	}}
	cases["sync.timeline"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"game_id":1,"rom_path":"/x.gba"}`, nil}
	cases["installs.watch"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"mode":"push"}`, nil}
	cases["installs.check"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"mode":"live"}`, nil}
	cases["installs.activity"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{`{"kind":"input"}`, func(t *testing.T, raw json.RawMessage) {
		wantKeys(t, "activity", raw)
	}}
	cases["auth.logout"] = struct {
		args  string
		check func(t *testing.T, raw json.RawMessage)
	}{"", checkLoggedOutSettings}
	if len(cases) != len(tableMethods) {
		t.Fatalf("cases = %d", len(cases))
	}
	order := slices.Clone(tableMethods)
	order = slices.DeleteFunc(order, func(m string) bool { return m == "auth.logout" })
	order = append(order, "auth.logout")
	for _, m := range order {
		c, ok := cases[m]
		if !ok {
			t.Fatalf("no case for %s", m)
		}
		t.Run(m, func(t *testing.T) {
			if c.check == nil {
				wantError(t, call(t, s, m, c.args), CodeBadRequest)
				return
			}
			c.check(t, mustOK(t, s, m, c.args))
		})
	}
}

func TestSettingsNeverReturnsToken(t *testing.T) {
	srv := fixtureServer(t)
	s := connectedServer(t, srv)
	raw := callRaw(t, s, "settings.get", nil, nil)
	if !strings.Contains(string(raw), `"has_token":true`) {
		t.Fatalf("settings = %s", raw)
	}
	if strings.Contains(string(raw), `"token"`) || strings.Contains(string(raw), "secret-token") {
		t.Fatalf("settings leaks token: %s", raw)
	}
}

func TestGamesPaging(t *testing.T) {
	srv := fixtureServer(t)
	s := connectedServer(t, srv)
	mustOK(t, s, "library.refresh", "")
	raw := mustOK(t, s, "library.games", `{"offset":1,"limit":1}`)
	if string(field(t, raw, "total")) != "3" {
		t.Fatalf("total = %s", field(t, raw, "total"))
	}
	games := items(t, field(t, raw, "games"))
	if len(games) != 1 || string(field(t, games[0], "id")) != "2" {
		t.Fatalf("games = %s", field(t, raw, "games"))
	}
	raw = mustOK(t, s, "library.games", `{"offset":5,"limit":1}`)
	if string(field(t, raw, "games")) != "[]" || string(field(t, raw, "total")) != "3" {
		t.Fatalf("past end = %s", raw)
	}
	wantError(t, call(t, s, "library.games", `{"offset":-1}`), CodeBadRequest)
}

func TestPartialRefreshCarriesResultAndError(t *testing.T) {
	srv := fixtureServer(t)
	s := connectedServer(t, srv)
	srv.SetFailAfter(2, 1)
	r := call(t, s, "library.refresh", "")
	if !r.OK {
		t.Fatalf("refresh = %+v", r.Error)
	}
	if got := string(field(t, field(t, r.Result, "refresh"), "failed_platforms")); got != `["snes"]` {
		t.Fatalf("failed_platforms = %s", got)
	}

	failing := fixtureServer(t)
	failing.FailPath("/api/platforms")
	s2 := connectedServer(t, failing)
	raw := callRaw(t, s2, "library.refresh", nil, nil)
	r = decode(t, raw)
	wantError(t, r, CodeServerUnreachable)
	if len(r.Result) == 0 {
		t.Fatalf("no result: %s", raw)
	}
	wantKeys(t, "refresh", field(t, r.Result, "refresh"), refreshKeys...)
}

func noResult(t *testing.T, raw []byte, code Code) {
	t.Helper()
	wantError(t, decode(t, raw), code)
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		t.Fatal(err)
	}
	if _, has := keys["result"]; has {
		t.Fatalf("early failure has result: %s", raw)
	}
}

func TestEarlyRefreshFailureHasNoResult(t *testing.T) {
	noResult(t, callRaw(t, openServer(t, t.TempDir()), "library.refresh", nil, nil), CodeNotConfigured)
	noResult(t, callRaw(t, openServer(t, t.TempDir()), "library.refresh", []byte(`{"bogus":1}`), nil), CodeBadRequest)

	down := fixtureServer(t)
	s := connectedServer(t, down)
	down.FailPath("/api/heartbeat")
	noResult(t, callRaw(t, s, "library.refresh", nil, nil), CodeServerUnreachable)

	srv := fixtureServer(t)
	s = connectedServer(t, srv)
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	srv.SetBeforePage(func(int, int) {
		once.Do(func() {
			close(entered)
			<-release
		})
	})
	done := make(chan []byte, 1)
	go func() { done <- s.Call(context.Background(), "library.refresh", nil, nil) }()
	<-entered
	noResult(t, callRaw(t, s, "library.refresh", nil, nil), CodeBusy)
	close(release)
	if r := decode(t, <-done); !r.OK {
		t.Fatalf("refresh = %+v", r.Error)
	}
}

func TestRefreshEmitsProgressEvents(t *testing.T) {
	srv := fixtureServer(t)
	s := connectedServer(t, srv)
	var stages []library.Stage
	raw := callRaw(t, s, "library.refresh", []byte(`{"scan":true}`), func(e Event) {
		if e.Type != EventProgress {
			t.Errorf("event type = %q", e.Type)
		}
		if len(stages) == 0 || stages[len(stages)-1] != e.Stage {
			stages = append(stages, e.Stage)
		}
	})
	if r := decode(t, raw); !r.OK {
		t.Fatalf("refresh = %+v", r.Error)
	}
	want := []library.Stage{library.StagePlatforms, library.StageGames, library.StagePurge, library.StageCollections, library.StageScan}
	if !reflect.DeepEqual(stages, want) {
		t.Fatalf("stages = %v", stages)
	}

	b, err := json.Marshal(Event{Type: EventProgress, Stage: library.StageGames, Done: new(1), Total: new(3)})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"type":"progress","stage":"games","done":1,"total":3}` {
		t.Fatalf("event = %s", b)
	}
}

func TestCallAfterCloseIsBadRequest(t *testing.T) {
	s, err := Open(context.Background(), testOpenOptions(t, t.TempDir()))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	wantError(t, call(t, s, "library.platforms", ""), CodeBadRequest)
}

func TestOpenOptionsClientReachesPairStart(t *testing.T) {
	srv := fakeromm.New(t)
	dir := t.TempDir()
	raw := fmt.Sprintf(`{"data_dir":%q,"firmware":{"id":"testfw"},"client":{"name":"slot","version":"1.4.0"},"env":{"GROUT_ROOT":%q}}`, dir, t.TempDir())
	o, err := DecodeOpenOptions([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	o.timing = instantOptions(t, dir).timing
	s := hostServer(t, srv, o)
	mustOK(t, s, "auth.pair_start", `{"device_name":"slot"}`)
	reqs := srv.InitRequests()
	if len(reqs) != 1 || reqs[0].Client != "slot" || reqs[0].ClientVersion != "1.4.0" {
		t.Fatalf("init requests = %+v", reqs)
	}
}

func TestAuthMethodsRoundTrip(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetTokenReplies(approvedReply("tok-1"))
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))

	start := mustOK(t, s, "auth.pair_start", `{"device_name":"slot"}`)
	wantKeys(t, "pair start", start, "user_code", "verification_url", "expires_at")
	var expires string
	if err := json.Unmarshal(field(t, start, "expires_at"), &expires); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse(time.RFC3339, expires); err != nil {
		t.Fatalf("expires_at = %q", expires)
	}
	wait := mustOK(t, s, "auth.pair_wait", "")
	wantKeys(t, "pair wait", wait, pairWaitKeys...)
	if string(field(t, wait, "outcome")) != `"approved"` || string(field(t, wait, "device_id")) != `"dev-9"` {
		t.Fatalf("pair wait = %s", wait)
	}

	wantError(t, call(t, s, "auth.exchange_code", `{"code":"WRONG234"}`), CodeInvalidCode)

	reg := mustOK(t, s, "device.register", `{"name":"slot"}`)
	wantKeys(t, "device", reg, "device_id", "name")
	if string(field(t, reg, "name")) != `"slot"` {
		t.Fatalf("device = %s", reg)
	}

	out := mustOK(t, s, "auth.logout", "")
	checkLoggedOutSettings(t, out)
}

func TestPairWaitDeniedIsAResult(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetTokenReplies(fakeromm.TokenReply{State: romm.PairDenied})
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))
	mustOK(t, s, "auth.pair_start", `{"device_name":"slot"}`)
	wait := mustOK(t, s, "auth.pair_wait", "")
	if string(field(t, wait, "outcome")) != `"denied"` {
		t.Fatalf("pair wait = %s", wait)
	}
}

func TestSettingsUpdatePartialAndNullRejected(t *testing.T) {
	srv := fakeromm.New(t)
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))
	before := mustOK(t, s, "settings.get", "")
	after := mustOK(t, s, "settings.update", `{"show_regular_collections":true}`)
	var b, a map[string]json.RawMessage
	if err := json.Unmarshal(before, &b); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(after, &a); err != nil {
		t.Fatal(err)
	}
	for k, v := range a {
		same := string(v) == string(b[k])
		if k == "show_regular_collections" {
			if string(v) != "true" {
				t.Fatalf("show_regular_collections = %s", v)
			}
			continue
		}
		if !same {
			t.Fatalf("%s changed from %s to %s", k, b[k], v)
		}
	}
	wantError(t, call(t, s, "settings.update", `{"log_level":null}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"api_timeout":0}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"bogus":1}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"log_level":"LOUD"}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"downloaded_games":"nope"}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `[1]`), CodeBadRequest)
	got := mustOK(t, s, "settings.update", `{"api_timeout":45,"log_level":"DEBUG","downloaded_games":"filter","platform_order":["snes","gba"]}`)
	if string(field(t, got, "api_timeout")) != "45" || string(field(t, got, "log_level")) != `"DEBUG"` ||
		string(field(t, got, "downloaded_games")) != `"filter"` || string(field(t, got, "platform_order")) != `["snes","gba"]` {
		t.Fatalf("settings = %s", got)
	}
}

func TestSettingsHostInfoNewFieldsNoToken(t *testing.T) {
	srv := fakeromm.New(t)
	srv.SetTokenReplies(approvedReply("tok-secret-1"))
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))
	mustOK(t, s, "auth.pair_start", `{"device_name":"slot"}`)
	mustOK(t, s, "auth.pair_wait", "")
	raw := mustOK(t, s, "settings.get", "")
	host := items(t, field(t, raw, "hosts"))[0]
	wantKeys(t, "host", host, hostKeys...)
	if string(field(t, host, "token_name")) != `"slot"` || string(field(t, host, "device_id")) != `"dev-9"` ||
		string(field(t, host, "device_name")) != `"slot"` || string(field(t, host, "token_expires_at")) != `"2027-01-01T00:00:00Z"` ||
		string(field(t, host, "has_token")) != "true" {
		t.Fatalf("host = %s", host)
	}
	if strings.Contains(string(raw), "tok-secret-1") || strings.Contains(string(raw), `"token"`) {
		t.Fatalf("settings leaks token: %s", raw)
	}
}

func TestWireEnumListsAreHandled(t *testing.T) {
	for _, m := range DownloadedGamesModes() {
		c, err := m.mode()
		if err != nil || toDownloadedGamesMode(c) != m {
			t.Fatalf("mode %q", m)
		}
	}
	for _, l := range LogLevels() {
		c, err := l.level()
		if err != nil || toLogLevel(c) != l {
			t.Fatalf("level %q", l)
		}
	}
	for _, o := range auth.Outcomes() {
		if !slices.Contains(PairOutcomes(), toPairOutcome(o)) || string(toPairOutcome(o)) != string(o) {
			t.Fatalf("outcome %q", o)
		}
	}
}

func TestPairWaitFailedIsServerUnreachable(t *testing.T) {
	srv := fakeromm.New(t)
	srv.FailTimes("/api/auth/device/token", 3)
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))
	mustOK(t, s, "auth.pair_start", `{"device_name":"slot"}`)
	noResult(t, callRaw(t, s, "auth.pair_wait", nil, nil), CodeServerUnreachable)
}

func TestSetHostSameURLKeepsToken(t *testing.T) {
	srv := fakeromm.New(t)
	s := hostServer(t, srv, instantOptions(t, t.TempDir()))
	mustOK(t, s, "settings.set_host", fmt.Sprintf(`{"root_uri":%q,"token":"secret-token"}`, srv.URL()))
	raw := mustOK(t, s, "settings.set_host", fmt.Sprintf(`{"display_name":"Den","root_uri":%q,"insecure_skip_verify":true}`, srv.URL()))
	host := items(t, field(t, raw, "hosts"))[0]
	if string(field(t, host, "has_token")) != "true" || string(field(t, host, "display_name")) != `"Den"` {
		t.Fatalf("host = %s", host)
	}
}

func downloadServer(t *testing.T) *fakeromm.Server {
	t.Helper()
	srv := fixtureServer(t)
	srv.Content = map[int][]byte{}
	srv.Assets = map[string][]byte{}
	for i := range srv.Roms {
		r := &srv.Roms[i]
		body := []byte(fmt.Sprintf("rom data %d", r.ID))
		r.FSName = fmt.Sprintf("game%d.gba", r.ID)
		r.FSNameNoExt = fmt.Sprintf("game%d", r.ID)
		r.FSExtension = "gba"
		r.HasSimpleSingleFile = true
		r.Files = []romm.RomFile{{ID: 100 + r.ID, FileName: r.FSName, FileSizeBytes: int64(len(body))}}
		srv.Content[r.ID] = body
	}
	return srv
}

func refreshed(t *testing.T, srv *fakeromm.Server) *Server {
	t.Helper()
	s := connectedServer(t, srv)
	mustOK(t, s, "library.refresh", "")
	return s
}

func TestFetchGameMethod(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	raw := mustOK(t, s, "fetch.game", `{"game_id":1}`)
	wantKeys(t, "fetch.game", raw, "game_id", "file_id", "rom_dir", "launch_path", "placed", "art", "gamelist")
	wantKeys(t, "art", field(t, raw, "art"), "written", "failed")
	if string(field(t, raw, "game_id")) != "1" || string(field(t, raw, "file_id")) != "101" {
		t.Fatalf("result = %s", raw)
	}
	if len(items(t, field(t, raw, "placed"))) != 1 {
		t.Fatalf("placed = %s", field(t, raw, "placed"))
	}
	art := field(t, raw, "art")
	if string(field(t, art, "written")) != "[]" || string(field(t, art, "failed")) != "[]" {
		t.Fatalf("art = %s", art)
	}
	if string(field(t, mustOK(t, s, "library.game_state", `{"game_id":1}`), "state")) != `"downloaded"` {
		t.Fatal("game not downloaded")
	}
	raw = mustOK(t, s, "fetch.game", `{"game_id":2,"file_id":102}`)
	if string(field(t, raw, "file_id")) != "102" {
		t.Fatalf("result = %s", raw)
	}
}

func TestFetchGameArgsValidated(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	for _, args := range []string{``, `{}`, `{"game_id":0}`, `{"game_id":-3}`, `{"game_id":1,"file_id":-1}`} {
		wantError(t, call(t, s, "fetch.game", args), CodeBadRequest)
	}
	wantError(t, call(t, s, "fetch.game", `{"game_id":1,"bogus":1}`), CodeBadRequest)
	wantError(t, call(t, s, "fetch.art", `{}`), CodeBadRequest)
	wantError(t, call(t, s, "fetch.bios", `{"platform_id":0}`), CodeBadRequest)
	wantError(t, call(t, s, "library.bios", `{}`), CodeBadRequest)
	wantError(t, call(t, s, "library.game_files", `{"game_id":0}`), CodeBadRequest)
	wantError(t, call(t, s, "fetch.game", `{"game_id":999}`), CodeBadRequest)
}

func zipBody(t *testing.T, names ...string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range names {
		f, err := zw.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte("data " + n)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func coverPNG(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestFetchGameEvents(t *testing.T) {
	srv := downloadServer(t)
	const cover = "/assets/romm/resources/roms/1/cover/small.png"
	body := zipBody(t, "disc1.bin", "disc2.bin")
	r := &srv.Roms[0]
	r.FSName, r.FSNameNoExt, r.FSExtension = "Game v1.2", "Game v1.2", ""
	r.HasSimpleSingleFile, r.HasMultipleFiles = false, true
	r.PathCoverSmall = cover
	r.Files = []romm.RomFile{{ID: 101, FileName: "disc1.bin", FileSizeBytes: 15}, {ID: 102, FileName: "disc2.bin", FileSizeBytes: 15}}
	srv.Content[1] = body
	srv.Assets[cover] = coverPNG(t)
	s := connectedServerWith(t, srv, "knulli")
	mustOK(t, s, "library.refresh", "")
	mustOK(t, s, "settings.update", `{"unzip_downloads":true}`)
	mustOK(t, s, "settings.update", `{"download_art":true}`)
	var events []Event
	raw := callRaw(t, s, "fetch.game", []byte(`{"game_id":1}`), func(e Event) { events = append(events, e) })
	if r := decode(t, raw); !r.OK {
		t.Fatalf("reply = %s", raw)
	}
	var order []string
	for _, e := range events {
		if len(order) == 0 || order[len(order)-1] != string(e.Stage) {
			order = append(order, string(e.Stage))
		}
		if e.Stage == library.StageDownload && (e.BytesDone == nil || e.BytesTotal == nil) {
			t.Fatalf("download event without bytes: %+v", e)
		}
		if e.Stage != library.StageDownload && e.Stage != library.StageBios && (e.BytesDone != nil || e.BytesTotal != nil) {
			t.Fatalf("event %+v carries bytes", e)
		}
	}
	if !reflect.DeepEqual(order, []string{"download", "extract", "art"}) {
		t.Fatalf("stage order = %v", order)
	}
	last := events[len(events)-1]
	if last.Stage != library.StageArt {
		t.Fatalf("last event = %+v", last)
	}
	var done *Event
	for i := range events {
		if events[i].Stage == library.StageDownload {
			done = &events[i]
		}
	}
	if *done.BytesDone != int64(len(body)) {
		t.Fatalf("final download event = %+v", done)
	}
	b, _ := json.Marshal(*done)
	if !strings.Contains(string(b), fmt.Sprintf(`"bytes_done":%d`, len(body))) || !strings.Contains(string(b), `"bytes_total"`) {
		t.Fatalf("event json = %s", b)
	}
}

func TestEventBytesOmittedForCounts(t *testing.T) {
	b, _ := json.Marshal(Event{Type: EventProgress, Stage: library.StageGames, Done: new(3), Total: new(9)})
	if string(b) != `{"type":"progress","stage":"games","done":3,"total":9}` {
		t.Fatalf("event = %s", b)
	}
	var got []Event
	emit := progress(func(e Event) { got = append(got, e) })
	emit(library.Progress{Stage: library.StageGames, Done: 1, Total: 2, BytesDone: 5, BytesTotal: 6})
	emit(library.Progress{Stage: library.StageArt, Done: 1, Total: 2})
	emit(library.Progress{Stage: library.StageBios, Done: 1, Total: 2, BytesDone: 5, BytesTotal: 6})
	emit(library.Progress{Stage: library.StageDownload, Done: 1, Total: 2, BytesDone: 5})
	if got[0].BytesDone != nil || got[1].BytesDone != nil {
		t.Fatalf("count events carry bytes: %+v", got)
	}
	if got[2].BytesDone == nil || *got[2].BytesTotal != 6 || got[3].BytesTotal == nil || *got[3].BytesTotal != 0 {
		t.Fatalf("byte events = %+v", got[2:])
	}
}

func TestFetchArtMethod(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	wantError(t, call(t, s, "fetch.art", `{"game_id":1}`), CodeBadRequest)
	mustOK(t, s, "fetch.game", `{"game_id":1}`)
	raw := mustOK(t, s, "fetch.art", `{"game_id":1}`)
	wantKeys(t, "fetch.art", raw, "written", "failed", "gamelist")
}

func biosServer(t *testing.T) *fakeromm.Server {
	t.Helper()
	srv := downloadServer(t)
	body := []byte("gba bios bytes")
	sum := md5.Sum(body)
	srv.FirmwareList = []romm.Firmware{{ID: 5, PlatformID: 1, FileName: "gba_bios.bin", SizeBytes: int64(len(body)), MD5: hex.EncodeToString(sum[:]), IsVerified: true}}
	srv.FirmwareContent = map[int][]byte{5: body}
	return srv
}

func TestFetchBiosMethod(t *testing.T) {
	s := refreshed(t, biosServer(t))
	var events []Event
	raw := callRaw(t, s, "fetch.bios", []byte(`{"platform_id":1}`), func(e Event) { events = append(events, e) })
	r := decode(t, raw)
	if !r.OK {
		t.Fatalf("reply = %s", raw)
	}
	wantKeys(t, "fetch.bios", r.Result, "files")
	files := items(t, field(t, r.Result, "files"))
	if len(files) != 1 {
		t.Fatalf("files = %s", r.Result)
	}
	wantKeys(t, "bios file", files[0], "firmware_id", "file_name", "paths", "check", "is_verified", "present")
	if string(field(t, files[0], "present")) != "true" || string(field(t, files[0], "check")) != `"verified"` {
		t.Fatalf("file = %s", files[0])
	}
	sawBios := false
	for _, e := range events {
		if e.Stage == library.StageBios {
			sawBios = true
		}
	}
	if !sawBios {
		t.Fatalf("events = %+v", events)
	}
	wantError(t, call(t, s, "fetch.bios", `{"platform_id":42}`), CodeBadRequest)
}

func TestFetchBiosErrorHasNoResult(t *testing.T) {
	srv := biosServer(t)
	srv.FailPath(romm.FirmwareContentPath(5, "gba_bios.bin"))
	s := refreshed(t, srv)
	noResult(t, callRaw(t, s, "fetch.bios", []byte(`{"platform_id":1}`), nil), CodeServerUnreachable)
}

func TestLibraryBiosMethod(t *testing.T) {
	s := refreshed(t, biosServer(t))
	raw := mustOK(t, s, "library.bios", `{"platform_id":1}`)
	files := items(t, raw)
	if len(files) != 1 || string(field(t, files[0], "present")) != "false" {
		t.Fatalf("bios = %s", raw)
	}
	mustOK(t, s, "fetch.bios", `{"platform_id":1}`)
	files = items(t, mustOK(t, s, "library.bios", `{"platform_id":1}`))
	if string(field(t, files[0], "present")) != "true" {
		t.Fatalf("bios = %s", files[0])
	}
	empty := mustOK(t, s, "library.bios", `{"platform_id":2}`)
	if string(empty) != "[]" {
		t.Fatalf("empty bios = %s", empty)
	}
}

func TestLibraryGameFilesMethod(t *testing.T) {
	srv := downloadServer(t)
	s := refreshed(t, srv)
	raw := mustOK(t, s, "library.game_files", `{"game_id":1}`)
	files := items(t, raw)
	if len(files) != 1 {
		t.Fatalf("files = %s", raw)
	}
	wantKeys(t, "game file", files[0], "id", "file_name", "size_bytes", "category", "on_card")
	if string(field(t, files[0], "file_name")) != `"game1.gba"` {
		t.Fatalf("file = %s", files[0])
	}
	wantError(t, call(t, s, "library.game_files", `{"game_id":999}`), CodeBadRequest)
}

func TestSettingsUpdateArtFields(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	got := mustOK(t, s, "settings.update", `{"download_art":true,"unzip_downloads":true,"art_kind":"Box3D","download_art_screenshot_preview":true,"download_splash_art":"Title","additional_downloads":{"marquee":"Logo","video":true,"thumbnail":"Marquee","bezel":true,"manual":true,"boxback":true,"fanart":true}}`)
	for k, want := range map[string]string{
		"download_art": "true", "unzip_downloads": "true", "art_kind": `"Box3D"`,
		"download_art_screenshot_preview": "true", "download_splash_art": `"Title"`,
	} {
		if string(field(t, got, k)) != want {
			t.Fatalf("%s = %s, want %s", k, field(t, got, k), want)
		}
	}
	ad := field(t, got, "additional_downloads")
	wantKeys(t, "additional_downloads", ad, "marquee", "video", "thumbnail", "bezel", "manual", "boxback", "fanart")
	if string(field(t, ad, "marquee")) != `"Logo"` || string(field(t, ad, "thumbnail")) != `"Marquee"` || string(field(t, ad, "boxback")) != "true" {
		t.Fatalf("additional_downloads = %s", ad)
	}
	got = mustOK(t, s, "settings.update", `{"additional_downloads":{"video":false}}`)
	ad = field(t, got, "additional_downloads")
	if string(field(t, ad, "video")) != "false" || string(field(t, ad, "marquee")) != `"Logo"` {
		t.Fatalf("partial additional_downloads = %s", ad)
	}
	wantError(t, call(t, s, "settings.update", `{"additional_downloads":{"bogus":true}}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"additional_downloads":null}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"additional_downloads":{"video":null}}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"additional_downloads":{"marquee":"Nope"}}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"art_kind":"Nope"}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"download_splash_art":"Logo"}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"download_art":null}`), CodeBadRequest)
}

func TestSettingsGetReportsArtFields(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	raw := mustOK(t, s, "settings.get", "")
	wantKeys(t, "settings", raw, settingsKeys...)
	wantKeys(t, "additional_downloads", field(t, raw, "additional_downloads"), "marquee", "video", "thumbnail", "bezel", "manual", "boxback", "fanart")
}

func TestGamelistRefreshMethod(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	for _, args := range []string{``, `{}`, `{"platform_id":0}`, `{"platform_id":1}`} {
		raw := mustOK(t, s, "gamelist.refresh", args)
		wantKeys(t, "gamelist.refresh", raw, "games", "written", "failed")
		if string(field(t, raw, "games")) != "0" || string(field(t, raw, "written")) != "[]" || string(field(t, raw, "failed")) != "[]" {
			t.Fatalf("args %q result = %s", args, raw)
		}
	}
	mustOK(t, s, "fetch.game", `{"game_id":1}`)
	raw := mustOK(t, s, "gamelist.refresh", `{"platform_id":1}`)
	if string(field(t, raw, "games")) != "1" {
		t.Fatalf("result = %s", raw)
	}
	wantError(t, call(t, s, "gamelist.refresh", `{"platform_id":99}`), CodeBadRequest)
	wantError(t, call(t, s, "gamelist.refresh", `{"bogus":1}`), CodeBadRequest)
}

func TestGamelistRefreshNegativePlatform(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	wantError(t, call(t, s, "gamelist.refresh", `{"platform_id":-1}`), CodeBadRequest)
}

const exitAPIDefinition = `
id = "exitfw"
name = "Exit firmware"
maintained = "community"

[paths]
card = { value = "{env.ROOT}" }
roms = { value = "{card}/Roms" }
bios = { value = "{card}/Bios" }
saves = { value = "{card}/Saves" }

[[exit_actions]]
when = "gamelist_changed"
command = { value = ["true"] }
`

func exitServer(t *testing.T) (*Server, string) {
	t.Helper()
	dir := t.TempDir()
	o := OpenOptions{
		DataDir:  dir,
		Firmware: FirmwareSpec{Definition: exitAPIDefinition},
		Env:      map[string]string{"ROOT": t.TempDir()},
	}
	s, err := Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s, dir
}

func fireGamelistChanged(t *testing.T, dir string) {
	t.Helper()
	st, err := library.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	l := library.New(st, nil, nil, nil)
	if err := l.FireConditions(context.Background(), firmware.CondGamelistChanged); err != nil {
		t.Fatal(err)
	}
}

func TestExitActionsListMethod(t *testing.T) {
	s, dir := exitServer(t)
	raw := mustOK(t, s, "exit_actions.list", "")
	wantKeys(t, "exit_actions.list", raw, "actions")
	if string(field(t, raw, "actions")) != "[]" {
		t.Fatalf("result = %s", raw)
	}
	fireGamelistChanged(t, dir)
	raw = mustOK(t, s, "exit_actions.list", `{}`)
	list := items(t, field(t, raw, "actions"))
	if len(list) != 1 {
		t.Fatalf("result = %s", raw)
	}
	wantKeys(t, "action", list[0], "when", "command")
	if string(field(t, list[0], "when")) != `"gamelist_changed"` || string(field(t, list[0], "command")) != `["true"]` {
		t.Fatalf("action = %s", list[0])
	}
	wantError(t, call(t, s, "exit_actions.list", `{"bogus":true}`), CodeBadRequest)
}

func TestExitActionsListClear(t *testing.T) {
	s, dir := exitServer(t)
	fireGamelistChanged(t, dir)
	if got := items(t, field(t, mustOK(t, s, "exit_actions.list", `{"clear":false}`), "actions")); len(got) != 1 {
		t.Fatalf("actions = %v", got)
	}
	if got := items(t, field(t, mustOK(t, s, "exit_actions.list", `{"clear":true}`), "actions")); len(got) != 1 {
		t.Fatalf("actions = %v", got)
	}
	raw := mustOK(t, s, "exit_actions.list", "")
	if string(field(t, raw, "actions")) != "[]" {
		t.Fatalf("after clear = %s", raw)
	}
}

func TestExitActionsRunMethod(t *testing.T) {
	s, dir := exitServer(t)
	raw := mustOK(t, s, "exit_actions.run", "")
	wantKeys(t, "exit_actions.run", raw, "ran", "failed")
	if string(field(t, raw, "ran")) != "[]" || string(field(t, raw, "failed")) != "[]" {
		t.Fatalf("empty result = %s", raw)
	}
	fireGamelistChanged(t, dir)
	raw = mustOK(t, s, "exit_actions.run", "")
	if len(items(t, field(t, raw, "ran"))) != 1 || string(field(t, raw, "failed")) != "[]" {
		t.Fatalf("result = %s", raw)
	}
	if got := mustOK(t, s, "exit_actions.list", ""); string(field(t, got, "actions")) != "[]" {
		t.Fatalf("after run = %s", got)
	}
	wantError(t, call(t, s, "exit_actions.run", `{"x":1}`), CodeBadRequest)
}

func TestFetchGameResultHasGamelist(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	raw := mustOK(t, s, "fetch.game", `{"game_id":1}`)
	gl := field(t, raw, "gamelist")
	wantKeys(t, "gamelist", gl, "written", "failed")
	if string(field(t, gl, "written")) != "[]" || string(field(t, gl, "failed")) != "[]" {
		t.Fatalf("gamelist = %s", gl)
	}
}

func TestFetchArtResultShape(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	mustOK(t, s, "fetch.game", `{"game_id":1}`)
	raw := mustOK(t, s, "fetch.art", `{"game_id":1}`)
	wantKeys(t, "fetch.art", raw, "written", "failed", "gamelist")
	if string(field(t, raw, "written")) != "[]" || string(field(t, raw, "failed")) != "[]" {
		t.Fatalf("art fields = %s", raw)
	}
	gl := field(t, raw, "gamelist")
	wantKeys(t, "gamelist", gl, "written", "failed")
	if string(field(t, gl, "written")) != "[]" || string(field(t, gl, "failed")) != "[]" {
		t.Fatalf("gamelist = %s", gl)
	}
}

func TestSettingsUpdateGamelistOmitsRegion(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	if got := mustOK(t, s, "settings.get", ""); string(field(t, got, "gamelist_omits_region")) != "false" {
		t.Fatalf("default = %s", got)
	}
	got := mustOK(t, s, "settings.update", `{"gamelist_omits_region":true}`)
	if string(field(t, got, "gamelist_omits_region")) != "true" {
		t.Fatalf("update = %s", got)
	}
	if got := mustOK(t, s, "settings.get", ""); string(field(t, got, "gamelist_omits_region")) != "true" {
		t.Fatalf("get = %s", got)
	}
	wantError(t, call(t, s, "settings.update", `{"gamelist_omits_region":null}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"gamelist_omits_region":"yes"}`), CodeBadRequest)
}

func syncedServer(t *testing.T) (*Server, string) {
	t.Helper()
	s, root, _ := syncedServerWith(t)
	return s, root
}

func syncedServerWith(t *testing.T) (*Server, string, *fakeromm.Server) {
	t.Helper()
	srv := downloadServer(t)
	dir := t.TempDir()
	if err := config.Save(dir, &config.Config{}); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	o := instantOptions(t, dir)
	o.Env = map[string]string{"GROUT_ROOT": root}
	s, err := Open(context.Background(), o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	mustOK(t, s, "settings.set_host", fmt.Sprintf(`{"root_uri":%q,"token":"secret-token"}`, srv.URL()))
	mustOK(t, s, "settings.set_directory_mapping", `{"fs_slug":"gba","slug":"gba","enabled":true}`)
	mustOK(t, s, "library.refresh", "")
	mustOK(t, s, "device.register", `{"name":"slot"}`)
	mustOK(t, s, "fetch.game", `{"game_id":1}`)
	save := filepath.Join(root, "mnt", "SDCARD", "Saves", "GBA", "game1.srm")
	if err := os.MkdirAll(filepath.Dir(save), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(save, []byte("save one"), 0o644); err != nil {
		t.Fatal(err)
	}
	return s, root, srv
}

var syncLineKeys = []string{"game_id", "game", "rom_file_id", "rom_path", "channel_id", "channel_label", "format", "shape", "emulator", "core", "states", "local_hash", "recorded_hash", "server_current", "server_hash", "action", "reason", "outcome", "snapshot", "save_path", "backup", "error", "migrated_from"}

func TestSyncRunMethod(t *testing.T) {
	s, _ := syncedServer(t)
	var stages []library.Stage
	raw := callRaw(t, s, "sync.run", []byte(`{"game_id":1}`), func(e Event) { stages = append(stages, e.Stage) })
	r := decode(t, raw)
	if !r.OK {
		t.Fatalf("reply = %s", raw)
	}
	wantKeys(t, "sync.run", r.Result, "phase", "dry_run", "run_id", "lines")
	if string(field(t, r.Result, "phase")) != `"all"` || string(field(t, r.Result, "dry_run")) != "false" {
		t.Fatalf("result = %s", r.Result)
	}
	lines := items(t, field(t, r.Result, "lines"))
	if len(lines) != 1 {
		t.Fatalf("lines = %s", r.Result)
	}
	wantKeys(t, "line", lines[0], syncLineKeys...)
	if string(field(t, lines[0], "outcome")) != `"done"` || string(field(t, lines[0], "action")) != `"push"` {
		t.Fatalf("line = %s", lines[0])
	}
	if len(stages) == 0 {
		t.Fatal("no events")
	}
	for _, st := range stages {
		if st != library.StageSync {
			t.Fatalf("stages = %v", stages)
		}
	}
}

func TestSyncRunBadPhase(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"game_id":1,"phase":"sideways"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"game_id":-1}`), nil), CodeBadRequest)
}

func TestSyncRunBothScopes(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"game_id":1,"rom_path":"/x/game1.gba"}`), nil), CodeBadRequest)
}

func TestSyncRunMigrateNeedsPhaseAll(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"game_id":1,"migrate":true,"phase":"pre"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"rom_path":"/x/game1.gba","migrate":true,"phase":"post"}`), nil), CodeBadRequest)
	mustOK(t, s, "sync.run", `{"game_id":1,"migrate":true}`)
}

func TestSyncLegacyMethod(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	noResult(t, callRaw(t, s, "sync.legacy", []byte(`{"game_id":1}`), nil), CodeBadRequest)
	raw := mustOK(t, s, "sync.legacy", "")
	if string(field(t, raw, "games")) != "[]" {
		t.Fatalf("legacy = %s", raw)
	}
	at := time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)
	srv.AddSave(1, romm.Save{ID: 414, FileName: "game1.srm", UpdatedAt: at}, []byte("legacy one"))
	raw = mustOK(t, s, "sync.legacy", "")
	wantEachKeys(t, "legacy game", field(t, raw, "games"), 1, "game_id", "game", "rom_file_id", "save_id", "saved_at")
	g := items(t, field(t, raw, "games"))[0]
	if string(field(t, g, "game_id")) != "1" || string(field(t, g, "save_id")) != "414" || string(field(t, g, "saved_at")) != `"2026-11-30T09:00:00Z"` {
		t.Fatalf("game = %s", g)
	}
}

func TestSyncRunMigrateLine(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	srv.AddSave(1, romm.Save{ID: 414, FileName: "game1.srm", UpdatedAt: time.Now().UTC()}, []byte("legacy one"))
	raw := mustOK(t, s, "sync.run", `{"migrate":true,"dry_run":true}`)
	lines := items(t, field(t, raw, "lines"))
	if len(lines) != 1 || string(field(t, lines[0], "migrated_from")) != "414" {
		t.Fatalf("lines = %s", raw)
	}
}

func TestSyncResolveBadChoice(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.resolve", []byte(`{"game_id":1,"choice":"keep_both"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.resolve", []byte(`{"choice":"keep_local"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.choose_channel", []byte(`{"channel_id":"x"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.channels", []byte(`{}`), nil), CodeBadRequest)
}

func TestSyncChannelsMethod(t *testing.T) {
	s, _ := syncedServer(t)
	raw := mustOK(t, s, "sync.channels", `{"game_id":1}`)
	wantKeys(t, "sync.channels", raw, "channels")
	if string(field(t, raw, "channels")) != "[]" {
		t.Fatalf("channels = %s", raw)
	}
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw = mustOK(t, s, "sync.channels", `{"game_id":1}`)
	chs := items(t, field(t, raw, "channels"))
	if len(chs) != 1 {
		t.Fatalf("channels = %s", raw)
	}
	wantKeys(t, "channel", chs[0], "id", "label", "is_own", "is_hardcore", "in_use", "current")
	cur := field(t, chs[0], "current")
	wantKeys(t, "current", cur, "id", "created_at", "device", "is_hardcore", "format", "shape", "content_hash")
	if _, err := time.Parse(time.RFC3339, strings.Trim(string(field(t, cur, "created_at")), `"`)); err != nil {
		t.Fatalf("created_at = %s", field(t, cur, "created_at"))
	}
}

func TestSyncChooseChannelMethod(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	wantError(t, call(t, s, "sync.choose_channel", `{"game_id":1,"channel_id":"nope"}`), CodeBadRequest)
}

func TestSyncResolveMethodNoConflict(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	wantError(t, call(t, s, "sync.resolve", `{"game_id":1,"choice":"keep_local","dry_run":true}`), CodeBadRequest)
}

const syncRomPath = "/mnt/SDCARD/Roms/GBA/game1.gba"

func TestSyncResolveRomPath(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	wantError(t, call(t, s, "sync.resolve", fmt.Sprintf(`{"rom_path":%q,"choice":"keep_local","dry_run":true}`, syncRomPath)), CodeBadRequest)
	wantError(t, call(t, s, "sync.resolve", `{"rom_path":"/mnt/SDCARD/Roms/GBA/nothing.gba","choice":"keep_local"}`), CodeBadRequest)
	wantError(t, call(t, s, "sync.resolve", fmt.Sprintf(`{"game_id":1,"rom_path":%q,"choice":"keep_local"}`, syncRomPath)), CodeBadRequest)
}

func TestSyncChannelsRomPath(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw := mustOK(t, s, "sync.channels", fmt.Sprintf(`{"rom_path":%q}`, syncRomPath))
	if len(items(t, field(t, raw, "channels"))) != 1 {
		t.Fatalf("channels = %s", raw)
	}
	wantError(t, call(t, s, "sync.channels", `{"rom_path":"/mnt/SDCARD/Roms/GBA/nothing.gba"}`), CodeBadRequest)
}

func TestSyncChooseRomPath(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	wantError(t, call(t, s, "sync.choose_channel", fmt.Sprintf(`{"rom_path":%q,"channel_id":"nope"}`, syncRomPath)), CodeBadRequest)
	wantError(t, call(t, s, "sync.choose_channel", `{"rom_path":"/mnt/SDCARD/Roms/GBA/nothing.gba","channel_id":"x"}`), CodeBadRequest)
}

var syncHistoryKeys = []string{"id", "source", "scope", "started_at", "ended_at", "stopped", "counts"}

var syncCountKeys = []string{"uploaded", "downloaded", "conflict", "skipped", "failed", "up_to_date"}

func TestSyncHistoryMethod(t *testing.T) {
	s, _ := syncedServer(t)
	if raw := mustOK(t, s, "sync.history", ""); string(raw) != "[]" {
		t.Fatalf("empty history = %s", raw)
	}
	rep := mustOK(t, s, "sync.run", `{"game_id":1}`)
	var runID string
	if err := json.Unmarshal(field(t, rep, "run_id"), &runID); err != nil || runID == "" {
		t.Fatalf("run_id = %s", rep)
	}
	raw := mustOK(t, s, "sync.history", "")
	wantEachKeys(t, "history", raw, 1, syncHistoryKeys...)
	run := items(t, raw)[0]
	wantKeys(t, "counts", field(t, run, "counts"), syncCountKeys...)
	if string(field(t, run, "id")) != fmt.Sprintf("%q", runID) || string(field(t, run, "source")) != `"cli"` || string(field(t, run, "scope")) != `"game"` || string(field(t, run, "stopped")) != "false" {
		t.Fatalf("run = %s", run)
	}
	if string(field(t, field(t, run, "counts"), "uploaded")) != "1" || string(field(t, field(t, run, "counts"), "failed")) != "0" {
		t.Fatalf("counts = %s", field(t, run, "counts"))
	}
	for _, k := range []string{"started_at", "ended_at"} {
		if _, err := time.Parse(time.RFC3339, strings.Trim(string(field(t, run, k)), `"`)); err != nil {
			t.Fatalf("%s = %s", k, field(t, run, k))
		}
	}
	mustOK(t, s, "sync.run", `{"game_id":1,"source":"ui"}`)
	raw = mustOK(t, s, "sync.history", "")
	if !strings.Contains(string(raw), `"source":"ui"`) || len(items(t, raw)) != 2 {
		t.Fatalf("history = %s", raw)
	}
	wantError(t, call(t, s, "sync.history", `{"id":"x"}`), CodeBadRequest)
}

func TestSyncHistoryRunMethod(t *testing.T) {
	s, _ := syncedServer(t)
	rep := mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw := mustOK(t, s, "sync.history_run", fmt.Sprintf(`{"id":%s}`, field(t, rep, "run_id")))
	wantKeys(t, "history run", raw, "id", "source", "scope", "phase", "started_at", "ended_at", "stopped", "lines")
	if string(field(t, raw, "phase")) != `"all"` || string(field(t, raw, "id")) != string(field(t, rep, "run_id")) {
		t.Fatalf("run = %s", raw)
	}
	wantEachKeys(t, "line", field(t, raw, "lines"), 1, syncLineKeys...)
}

func TestSyncHistoryRunUnknownID(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.history_run", []byte(`{"id":"20200101T000000.000Z"}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.history_run", []byte(`{}`), nil), CodeBadRequest)
}

func TestSyncDryRunHasNoRunID(t *testing.T) {
	s, _ := syncedServer(t)
	rep := mustOK(t, s, "sync.run", `{"game_id":1,"dry_run":true}`)
	if string(field(t, rep, "run_id")) != `""` {
		t.Fatalf("report = %s", rep)
	}
}

func TestSyncUnknownSource(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"game_id":1,"source":"robot"}`), nil), CodeBadRequest)
	seedConflict(t, srv, []byte("server save"))
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	resolve := `{"game_id":1,"choice":"keep_local","dry_run":true,"source":%q}`
	noResult(t, callRaw(t, s, "sync.resolve", []byte(fmt.Sprintf(resolve, "robot")), nil), CodeBadRequest)
	mustOK(t, s, "sync.resolve", fmt.Sprintf(resolve, "ui"))
	choose := `{"game_id":1,"channel_id":"","source":%q}`
	noResult(t, callRaw(t, s, "sync.choose_channel", []byte(fmt.Sprintf(choose, "robot")), nil), CodeBadRequest)
	mustOK(t, s, "sync.choose_channel", fmt.Sprintf(choose, "launch"))
}

func TestSyncChooseChannelAutomatic(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw := mustOK(t, s, "sync.choose_channel", `{"game_id":1,"channel_id":"","source":"ui"}`)
	wantKeys(t, "sync.choose_channel", raw, "phase", "dry_run", "run_id", "lines")
}

func seedConflict(t *testing.T, srv *fakeromm.Server, save []byte) {
	t.Helper()
	hashes, err := savesync.HashBlob(bytes.NewReader(save), int64(len(save)))
	if err != nil {
		t.Fatal(err)
	}
	id, sid, saveID, romFileID := "chan-1", 7, 3, 101
	srv.Mutate(func() {
		srv.Saves[saveID] = save
		snap := romm.Snapshot{
			ID:        sid,
			ChannelID: &id,
			Save: &romm.SnapshotSave{
				ID:            saveID,
				FileName:      "game1.srm",
				FileSizeBytes: int64(len(save)),
				ContentHash:   hashes.Content,
				IdentityHash:  hashes.Identity,
				Shape:         romm.ShapeSingle,
				Format:        romm.FormatNative,
				DownloadPath:  fmt.Sprintf("/api/saves/%d/content?name=game1.srm", saveID),
			},
		}
		srv.Channels = append(srv.Channels, romm.Channel{
			ID:                id,
			Label:             "default",
			IsOwn:             true,
			RomFileID:         &romFileID,
			CurrentSnapshotID: &sid,
			Current:           &snap,
		})
	})
}

func TestSyncConflictsMethod(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	if raw := mustOK(t, s, "sync.conflicts", ""); string(raw) != "[]" {
		t.Fatalf("conflicts = %s", raw)
	}
	seedConflict(t, srv, []byte("server save"))
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw := mustOK(t, s, "sync.conflicts", "")
	wantEachKeys(t, "conflict", raw, 1, "game_id", "game", "rom_path", "reason", "recorded_at")
	c := items(t, raw)[0]
	if string(field(t, c, "game_id")) != "1" || string(field(t, c, "rom_path")) != fmt.Sprintf("%q", syncRomPath) {
		t.Fatalf("conflict = %s", c)
	}
	if _, err := time.Parse(time.RFC3339, strings.Trim(string(field(t, c, "recorded_at")), `"`)); err != nil {
		t.Fatalf("recorded_at = %s", field(t, c, "recorded_at"))
	}
	wantError(t, call(t, s, "sync.conflicts", `{"game_id":1}`), CodeBadRequest)
}

var timelineSnapshotKeys = []string{"id", "parent_id", "channel_id", "kind", "device", "client", "is_own", "created_at", "is_hardcore", "held_by", "file_name", "file_size", "emulator", "emulator_version", "core", "core_version", "screenshot"}

func TestSyncTimelineMethod(t *testing.T) {
	s, _ := syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	raw := mustOK(t, s, "sync.timeline", `{"game_id":1}`)
	wantKeys(t, "sync.timeline", raw, "channels", "snapshots", "next")
	wantEachKeys(t, "timeline channel", field(t, raw, "channels"), 1, "id", "label", "is_own", "is_hardcore", "current_id", "count")
	wantEachKeys(t, "timeline snapshot", field(t, raw, "snapshots"), 1, timelineSnapshotKeys...)
	sn := items(t, field(t, raw, "snapshots"))[0]
	if string(field(t, sn, "held_by")) != "[]" || string(field(t, sn, "screenshot")) != "null" {
		t.Fatalf("snapshot = %s", sn)
	}
	if string(field(t, raw, "next")) != `""` {
		t.Fatalf("next = %s", field(t, raw, "next"))
	}
	byPath := mustOK(t, s, "sync.timeline", fmt.Sprintf(`{"rom_path":%q,"cursor":""}`, syncRomPath))
	if len(items(t, field(t, byPath, "snapshots"))) != 1 {
		t.Fatalf("by path = %s", byPath)
	}
}

func TestSyncTimelineBadRequest(t *testing.T) {
	s, _ := syncedServer(t)
	noResult(t, callRaw(t, s, "sync.timeline", []byte(fmt.Sprintf(`{"game_id":1,"rom_path":%q}`, syncRomPath)), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.timeline", []byte(`{}`), nil), CodeBadRequest)
	noResult(t, callRaw(t, s, "sync.timeline", []byte(`{"game_id":1,"cursor":"!!"}`), nil), CodeBadRequest)
}

func TestSettingsUpdateSaveBackupLimit(t *testing.T) {
	s := refreshed(t, downloadServer(t))
	if got := mustOK(t, s, "settings.get", ""); string(field(t, got, "save_backup_limit")) != "5" {
		t.Fatalf("default = %s", got)
	}
	for _, limit := range config.SaveBackupChoices() {
		got := mustOK(t, s, "settings.update", fmt.Sprintf(`{"save_backup_limit":%d}`, limit))
		if string(field(t, got, "save_backup_limit")) != fmt.Sprint(limit) {
			t.Fatalf("update %d = %s", limit, got)
		}
		if got := mustOK(t, s, "settings.get", ""); string(field(t, got, "save_backup_limit")) != fmt.Sprint(limit) {
			t.Fatalf("get %d = %s", limit, got)
		}
	}
	wantError(t, call(t, s, "settings.update", `{"save_backup_limit":7}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"save_backup_limit":null}`), CodeBadRequest)
	wantError(t, call(t, s, "settings.update", `{"save_backup_limit":"5"}`), CodeBadRequest)
}

func TestSyncSources(t *testing.T) {
	want := []SyncSource{SyncSourceUI, SyncSourceCLI, SyncSourceLaunch}
	if got := SyncSources(); !reflect.DeepEqual(got, want) {
		t.Fatalf("sources = %v", got)
	}
}

func putSyncState(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, "mnt", "SDCARD", "States", "GBA", "mgba", "game1", name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func onlyLine(t *testing.T, raw json.RawMessage) json.RawMessage {
	t.Helper()
	lines := items(t, field(t, raw, "lines"))
	if len(lines) != 1 {
		t.Fatalf("lines = %s", raw)
	}
	return lines[0]
}

func TestSyncRunAcceptsGames(t *testing.T) {
	s, _ := syncedServer(t)
	args := fmt.Sprintf(`{"game_id":1,"games":{%q:{"emulator":"retroarch","emulator_version":%q,"core":"mgba","core_version":%q,"is_hardcore":true},"/nowhere/else.gba":{"core":"dsperate"},"":{}}}`,
		syncRomPath, strings.Repeat("é", 100), strings.Repeat("v", 100))
	line := onlyLine(t, mustOK(t, s, "sync.run", args))
	if string(field(t, line, "core")) != `"mgba"` || string(field(t, line, "outcome")) != `"done"` {
		t.Fatalf("line = %s", line)
	}
	chs := items(t, field(t, mustOK(t, s, "sync.channels", `{"game_id":1}`), "channels"))
	if len(chs) != 1 || string(field(t, chs[0], "is_hardcore")) != "true" {
		t.Fatalf("channels = %s", chs)
	}
	long := strings.Repeat("c", 50)
	mustOK(t, s, "sync.run", fmt.Sprintf(`{"game_id":1,"dry_run":true,"games":{%q:{"emulator":%q,"core":%q}}}`, syncRomPath, long, long))
}

func TestSyncRunRejectsMalformedGames(t *testing.T) {
	s, _ := syncedServer(t)
	long, longer := strings.Repeat("c", 51), strings.Repeat("v", 101)
	cases := []struct{ field, value string }{
		{"emulator", "retro:arch"},
		{"core", "m:gba"},
		{"emulator", long},
		{"core", long},
		{"emulator_version", longer},
		{"core_version", longer},
	}
	methods := map[string]string{
		"sync.run":            `"game_id":1`,
		"sync.resolve":        `"game_id":1,"choice":"keep_local"`,
		"sync.choose_channel": `"game_id":1,"channel_id":""`,
	}
	for method, rest := range methods {
		for _, c := range cases {
			raw := callRaw(t, s, method, []byte(fmt.Sprintf(`{%s,"games":{%q:{%q:%q}}}`, rest, syncRomPath, c.field, c.value)), nil)
			noResult(t, raw, CodeBadRequest)
			msg := decode(t, raw).Error.Message
			if !strings.Contains(msg, syncRomPath) || !strings.Contains(msg, c.field+" ") {
				t.Fatalf("%s %s: message = %q", method, c.field, msg)
			}
		}
	}
	noResult(t, callRaw(t, s, "sync.run", []byte(`{"games":{"/x.gba":{"cores":"mgba"}}}`), nil), CodeBadRequest)
}

func TestSyncResolveAndChooseAcceptGames(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	seedConflict(t, srv, []byte("server save"))
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	games := fmt.Sprintf(`"games":{%q:{"core":"mgba"}}`, syncRomPath)
	line := onlyLine(t, mustOK(t, s, "sync.resolve", `{"game_id":1,"choice":"keep_local",`+games+`}`))
	if string(field(t, line, "core")) != `"mgba"` || string(field(t, line, "outcome")) != `"done"` {
		t.Fatalf("resolve line = %s", line)
	}
	s, _ = syncedServer(t)
	mustOK(t, s, "sync.run", `{"game_id":1}`)
	line = onlyLine(t, mustOK(t, s, "sync.choose_channel", `{"game_id":1,"channel_id":"",`+games+`}`))
	if string(field(t, line, "core")) != `"mgba"` {
		t.Fatalf("choose line = %s", line)
	}
}

func TestSyncLineCarriesStates(t *testing.T) {
	s, root := syncedServer(t)
	putSyncState(t, root, "resume.state", "auto state")
	games := fmt.Sprintf(`"games":{%q:{"core":"mgba"}}`, syncRomPath)
	rep := mustOK(t, s, "sync.run", `{"game_id":1,`+games+`}`)
	line := onlyLine(t, rep)
	wantKeys(t, "line", line, syncLineKeys...)
	states := field(t, line, "states")
	wantEachKeys(t, "state", states, 1, "slot", "local_hash", "server_hash", "action", "path")
	st := items(t, states)[0]
	if string(field(t, st, "slot")) != `"auto"` || string(field(t, st, "path")) != `"/mnt/SDCARD/States/GBA/mgba/game1/resume.state"` {
		t.Fatalf("state = %s", st)
	}
	run := mustOK(t, s, "sync.history_run", fmt.Sprintf(`{"id":%s}`, field(t, rep, "run_id")))
	if got := string(field(t, onlyLine(t, run), "states")); got != string(states) {
		t.Fatalf("history states = %s, want %s", got, states)
	}
}

func TestSyncGamesReachThePushedSave(t *testing.T) {
	s, _, srv := syncedServerWith(t)
	mustOK(t, s, "sync.run", fmt.Sprintf(`{"game_id":1,"games":{%q:{"emulator":"the-emulator","emulator_version":"1.1","core":"mgba","core_version":"2.2"}}}`, syncRomPath))
	var got romm.SnapshotSave
	srv.Mutate(func() {
		if len(srv.Channels) == 1 && srv.Channels[0].Current != nil && srv.Channels[0].Current.Save != nil {
			got = *srv.Channels[0].Current.Save
		}
	})
	if got.Emulator != "the-emulator" || got.EmulatorVersion != "1.1" || got.Core != "mgba" || got.CoreVersion != "2.2" {
		t.Fatalf("save = %+v", got)
	}
}
