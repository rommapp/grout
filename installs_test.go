package grout

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"path"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/installs"
	"github.com/rommapp/grout/core/romm"
)

const testDevice = "dev-1"

const claimPath = "/api/devices/" + testDevice + "/installs/claim"

func newInstallEnv(t *testing.T, refresh bool) *fetchEnv {
	t.Helper()
	srv := fetchServer(t)
	h := rootedHost(t)
	g := open(t, Options{DataDir: t.TempDir(), FirmwareID: "testfw", Host: h})
	if err := g.SetHost(config.Host{RootURI: srv.URL(), Token: "t", DeviceID: testDevice}); err != nil {
		t.Fatal(err)
	}
	if err := g.SetDirectoryMapping("gba", &config.DirectoryMapping{RomMSlug: "gba"}); err != nil {
		t.Fatal(err)
	}
	if refresh {
		if _, err := g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
			t.Fatal(err)
		}
	}
	return &fetchEnv{g: g, srv: srv, w: h}
}

type updateLog struct {
	mu      sync.Mutex
	updates []installs.Update
	changed chan struct{}
}

func newUpdateLog() *updateLog {
	return &updateLog{changed: make(chan struct{}, 1)}
}

func (l *updateLog) add(u installs.Update) {
	l.mu.Lock()
	l.updates = append(l.updates, u)
	l.mu.Unlock()
	select {
	case l.changed <- struct{}{}:
	default:
	}
}

func (l *updateLog) has(s installs.State) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, u := range l.updates {
		if u.State == s {
			return true
		}
	}
	return false
}

func (l *updateLog) last(t *testing.T, s installs.State) installs.Update {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.updates) - 1; i >= 0; i-- {
		if l.updates[i].State == s {
			return l.updates[i]
		}
	}
	t.Fatalf("no %s update in %+v", s, l.updates)
	return installs.Update{}
}

func (l *updateLog) wait(t *testing.T, s installs.State) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !l.has(s) {
		select {
		case <-l.changed:
		case <-deadline:
			t.Fatalf("no %s update", s)
		}
	}
}

func eventually(t *testing.T, within time.Duration, ok func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(within)
	for time.Now().Before(deadline) {
		if ok() {
			return true
		}
		time.Sleep(5 * time.Millisecond)
	}
	return ok()
}

type watchRun struct {
	cancel context.CancelFunc
	done   chan error
	online chan bool
}

func startWatch(t *testing.T, g *Grout, o InstallsOptions, log *updateLog) *watchRun {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	w := &watchRun{cancel: cancel, done: make(chan error, 1), online: make(chan bool, 16)}
	go func() {
		w.done <- g.WatchInstalls(ctx, o, log.add, func(on bool, _ installs.Via) {
			select {
			case w.online <- on:
			default:
			}
		}, nil)
	}()
	t.Cleanup(func() { w.stop(t) })
	select {
	case on := <-w.online:
		if !on {
			t.Fatal("watch is offline")
		}
	case err := <-w.done:
		t.Fatalf("watch ended: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("watch never claimed")
	}
	return w
}

func (w *watchRun) stop(t *testing.T) {
	t.Helper()
	w.cancel()
	select {
	case err, ok := <-w.done:
		if ok {
			close(w.done)
			wantCode(t, err, CodeCancelled)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not stop")
	}
}

func wantReports(t *testing.T, e *fetchEnv, want ...installReport) {
	t.Helper()
	var got []installReport
	for _, r := range e.srv.Reports() {
		got = append(got, installReport{r.RequestID, r.Status, r.Reason})
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("reports = %+v, want %+v", got, want)
	}
}

type installReport struct {
	ID     string
	Status romm.InstallStatus
	Reason string
}

func TestCheckSetsCapabilityMerged(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.SetDeviceCapabilities(testDevice, map[string]bool{"other": true})
	ctx := context.Background()
	if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"other": true, "remote_install": true}
	if got := e.srv.DeviceCapabilities(testDevice); !reflect.DeepEqual(got, want) {
		t.Fatalf("capabilities = %v, want %v", got, want)
	}
	puts := 0
	for _, r := range e.srv.DeviceRequests() {
		if r.Method == "PUT" {
			puts++
		}
	}
	if puts != 1 {
		t.Fatalf("device updates = %d, want 1", puts)
	}
}

func TestCheckSkipsUpdateWhenCapabilitySet(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.SetDeviceCapabilities(testDevice, map[string]bool{"remote_install": true})
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(e.srv.DeviceRequests()); n != 0 {
		t.Fatalf("device updates = %d, want 0", n)
	}
}

func TestCheckInstallsGameNotInLibrary(t *testing.T) {
	e := newInstallEnv(t, false)
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	if err := e.g.CheckInstalls(context.Background(), log.add, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallDone, ""})
	if got := string(e.read(t, path.Join(e.romDir(t), "game1.gba"))); got != "rom data 1" {
		t.Fatalf("rom = %q", got)
	}
	rom := path.Join(e.romDir(t), "game1.gba")
	if u := log.last(t, installs.StateDone); u.LaunchPath != rom || !slices.Contains(u.Placed, rom) {
		t.Fatalf("done update = %+v, want launch and placed %s", u, rom)
	}
}

