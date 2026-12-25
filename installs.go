package grout

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/installs"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const capabilityRemoteInstall = "remote_install"

var (
	errInstallsRunning = errors.New("an install watch or check is running")
	errSignedOut       = errors.New("signed out while installs were running")
	errSignInChanged   = errors.New("the RomM host or sign-in changed while installs were running")
)

type InstallsOptions struct {
	Mode           installs.Mode
	ActiveSeconds  int
	IdleMaxSeconds int
}

type installState struct {
	busy    atomic.Bool
	marked  atomic.Pointer[string]
	handler *installs.Handler
	session atomic.Pointer[installSession]
	watcher atomic.Pointer[installs.Watcher]
}

type signIn struct {
	url      string
	token    string
	deviceID string
	insecure bool
}

func signInOf(cfg *config.Config) signIn {
	if len(cfg.Hosts) == 0 {
		return signIn{}
	}
	h := cfg.Hosts[0]
	return signIn{url: h.URL(), token: h.Token, deviceID: h.DeviceID, insecure: h.InsecureSkipVerify}
}

type installSession struct {
	g        *Grout
	client   *romm.Client
	signIn   signIn
	cancel   context.CancelCauseFunc
	deviceID string
	mu       sync.Mutex
	updates  func(installs.Update)
	online   func(bool, installs.Via)
	progress func(library.Progress)
}

func (g *Grout) WatchInstalls(ctx context.Context, o InstallsOptions, updates func(installs.Update), online func(bool, installs.Via), progress func(library.Progress)) error {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	if err := o.validate(); err != nil {
		return err
	}
	ctx, s, stop, err := g.startInstalls(ctx, updates, online, progress)
	if err != nil {
		return err
	}
	defer stop()
	now := g.installsNow
	if now == nil {
		now = time.Now
	}
	cfg := installs.WatchConfig{
		Mode:    o.Mode,
		Active:  time.Duration(o.ActiveSeconds) * time.Second,
		IdleMax: time.Duration(o.IdleMaxSeconds) * time.Second,
		Claim:   s.claim,
		Handler: g.installHandler(),
		Online:  s.onlineFunc(),
		Now:     now,
		After:   time.After,
	}
	if cfg.Mode == "" {
		cfg.Mode = installs.ModeAdaptive
	}
	if cfg.Mode == installs.ModeLive {
		cfg.Socket = s.socket
	}
	w := installs.NewWatcher(cfg)
	g.inst.watcher.Store(w)
	defer g.inst.watcher.Store(nil)
	return installsEnded(ctx, w.Run(ctx))
}

func (g *Grout) CheckInstalls(ctx context.Context, updates func(installs.Update), progress func(library.Progress)) error {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return err
	}
	defer end()
	ctx, s, stop, err := g.startInstalls(ctx, updates, nil, progress)
	if err != nil {
		return err
	}
	defer stop()
	return installsEnded(ctx, installs.Check(ctx, s.claim, g.installHandler()))
}

func installsEnded(ctx context.Context, err error) error {
	var e *Error
	if cause := context.Cause(ctx); ctx.Err() != nil && errors.As(cause, &e) {
		return cause
	}
	return classify(ctx, err, CodeInternal)
}

func (g *Grout) installsSettingsChanged(cfg *config.Config) {
	s := g.inst.session.Load()
	if s == nil || signInOf(cfg) == s.signIn {
		return
	}
	if requireToken(cfg) != nil || cfg.Hosts[0].DeviceID == "" {
		s.cancel(newError(CodeNotConfigured, errSignedOut))
		return
	}
	s.cancel(newError(CodeCancelled, errSignInChanged))
}

func (g *Grout) InstallsActivity() {
	if w := g.inst.watcher.Load(); w != nil {
		w.Input()
	}
}

func (g *Grout) warmInstalls() {
	if w := g.inst.watcher.Load(); w != nil {
		w.Warm()
	}
}

func (g *Grout) freeInstalls() {
	if w := g.inst.watcher.Load(); w != nil {
		w.Free()
	}
}