func TestCheckInstallsNewFileOfStaleGame(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.Mutate(func() {
		r := &e.srv.Roms[0]
		r.FSName, r.FSNameNoExt = "game1-v2.gba", "game1-v2"
		r.Files = []romm.RomFile{{ID: 201, FileName: "game1-v2.gba", FileSizeBytes: int64(len(e.srv.Content[1]))}}
	})
	id := e.srv.QueueInstall(testDevice, 1, []int{201})
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallDone, ""})
	if got := string(e.read(t, path.Join(e.romDir(t), "game1-v2.gba"))); got != "rom data 1" {
		t.Fatalf("rom = %q", got)
	}
}

func TestCheckAlreadyInstalled(t *testing.T) {
	e := newInstallEnv(t, true)
	res, err := e.g.FetchGame(context.Background(), 1, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	if err := e.g.CheckInstalls(context.Background(), log.add, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallAlreadyInstalled, ""})
	if u := log.last(t, installs.StateAlreadyInstalled); u.LaunchPath != res.LaunchPath || u.Placed != nil {
		t.Fatalf("already installed update = %+v, want launch %s", u, res.LaunchPath)
	}
}

func TestCheckAlreadyInstalledByName(t *testing.T) {
	e := newInstallEnv(t, false)
	rom := path.Join(e.romDir(t), "game1.gba")
	e.write(t, rom, []byte("placed by hand"))
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	if err := e.g.CheckInstalls(context.Background(), log.add, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallAlreadyInstalled, ""})
	if u := log.last(t, installs.StateAlreadyInstalled); u.LaunchPath != rom {
		t.Fatalf("already installed update = %+v, want launch %s", u, rom)
	}
}

func TestCheckUnsupportedPlatform(t *testing.T) {
	e := newInstallEnv(t, false)
	e.srv.Mutate(func() {
		e.srv.Platforms = append(e.srv.Platforms, romm.Platform{ID: 2, Slug: "nds", FSSlug: "nds", Name: "Nintendo DS", RomCount: 1, UpdatedAt: e.srv.Platforms[0].UpdatedAt})
		e.srv.Roms = append(e.srv.Roms, romm.Rom{ID: 3, PlatformID: 2, Name: "game 3", FSName: "game3.nds", FSNameNoExt: "game3", FSExtension: "nds", HasSimpleSingleFile: true,
			Files: []romm.RomFile{{ID: 103, FileName: "game3.nds", FileSizeBytes: 3}}})
	})
	id := e.srv.QueueInstall(testDevice, 3, []int{103})
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallFailed, "This device does not support Nintendo DS"})
}

func TestCheckGoneFromServer(t *testing.T) {
	e := newInstallEnv(t, false)
	id := e.srv.QueueInstall(testDevice, 99, nil)
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallFailed, "Game is gone from the server"})
}

func TestCheckDisabled(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.SetInstallsEnabled(false)
	wantCode(t, e.g.CheckInstalls(context.Background(), nil, nil), CodeInstallsDisabled)
}

func TestCheckUnauthorized(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.RejectToken("t")
	wantCode(t, e.g.CheckInstalls(context.Background(), nil, nil), CodeUnauthorized)
}

func TestCheckForbidden(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.SetPathStatus(claimPath, 403)
	wantCode(t, e.g.CheckInstalls(context.Background(), nil, nil), CodeForbidden)
}

func TestCheckNeedsDevice(t *testing.T) {
	e := newFetchEnv(t, "testfw")
	before := len(e.srv.Calls())
	wantCode(t, e.g.CheckInstalls(context.Background(), nil, nil), CodeNotConfigured)
	if n := len(e.srv.Calls()); n != before {
		t.Fatalf("calls = %d, want %d", n, before)
	}
}

func TestCheckMarksEachDevice(t *testing.T) {
	e := newInstallEnv(t, true)
	ctx := context.Background()
	if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := e.g.SetHost(config.Host{RootURI: e.srv.URL(), Token: "t2", DeviceID: "dev-2"}); err != nil {
		t.Fatal(err)
	}
	if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{testDevice, "dev-2"} {
		if !e.srv.DeviceCapabilities(id)["remote_install"] {
			t.Fatalf("device %s not marked", id)
		}
	}
}

func TestCheckCapabilityFailureIsRetried(t *testing.T) {
	e := newInstallEnv(t, true)
	devicePath := "/api/devices/" + testDevice
	e.srv.SetPathStatus(devicePath, 500)
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	e.srv.SetPathStatus(devicePath, 0)
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	if !e.srv.DeviceCapabilities(testDevice)["remote_install"] {
		t.Fatal("capability not set after retry")
	}
}

func TestWatchBusyTwice(t *testing.T) {
	e := newInstallEnv(t, true)
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	wantCode(t, e.g.WatchInstalls(context.Background(), InstallsOptions{}, nil, nil, nil), CodeBusy)
	wantCode(t, e.g.CheckInstalls(context.Background(), nil, nil), CodeBusy)
}

func TestWatchBadMode(t *testing.T) {
	e := newInstallEnv(t, true)
	wantCode(t, e.g.WatchInstalls(context.Background(), InstallsOptions{Mode: "sometimes"}, nil, nil, nil), CodeBadRequest)
}

func TestWatchWaitsForRefresh(t *testing.T) {
	e := newInstallEnv(t, true)
	gt := block(t, e.srv)
	ctx := context.Background()
	done := refreshAsync(e.g, ctx)
	<-gt.entered
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, log)
	log.wait(t, installs.StateDownloading)
	time.Sleep(100 * time.Millisecond)
	wantReports(t, e)
	gt.unblock()
	if out := <-done; out.err != nil {
		t.Fatal(out.err)
	}
	log.wait(t, installs.StateDone)
	wantReports(t, e, installReport{id, romm.InstallDone, ""})
	if _, err := e.w.Stat(path.Join(e.romDir(t), "game1.gba")); errors.Is(err, fs.ErrNotExist) {
		t.Fatal("rom not placed")
	}
}

func TestWatchInstallsQueuedLater(t *testing.T) {
	e := newInstallEnv(t, true)
	log := newUpdateLog()
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive, ActiveSeconds: 1, IdleMaxSeconds: 1}, log)
	id := e.srv.QueueInstall(testDevice, 2, []int{102})
	e.g.InstallsActivity()
	log.wait(t, installs.StateDone)
	wantReports(t, e, installReport{id, romm.InstallDone, ""})
}

func TestRideAlongClaims(t *testing.T) {
	e := newInstallEnv(t, true)
	clock := &shiftClock{}
	e.g.installsNow = clock.now
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	clock.shift(31 * time.Second)
	before := len(e.srv.CallsTo(claimPath))
	if _, err := e.g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !eventually(t, time.Second, func() bool { return len(e.srv.CallsTo(claimPath)) > before }) {
		t.Fatal("no claim after refresh")
	}
}