func (o InstallsOptions) validate() error {
	switch o.Mode {
	case "", installs.ModeLive, installs.ModeAdaptive:
	default:
		return newError(CodeBadRequest, fmt.Errorf("unknown install watch mode %q", o.Mode))
	}
	if o.ActiveSeconds < 0 || o.IdleMaxSeconds < 0 {
		return newError(CodeBadRequest, errors.New("install watch seconds must not be negative"))
	}
	return nil
}

func (g *Grout) startInstalls(ctx context.Context, updates func(installs.Update), online func(bool, installs.Via), progress func(library.Progress)) (context.Context, *installSession, func(), error) {
	cfg, _ := g.settings()
	if err := requireToken(cfg); err != nil {
		return nil, nil, nil, err
	}
	deviceID := cfg.Hosts[0].DeviceID
	if deviceID == "" {
		return nil, nil, nil, newError(CodeNotConfigured, errNoDevice)
	}
	if !g.inst.busy.CompareAndSwap(false, true) {
		return nil, nil, nil, newError(CodeBusy, errInstallsRunning)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	s := &installSession{
		g:        g,
		client:   g.newClient(cfg),
		signIn:   signInOf(cfg),
		cancel:   cancel,
		deviceID: deviceID,
		updates:  updates,
		online:   online,
		progress: progress,
	}
	g.inst.session.Store(s)
	stop := func() {
		g.inst.session.Store(nil)
		cancel(nil)
		g.inst.busy.Store(false)
	}
	cur, _ := g.settings()
	g.installsSettingsChanged(cur)
	if err := g.markRemoteInstall(ctx, s); err != nil {
		stop()
		return nil, nil, nil, err
	}
	return ctx, s, stop, nil
}

func (g *Grout) markRemoteInstall(ctx context.Context, s *installSession) error {
	key := s.signIn.url + " " + s.deviceID
	if m := g.inst.marked.Load(); m != nil && *m == key {
		return nil
	}
	d, err := s.client.Device(ctx, s.deviceID)
	if err == nil {
		if d.Capabilities[capabilityRemoteInstall] {
			g.inst.marked.Store(&key)
			return nil
		}
		caps := maps.Clone(d.Capabilities)
		if caps == nil {
			caps = map[string]bool{}
		}
		caps[capabilityRemoteInstall] = true
		err = s.client.UpdateDevice(ctx, s.deviceID, romm.DeviceUpdate{Capabilities: caps})
		if err == nil {
			g.inst.marked.Store(&key)
			return nil
		}
	}
	if ctx.Err() != nil || romm.IsUnauthorized(err) {
		return classify(ctx, err, CodeInternal)
	}
	g.log.Warn("could not mark the device for remote installs", "device", s.deviceID, "err", err)
	return nil
}

func (g *Grout) installHandler() *installs.Handler {
	if g.inst.handler == nil {
		g.inst.handler = installs.NewHandler(installs.Deps{
			Lookup:         g.lookupInstall,
			Download:       g.downloadInstall,
			Report:         g.reportInstall,
			MultiFileGames: g.Firmware().MultiFileGames(),
			Classify:       installFailure,
		}, g.installUpdate)
	}
	return g.inst.handler
}

func (s *installSession) call(fn func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.g.enterCallback()
	defer s.g.exitCallback()
	fn()
}

func (s *installSession) onlineFunc() func(bool, installs.Via) {
	if s.online == nil {
		return nil
	}
	return func(on bool, via installs.Via) {
		s.call(func() { s.online(on, via) })
	}
}

func (s *installSession) progressFunc() func(library.Progress) {
	if s.progress == nil {
		return nil
	}
	return func(p library.Progress) {
		s.call(func() { s.progress(p) })
	}
}

func (s *installSession) claim(ctx context.Context) ([]romm.InstallRequest, error) {
	reqs, err := s.client.ClaimInstalls(ctx, s.deviceID)
	if romm.IsNotFound(err) {
		return nil, newError(CodeInstallsDisabled, err)
	}
	return reqs, err
}

func (s *installSession) socket(ctx context.Context, events func(romm.SocketEvent)) error {
	return s.client.DeviceSocket(ctx, s.client.Token(), events)
}

func (g *Grout) installUpdate(u installs.Update) {
	s := g.inst.session.Load()
	if s == nil || s.updates == nil {
		return
	}
	s.call(func() { s.updates(u) })
}

func (g *Grout) lookupInstall(ctx context.Context, r romm.InstallRequest) (installs.Game, error) {
	s := g.inst.session.Load()
	game := installs.Game{ID: r.RomID}
	d, err := s.client.RomDetail(ctx, r.RomID)
	if err != nil {
		return game, err
	}
	game.Name = d.DisplayName()
	cfg, _ := g.settings()
	lib := g.libraryWith(cfg, s.client, g.Firmware())
	if err := lib.EnsureGame(ctx, d.Rom); err != nil {
		return game, err
	}
	info, err := lib.FetchInfo(ctx, r.RomID)
	if err != nil {
		return game, err
	}
	game.Platform = info.Platform.Name
	game.PlatformSlug = info.Platform.Slug
	game.Kind = info.Kind
	game.Supported = len(lib.Firmware.RomDirs(info.Platform.Slug)) > 0
	game.FileNames = make(map[int]string, len(info.Files))
	for _, f := range info.Files {
		game.FileNames[f.ID] = f.FileName
	}
	if !game.Supported {
		return game, nil
	}
	game.LaunchPath, err = installed(ctx, lib, info, r.FileIDs)
	game.Installed = game.LaunchPath != ""
	return game, err
}

func installed(ctx context.Context, lib *library.Library, info library.FetchInfo, fileIDs []int) (string, error) {
	d, ok, err := lib.Downloaded(ctx, info.GameID)
	if err != nil {
		return "", err
	}
	if ok && d.LaunchPath != "" {
		if _, err := lib.Firmware.Host.Stat(d.LaunchPath); err == nil {
			return d.LaunchPath, nil
		}
	}
	if info.Kind == library.KindMulti {
		return "", nil
	}
	name := chosenFileName(info.Files, fileIDs)
	if name == "" {
		return "", nil
	}
	return lib.OnCardByName(ctx, info.GameID, name)
}

func chosenFileName(files []library.GameFile, ids []int) string {
	for _, id := range ids {
		for _, f := range files {
			if f.ID == id {
				return f.FileName
			}
		}
	}
	if len(files) == 0 {
		return ""
	}
	return files[0].FileName
}

func (g *Grout) downloadInstall(ctx context.Context, gameID, fileID int, _ func(library.Progress)) (installs.Placement, error) {
	s := g.inst.session.Load()
	release, err := g.holdFetch(gameKey(gameID), false)
	if err != nil {
		return installs.Placement{}, err
	}
	defer release()
	res, err := g.fetchGame(ctx, gameID, fileID, s.progressFunc())
	if err != nil {
		return installs.Placement{}, err
	}
	return installs.Placement{LaunchPath: res.LaunchPath, Placed: res.Placed}, nil
}

func (g *Grout) reportInstall(ctx context.Context, requestID string, status romm.InstallStatus, reason string) error {
	s := g.inst.session.Load()
	return s.client.ReportInstall(ctx, s.deviceID, requestID, status, reason)
}

func installFailure(err error) installs.Failure {
	var e *Error
	if !errors.As(err, &e) {
		err = fetchError(context.Background(), err)
		if !errors.As(err, &e) {
			return installs.FailTransient
		}
	}
	if errors.Is(err, romm.ErrNotRomm) {
		return installs.FailOffline
	}
	if dbLocked(err) {
		return installs.FailBusy
	}
	switch e.Code {
	case CodeUnauthorized, CodeForbidden, CodeNotConfigured:
		return installs.FailFatal
	case CodeBusy:
		return installs.FailBusy
	case CodeCancelled, CodeRateLimited:
		return installs.FailOffline
	case CodeServerUnreachable:
		if brokeOff(err) {
			return installs.FailTransient
		}
		return installs.FailOffline
	case CodeMissingOnServer:
		return installs.FailGone
	case CodeBadRequest:
		if errors.Is(err, fetch.ErrNoFiles) {
			return installs.FailGone
		}
		return installs.FailStorage
	case CodeStorage:
		if errors.Is(err, syscall.ENOSPC) {
			return installs.FailFull
		}
		return installs.FailStorage
	case CodeBadArchive:
		return installs.FailDamaged
	}
	return installs.FailTransient
}

func brokeOff(err error) bool {
	var status *romm.StatusError
	var urlErr *url.Error
	return errors.As(err, &status) || !errors.As(err, &urlErr)
}