func TestRideAlongQuietAfterClaim(t *testing.T) {
	e := newInstallEnv(t, true)
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	before := len(e.srv.CallsTo(claimPath))
	if _, err := e.g.Refresh(context.Background(), RefreshOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if n := len(e.srv.CallsTo(claimPath)); n != before {
		t.Fatalf("claims = %d, want %d", n, before)
	}
}

type shiftClock struct {
	mu     sync.Mutex
	offset time.Duration
}

func (c *shiftClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return time.Now().Add(c.offset)
}

func (c *shiftClock) shift(d time.Duration) {
	c.mu.Lock()
	c.offset += d
	c.mu.Unlock()
}

func sqliteBusy(t *testing.T) error {
	t.Helper()
	dsn := "file:" + filepath.Join(t.TempDir(), "busy.db") + "?_pragma=busy_timeout(0)"
	open := func() *sql.DB {
		db, err := sql.Open("sqlite", dsn)
		if err != nil {
			t.Fatal(err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { db.Close() })
		return db
	}
	a, b := open(), open()
	if _, err := a.Exec(`CREATE TABLE t (x INTEGER)`); err != nil {
		t.Fatal(err)
	}
	tx, err := a.Begin()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	if _, err := tx.Exec(`INSERT INTO t VALUES (1)`); err != nil {
		t.Fatal(err)
	}
	_, err = b.Exec(`INSERT INTO t VALUES (2)`)
	if !dbLocked(err) {
		t.Fatalf("err = %v, want SQLITE_BUSY", err)
	}
	return err
}

func TestInstallFailureClasses(t *testing.T) {
	busy := sqliteBusy(t)
	dial := &url.Error{Op: "Get", URL: "http://x", Err: &net.OpError{Op: "dial", Err: syscall.ECONNREFUSED}}
	for name, tc := range map[string]struct {
		err  error
		want installs.Failure
	}{
		"busy":             {newError(CodeBusy, errBusy), installs.FailBusy},
		"sqlite busy":      {fmt.Errorf("storing game 1: %w", busy), installs.FailBusy},
		"sqlite busy code": {newError(CodeStorage, busy), installs.FailBusy},
		"dial":             {dial, installs.FailOffline},
		"dial wrapped":     {newError(CodeServerUnreachable, dial), installs.FailOffline},
		"server error":     {&romm.StatusError{Code: 502}, installs.FailTransient},
		"fetch 5xx":        {fetchError(context.Background(), &romm.StatusError{Code: 500}), installs.FailTransient},
		"broken transfer":  {fetchError(context.Background(), fmt.Errorf("reading: %w", io.ErrUnexpectedEOF)), installs.FailTransient},
		"reset mid body":   {&net.OpError{Op: "read", Err: syscall.ECONNRESET}, installs.FailTransient},
		"detail gone":      {&romm.StatusError{Code: 404}, installs.FailGone},
		"missing":          {newError(CodeMissingOnServer, errors.New("x")), installs.FailGone},
		"no files":         {fetchError(context.Background(), fetch.ErrNoFiles), installs.FailGone},
		"full":             {fetchError(context.Background(), fmt.Errorf("writing: %w", syscall.ENOSPC)), installs.FailFull},
		"storage":          {fetchError(context.Background(), &fs.PathError{Op: "open", Path: "/x", Err: syscall.EACCES}), installs.FailStorage},
		"damaged":          {fetchError(context.Background(), fetch.ErrUnsafeArchive), installs.FailDamaged},
		"not romm":         {fmt.Errorf("heartbeat: %w", romm.ErrNotRomm), installs.FailOffline},
		"not romm coded":   {newError(CodeServerUnreachable, romm.ErrNotRomm), installs.FailOffline},
		"plain":            {errors.New("platform 5 is not on the server"), installs.FailTransient},
		"internal":         {newError(CodeInternal, errors.New("boom")), installs.FailTransient},
		"sqlite gone":      {fetchError(context.Background(), &fs.PathError{Op: "write", Path: "/db", Err: syscall.EIO}), installs.FailStorage},
		"unauthorized":     {&romm.StatusError{Code: 401}, installs.FailFatal},
		"forbidden":        {newError(CodeForbidden, &romm.StatusError{Code: 403}), installs.FailFatal},
		"not configured":   {newError(CodeNotConfigured, errNoToken), installs.FailFatal},
	} {
		t.Run(name, func(t *testing.T) {
			if got := installFailure(tc.err); got != tc.want {
				t.Fatalf("failure = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestCheckMissingPlatformRetriesThenFails(t *testing.T) {
	e := newInstallEnv(t, false)
	e.srv.Mutate(func() {
		e.srv.Roms = append(e.srv.Roms, romm.Rom{ID: 4, PlatformID: 5, Name: "game 4", FSName: "game4.gba", FSNameNoExt: "game4", FSExtension: "gba", HasSimpleSingleFile: true,
			Files: []romm.RomFile{{ID: 104, FileName: "game4.gba", FileSizeBytes: 3}}})
	})
	id := e.srv.QueueInstall(testDevice, 4, []int{104})
	ctx := context.Background()
	for range 2 {
		if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
			t.Fatal(err)
		}
		wantReports(t, e)
	}
	if err := e.g.CheckInstalls(ctx, nil, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallFailed, "Download kept failing"})
}

func TestWatchRetriesAfterSameGameFetch(t *testing.T) {
	e := newInstallEnv(t, true)
	gt := e.hold(t, 1)
	fetched := fetchAsync(e.g, 1)
	<-gt.entered
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, log)
	log.wait(t, installs.StateDownloading)
	time.Sleep(100 * time.Millisecond)
	wantReports(t, e)
	gt.unblock()
	if out := <-fetched; out.err != nil {
		t.Fatal(out.err)
	}
	if !eventually(t, 2*time.Second, func() bool { return len(e.srv.Reports()) > 0 }) {
		t.Fatal("no report after the fetch ended")
	}
	wantReports(t, e, installReport{id, romm.InstallAlreadyInstalled, ""})
}

func (w *watchRun) ended(t *testing.T) error {
	t.Helper()
	select {
	case err := <-w.done:
		close(w.done)
		return err
	case <-time.After(5 * time.Second):
		t.Fatal("watch did not end")
		return nil
	}
}

func TestWatchEndsOnLogout(t *testing.T) {
	e := newInstallEnv(t, true)
	w := startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	if err := e.g.Logout(); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.ended(t), CodeNotConfigured)
}

func TestWatchEndsOnSignInChange(t *testing.T) {
	e := newInstallEnv(t, true)
	w := startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	if err := e.g.SetHost(config.Host{RootURI: e.srv.URL(), Token: "t2", DeviceID: "dev-2"}); err != nil {
		t.Fatal(err)
	}
	wantCode(t, w.ended(t), CodeCancelled)
}

func TestWatchKeepsRunningOnOtherSettings(t *testing.T) {
	e := newInstallEnv(t, true)
	w := startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, newUpdateLog())
	if err := e.g.SetDirectoryMapping("gba", &config.DirectoryMapping{RomMSlug: "gba"}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-w.done:
		t.Fatalf("watch ended: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestCheckEndsOnLogout(t *testing.T) {
	e := newInstallEnv(t, true)
	gt := e.hold(t, 1)
	e.srv.QueueInstall(testDevice, 1, []int{101})
	done := make(chan error, 1)
	go func() { done <- e.g.CheckInstalls(context.Background(), nil, nil) }()
	<-gt.entered
	if err := e.g.Logout(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		wantCode(t, err, CodeNotConfigured)
	case <-time.After(5 * time.Second):
		t.Fatal("check did not end")
	}
	gt.unblock()
	wantReports(t, e)
}

func stagingUnder(t *testing.T, w host.Writable) bool {
	t.Helper()
	root, err := w.Real("/")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), fetch.StagePrefix) {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestWatchCancelMidDownloadLeavesNothing(t *testing.T) {
	e := newInstallEnv(t, true)
	e.srv.SetContentLength(1, 4096)
	t.Cleanup(e.srv.StallContent(1))
	e.srv.QueueInstall(testDevice, 1, []int{101})
	log := newUpdateLog()
	w := startWatch(t, e.g, InstallsOptions{Mode: installs.ModeAdaptive}, log)
	log.wait(t, installs.StateDownloading)
	if !eventually(t, 5*time.Second, func() bool { return stagingUnder(t, e.w) }) {
		t.Fatal("download never started writing")
	}
	w.stop(t)
	noStagingUnder(t, e.w)
	wantReports(t, e)
	for _, s := range []installs.State{installs.StateDone, installs.StateFailed, installs.StateCancelled, installs.StateAlreadyInstalled} {
		if log.has(s) {
			t.Fatalf("final %s update after stopping", s)
		}
	}
}

func TestInstallRunsBesideSync(t *testing.T) {
	e := newInstallEnv(t, true)
	_, release, err := e.g.lockSync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	id := e.srv.QueueInstall(testDevice, 1, []int{101})
	if err := e.g.CheckInstalls(context.Background(), nil, nil); err != nil {
		t.Fatal(err)
	}
	wantReports(t, e, installReport{id, romm.InstallDone, ""})
}
