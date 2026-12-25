package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"time"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/installs"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

type handler func(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error)

type method struct {
	name string
	fn   handler
}

var methods = []method{
	{"status", status},
	{"settings.get", settingsGet},
	{"settings.set_host", settingsSetHost},
	{"settings.set_directory_mapping", settingsSetDirectoryMapping},
	{"library.refresh", libraryRefresh},
	{"library.scan", libraryScan},
	{"library.platforms", libraryPlatforms},
	{"library.games", libraryGames},
	{"library.filter_values", libraryFilterValues},
	{"library.dims", libraryDims},
	{"library.collections", libraryCollections},
	{"library.collection_platforms", libraryCollectionPlatforms},
	{"library.game_state", libraryGameState},
	{"auth.pair_start", authPairStart},
	{"auth.pair_wait", authPairWait},
	{"auth.exchange_code", authExchangeCode},
	{"auth.logout", authLogout},
	{"device.register", deviceRegister},
	{"settings.update", settingsUpdate},
	{"fetch.game", fetchGame},
	{"fetch.art", fetchArt},
	{"fetch.bios", fetchBios},
	{"library.bios", libraryBios},
	{"library.game_files", libraryGameFiles},
	{"gamelist.refresh", gamelistRefresh},
	{"exit_actions.list", exitActionsList},
	{"exit_actions.run", exitActionsRun},
	{"sync.run", syncRun},
	{"sync.legacy", syncLegacy},
	{"sync.resolve", syncResolve},
	{"sync.choose_channel", syncChooseChannel},
	{"sync.channels", syncChannels},
	{"sync.history", syncHistory},
	{"sync.history_run", syncHistoryRun},
	{"sync.conflicts", syncConflicts},
	{"sync.timeline", syncTimeline},
	{"installs.watch", installsWatch},
	{"installs.check", installsCheck},
	{"installs.activity", installsActivity},
}

func Methods() []string {
	out := make([]string, 0, len(methods))
	for _, m := range methods {
		out = append(out, m.name)
	}
	return out
}

func (s *Server) lookup(name string) handler {
	for _, m := range methods {
		if m.name == name {
			return m.fn
		}
	}
	return s.extra[name]
}

func (s *Server) Call(ctx context.Context, method string, args []byte, emit func(Event)) (out []byte) {
	defer func() {
		if r := recover(); r != nil {
			out = encode(Envelope{Error: &ErrorBody{Code: CodeInternal, Message: fmt.Sprintf("internal error in %s: %v", method, r)}})
		}
	}()
	fn := s.lookup(method)
	if fn == nil {
		return failure(nil, badRequest(fmt.Errorf("unknown method %q", method)))
	}
	if ctx == nil {
		ctx = context.Background()
	}
	res, err := fn(ctx, s, args, emit)
	if err != nil {
		return failure(res, err)
	}
	return success(res)
}

func decodeArgs[T any](args []byte) (T, error) {
	return decodeStrict[T](args, "arguments", "argument object")
}

func DecodeOpenOptions(raw []byte) (OpenOptions, error) {
	return decodeStrict[OpenOptions](raw, "options", "options object")
}

func decodeStrict[T any](raw []byte, what, object string) (T, error) {
	var v T
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return v, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&v); err != nil {
		return v, badRequest(fmt.Errorf("invalid %s: %w", what, err))
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return v, badRequest(fmt.Errorf("invalid %s: trailing data after the %s", what, object))
	}
	return v, nil
}

func noArgs(args []byte) error {
	_, err := decodeArgs[struct{}](args)
	return err
}

func progress(emit func(Event)) func(library.Progress) {
	if emit == nil {
		return nil
	}
	return func(p library.Progress) {
		e := Event{Type: EventProgress, Stage: p.Stage, Done: new(p.Done), Total: new(p.Total)}
		if carriesBytes(p) {
			done, total := p.BytesDone, p.BytesTotal
			e.BytesDone, e.BytesTotal = &done, &total
		}
		emit(e)
	}
}

func carriesBytes(p library.Progress) bool {
	switch p.Stage {
	case library.StageDownload:
		return true
	case library.StageBios:
		return p.BytesDone != 0 || p.BytesTotal != 0
	}
	return false
}

func onlineEvent(online bool, via installs.Via) Event {
	return Event{Type: EventInstallsOnline, Online: &online, Via: via}
}

func installEvent(u installs.Update) Event {
	e := Event{Type: EventInstall, RequestID: u.RequestID, GameID: u.GameID, Name: u.Name, Platform: u.Platform, State: u.State, Reason: u.Reason}
	if u.State == installs.StateDone || u.State == installs.StateAlreadyInstalled {
		placed := nonNil(u.Placed)
		e.LaunchPath, e.Placed = u.LaunchPath, &placed
	}
	return e
}

func installUpdates(emit func(Event)) func(installs.Update) {
	if emit == nil {
		return nil
	}
	return func(u installs.Update) { emit(installEvent(u)) }
}

func installsOnline(emit func(Event)) func(bool, installs.Via) {
	if emit == nil {
		return nil
	}
	return func(online bool, via installs.Via) { emit(onlineEvent(online, via)) }
}

func positiveID(name string, id int) error {
	if id <= 0 {
		return badRequest(fmt.Errorf("%s must be a positive integer", name))
	}
	return nil
}

func status(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	st, err := s.g.Status(ctx)
	if err != nil {
		return nil, err
	}
	return toStatus(st), nil
}

func settingsGet(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	return toSettings(s.g.Settings()), nil
}

func settingsSetHost(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[HostArgs](args)
	if err != nil {
		return nil, err
	}
	if err := s.g.SetHost(a.host()); err != nil {
		return nil, err
	}
	return toSettings(s.g.Settings()), nil
}

func settingsSetDirectoryMapping(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[DirectoryMappingArgs](args)
	if err != nil {
		return nil, err
	}
	var m *config.DirectoryMapping
	if a.Enabled {
		m = &config.DirectoryMapping{RomMSlug: a.Slug, RelativePath: a.RelativePath}
	}
	if err := s.g.SetDirectoryMapping(a.FSSlug, m); err != nil {
		return nil, err
	}
	return toSettings(s.g.Settings()), nil
}

func libraryRefresh(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[RefreshArgs](args)
	if err != nil {
		return nil, err
	}
	res, err := s.g.Refresh(ctx, grout.RefreshOptions{Full: a.Full, Scan: a.Scan}, progress(emit))
	if res == nil {
		return nil, err
	}
	return toRefresh(*res), err
}

func libraryScan(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	res, err := s.g.Scan(ctx, progress(emit))
	if err != nil {
		return nil, err
	}
	return toScan(res), nil
}

func libraryPlatforms(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[PlatformsArgs](args)
	if err != nil {
		return nil, err
	}
	ps, err := s.g.Platforms(ctx, a.All)
	if err != nil {
		return nil, err
	}
	return toPlatforms(ps), nil
}

func libraryGames(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[GamesArgs](args)
	if err != nil {
		return nil, err
	}
	if a.Offset < 0 || a.Limit < 0 {
		return nil, badRequest(errors.New("offset and limit must not be negative"))
	}
	q, err := a.GamesQuery.query()
	if err != nil {
		return nil, err
	}
	gs, err := s.g.Games(ctx, q)
	if err != nil {
		return nil, err
	}
	total := len(gs)
	start := min(a.Offset, total)
	end := total
	if a.Limit > 0 {
		end = min(start+a.Limit, total)
	}
	return GamesResult{Total: total, Games: toGames(gs[start:end])}, nil
}

func libraryFilterValues(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[FilterValuesArgs](args)
	if err != nil {
		return nil, err
	}
	q, err := a.Query.query()
	if err != nil {
		return nil, err
	}
	vs, err := s.g.FilterValues(ctx, q, library.Dim(a.Dim))
	if err != nil {
		return nil, err
	}
	return nonNil(vs), nil
}

func libraryDims(_ context.Context, _ *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	dims := library.Dims()
	out := make([]string, 0, len(dims))
	for _, d := range dims {
		out = append(out, string(d))
	}
	return out, nil
}

func libraryCollections(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	rows, err := s.g.Collections(ctx)
	if err != nil {
		return nil, err
	}
	return toCollections(rows), nil
}

func libraryCollectionPlatforms(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[CollectionKey](args)
	if err != nil {
		return nil, err
	}
	k, err := a.key()
	if err != nil {
		return nil, err
	}
	ps, err := s.g.CollectionPlatforms(ctx, k)
	if err != nil {
		return nil, err
	}
	return toPlatforms(ps), nil
}

func libraryGameState(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[GameStateArgs](args)
	if err != nil {
		return nil, err
	}
	st, err := s.g.GameState(ctx, a.GameID)
	if err != nil {
		return nil, err
	}
	return GameStateResult{State: toGameState(st)}, nil
}

func fetchGame(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[FetchGameArgs](args)
	if err != nil {
		return nil, err
	}
	if err := positiveID("game_id", a.GameID); err != nil {
		return nil, err
	}
	if a.FileID < 0 {
		return nil, badRequest(errors.New("file_id must not be negative"))
	}
	res, err := s.g.FetchGame(ctx, a.GameID, a.FileID, progress(emit))
	if err != nil {
		return nil, err
	}
	return normalizeFetchGame(res), nil
}

func normalizeFetchGame(r grout.FetchGameResult) grout.FetchGameResult {
	r.Placed = nonNil(r.Placed)
	r.Art.Written = nonNil(r.Art.Written)
	r.Art.Failed = nonNil(r.Art.Failed)
	r.Gamelist.Written = nonNil(r.Gamelist.Written)
	r.Gamelist.Failed = nonNil(r.Gamelist.Failed)
	return r
}

func fetchArt(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[GameIDArgs](args)
	if err != nil {
		return nil, err
	}
	if err := positiveID("game_id", a.GameID); err != nil {
		return nil, err
	}
	res, err := s.g.FetchArt(ctx, a.GameID, progress(emit))
	if err != nil {
		return nil, err
	}
	res.Written = nonNil(res.Written)
	res.Failed = nonNil(res.Failed)
	res.Gamelist.Written = nonNil(res.Gamelist.Written)
	res.Gamelist.Failed = nonNil(res.Gamelist.Failed)
	return res, nil
}

func gamelistRefresh(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[GamelistRefreshArgs](args)
	if err != nil {
		return nil, err
	}
	if a.PlatformID < 0 {
		return nil, badRequest(errors.New("platform_id must not be negative"))
	}
	res, err := s.g.GamelistRefresh(ctx, a.PlatformID)
	if err != nil {
		return nil, err
	}
	res.Written = nonNil(res.Written)
	res.Failed = nonNil(res.Failed)
	return res, nil
}

func exitActionsList(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[ExitListArgs](args)
	if err != nil {
		return nil, err
	}
	actions, err := s.g.ExitActions(ctx, a.Clear)
	if err != nil {
		return nil, err
	}
	return ExitActionsResult{Actions: nonNil(actions)}, nil
}

func exitActionsRun(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	res, err := s.g.RunExitActions(ctx)
	res.Ran = nonNil(res.Ran)
	res.Failed = nonNil(res.Failed)
	return res, err
}

func fetchBios(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[PlatformIDArgs](args)
	if err != nil {
		return nil, err
	}
	if err := positiveID("platform_id", a.PlatformID); err != nil {
		return nil, err
	}
	files, err := s.g.FetchBios(ctx, a.PlatformID, nil, progress(emit))
	if err != nil {
		return nil, err
	}
	return FetchBiosResult{Files: nonNilBios(files)}, nil
}

func libraryBios(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[PlatformIDArgs](args)
	if err != nil {
		return nil, err
	}
	if err := positiveID("platform_id", a.PlatformID); err != nil {
		return nil, err
	}
	files, err := s.g.LibraryBios(ctx, a.PlatformID)
	if err != nil {
		return nil, err
	}
	return nonNilBios(files), nil
}

func nonNilBios(files []fetch.BiosFile) []fetch.BiosFile {
	files = nonNil(files)
	for i := range files {
		files[i].Paths = nonNil(files[i].Paths)
	}
	return files
}

func libraryGameFiles(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[GameIDArgs](args)
	if err != nil {
		return nil, err
	}
	if err := positiveID("game_id", a.GameID); err != nil {
		return nil, err
	}
	files, err := s.g.GameFiles(ctx, a.GameID)
	if err != nil {
		return nil, err
	}
	return nonNil(files), nil
}

func authPairStart(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[PairStartArgs](args)
	if err != nil {
		return nil, err
	}
	p, err := s.g.PairStart(ctx, a.DeviceName)
	if err != nil {
		return nil, err
	}
	return toPairStart(p), nil
}

func authPairWait(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	r, err := s.g.PairWait(ctx)
	if err != nil {
		return nil, err
	}
	return toPairWait(r), nil
}

func authExchangeCode(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[ExchangeCodeArgs](args)
	if err != nil {
		return nil, err
	}
	r, err := s.g.ExchangeCode(ctx, a.Code)
	if err != nil {
		return nil, err
	}
	return toExchange(r), nil
}

func authLogout(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	if err := s.g.Logout(); err != nil {
		return nil, err
	}
	return toSettings(s.g.Settings()), nil
}

func deviceRegister(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[DeviceRegisterArgs](args)
	if err != nil {
		return nil, err
	}
	d, err := s.g.RegisterDevice(ctx, a.Name)
	if err != nil {
		return nil, err
	}
	return DeviceRegisterResult{DeviceID: d.DeviceID, Name: d.Name}, nil
}

const maxWireSeconds = math.MaxInt64 / int64(time.Second)

func settingField[T any](fields map[string]json.RawMessage, name string, set func(T) error) error {
	raw, ok := fields[name]
	if !ok {
		return nil
	}
	delete(fields, name)
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return badRequest(fmt.Errorf("%s must not be null", name))
	}
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return badRequest(fmt.Errorf("invalid %s: %w", name, err))
	}
	return set(v)
}

func timeoutField(fields map[string]json.RawMessage, name string, dst **time.Duration) error {
	return settingField(fields, name, func(v int64) error {
		if v > maxWireSeconds || v < -maxWireSeconds {
			return badRequest(fmt.Errorf("%s is out of range", name))
		}
		d := time.Duration(v) * time.Second
		*dst = &d
		return nil
	})
}

func decodeAdditionalDownloads(fields map[string]json.RawMessage) (*grout.AdditionalDownloadsPatch, error) {
	a := &grout.AdditionalDownloadsPatch{}
	steps := []func() error{
		func() error {
			return settingField(fields, "marquee", func(v config.ArtKind) error { a.Marquee = &v; return nil })
		},
		func() error { return settingField(fields, "video", func(v bool) error { a.Video = &v; return nil }) },
		func() error {
			return settingField(fields, "thumbnail", func(v config.ArtKind) error { a.Thumbnail = &v; return nil })
		},
		func() error { return settingField(fields, "bezel", func(v bool) error { a.Bezel = &v; return nil }) },
		func() error { return settingField(fields, "manual", func(v bool) error { a.Manual = &v; return nil }) },
		func() error {
			return settingField(fields, "boxback", func(v bool) error { a.BoxBack = &v; return nil })
		},
		func() error { return settingField(fields, "fanart", func(v bool) error { a.Fanart = &v; return nil }) },
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return nil, err
		}
	}
	for name := range fields {
		return nil, badRequest(fmt.Errorf("invalid additional_downloads: unknown field %q", name))
	}
	return a, nil
}

func decodeSettingsPatch(args []byte) (grout.SettingsPatch, error) {
	var p grout.SettingsPatch
	fields := map[string]json.RawMessage{}
	if trimmed := bytes.TrimSpace(args); len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(trimmed))
		if err := dec.Decode(&fields); err != nil {
			return p, badRequest(fmt.Errorf("invalid arguments: %w", err))
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) {
			return p, badRequest(errors.New("invalid arguments: trailing data after the argument object"))
		}
	}
	steps := []func() error{
		func() error {
			return settingField(fields, "show_regular_collections", func(v bool) error { p.ShowRegularCollections = &v; return nil })
		},
		func() error {
			return settingField(fields, "show_smart_collections", func(v bool) error { p.ShowSmartCollections = &v; return nil })
		},
		func() error {
			return settingField(fields, "show_virtual_collections", func(v bool) error { p.ShowVirtualCollections = &v; return nil })
		},
		func() error {
			return settingField(fields, "downloaded_games", func(v DownloadedGamesMode) error {
				m, err := v.mode()
				p.DownloadedGames = &m
				return err
			})
		},
		func() error { return timeoutField(fields, "api_timeout", &p.APITimeout) },
		func() error { return timeoutField(fields, "download_timeout", &p.DownloadTimeout) },
		func() error {
			return settingField(fields, "log_level", func(v LogLevel) error {
				l, err := v.level()
				p.LogLevel = &l
				return err
			})
		},
		func() error {
			return settingField(fields, "download_art", func(v bool) error { p.DownloadArt = &v; return nil })
		},
		func() error {
			return settingField(fields, "unzip_downloads", func(v bool) error { p.UnzipDownloads = &v; return nil })
		},
		func() error {
			return settingField(fields, "art_kind", func(v config.ArtKind) error { p.ArtKind = &v; return nil })
		},
		func() error {
			return settingField(fields, "download_art_screenshot_preview", func(v bool) error { p.DownloadArtScreenshotPreview = &v; return nil })
		},
		func() error {
			return settingField(fields, "download_splash_art", func(v config.ArtKind) error { p.DownloadSplashArt = &v; return nil })
		},
		func() error {
			return settingField(fields, "additional_downloads", func(v map[string]json.RawMessage) error {
				a, err := decodeAdditionalDownloads(v)
				p.AdditionalDownloads = a
				return err
			})
		},
		func() error {
			return settingField(fields, "gamelist_omits_region", func(v bool) error { p.GamelistOmitsRegion = &v; return nil })
		},
		func() error {
			return settingField(fields, "platform_order", func(v []string) error { p.PlatformOrder = &v; return nil })
		},
		func() error {
			return settingField(fields, "save_backup_limit", func(v int) error { p.SaveBackupLimit = &v; return nil })
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return p, err
		}
	}
	for name := range fields {
		return p, badRequest(fmt.Errorf("invalid arguments: unknown field %q", name))
	}
	return p, nil
}

func settingsUpdate(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	p, err := decodeSettingsPatch(args)
	if err != nil {
		return nil, err
	}
	c, err := s.g.UpdateSettings(p)
	if err != nil {
		return nil, err
	}
	return toSettings(c), nil
}

func syncRun(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[SyncArgs](args)
	if err != nil {
		return nil, err
	}
	if a.GameID < 0 {
		return nil, badRequest(errors.New("game_id must not be negative"))
	}
	phase := engine.Phase(a.Phase)
	if phase == "" {
		phase = engine.PhaseAll
	}
	if !slices.Contains(engine.Phases(), phase) {
		return nil, badRequest(fmt.Errorf("unknown sync phase %q", a.Phase))
	}
	rep, err := s.g.Sync(ctx, grout.SyncOptions{GameID: a.GameID, RomPath: a.RomPath, Phase: phase, DryRun: a.DryRun, Migrate: a.Migrate, Source: history.Source(a.Source), Games: toGameRuntimes(a.Games)}, progress(emit))
	if len(rep.Lines) == 0 && err != nil {
		return nil, err
	}
	return toSyncReport(rep), err
}

func syncLegacy(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	games, err := s.g.LegacyGames(ctx)
	if err != nil {
		return nil, err
	}
	return toSyncLegacy(games), nil
}

func checkSyncRef(id int, romPath string) error {
	if romPath == "" {
		return positiveID("game_id", id)
	}
	if id != 0 {
		return badRequest(errors.New("give a game id or a rom path, not both"))
	}
	return nil
}

func syncResolve(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[SyncResolveArgs](args)
	if err != nil {
		return nil, err
	}
	if err := checkSyncRef(a.GameID, a.RomPath); err != nil {
		return nil, err
	}
	choice := engine.Choice(a.Choice)
	if !slices.Contains(engine.Choices(), choice) {
		return nil, badRequest(fmt.Errorf("unknown choice %q", a.Choice))
	}
	ref := grout.GameRef{ID: a.GameID, Path: a.RomPath}
	rep, err := s.g.ResolveConflicts(ctx, grout.ResolveOptions{
		Choices: []grout.ConflictChoice{{Ref: ref, Choice: choice}},
		DryRun:  a.DryRun,
		Source:  history.Source(a.Source),
		Games:   toGameRuntimes(a.Games),
	}, nil)
	if len(rep.Lines) == 0 && err != nil {
		return nil, err
	}
	return toSyncReport(rep), err
}

func syncChooseChannel(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[SyncChooseArgs](args)
	if err != nil {
		return nil, err
	}
	if err := checkSyncRef(a.GameID, a.RomPath); err != nil {
		return nil, err
	}
	rep, err := s.g.ChooseChannel(ctx, grout.ChooseOptions{Ref: grout.GameRef{ID: a.GameID, Path: a.RomPath}, ChannelID: a.ChannelID, Source: history.Source(a.Source), Games: toGameRuntimes(a.Games)})
	if len(rep.Lines) == 0 && err != nil {
		return nil, err
	}
	return toSyncReport(rep), err
}

func syncChannels(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[SyncGameArgs](args)
	if err != nil {
		return nil, err
	}
	if err := checkSyncRef(a.GameID, a.RomPath); err != nil {
		return nil, err
	}
	chs, err := s.g.SyncChannels(ctx, grout.GameRef{ID: a.GameID, Path: a.RomPath})
	if err != nil {
		return nil, err
	}
	return toSyncChannels(chs), nil
}

func syncHistory(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	runs, err := s.g.SyncHistory(ctx)
	if err != nil {
		return nil, err
	}
	return toSyncHistory(runs), nil
}

func syncHistoryRun(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[SyncHistoryRunArgs](args)
	if err != nil {
		return nil, err
	}
	r, err := s.g.SyncHistoryRun(ctx, a.ID)
	if err != nil {
		return nil, err
	}
	return toSyncRun(r), nil
}

func syncConflicts(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	cs, err := s.g.PendingConflicts(ctx)
	if err != nil {
		return nil, err
	}
	return toSyncConflicts(cs), nil
}

func syncTimeline(ctx context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[SyncTimelineArgs](args)
	if err != nil {
		return nil, err
	}
	if err := checkSyncRef(a.GameID, a.RomPath); err != nil {
		return nil, err
	}
	tl, err := s.g.SaveTimeline(ctx, grout.GameRef{ID: a.GameID, Path: a.RomPath}, a.Cursor)
	if err != nil {
		return nil, err
	}
	return toTimeline(tl), nil
}

func installsWatch(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	a, err := decodeArgs[InstallsWatchArgs](args)
	if err != nil {
		return nil, err
	}
	if int64(a.ActiveSeconds) > maxWireSeconds || int64(a.IdleMaxSeconds) > maxWireSeconds {
		return nil, badRequest(errors.New("active_seconds or idle_max_seconds is out of range"))
	}
	o := grout.InstallsOptions{Mode: a.Mode, ActiveSeconds: a.ActiveSeconds, IdleMaxSeconds: a.IdleMaxSeconds}
	if err := s.g.WatchInstalls(ctx, o, installUpdates(emit), installsOnline(emit), progress(emit)); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

func installsCheck(ctx context.Context, s *Server, args []byte, emit func(Event)) (any, error) {
	if err := noArgs(args); err != nil {
		return nil, err
	}
	if err := s.g.CheckInstalls(ctx, installUpdates(emit), progress(emit)); err != nil {
		return nil, err
	}
	return struct{}{}, nil
}

func installsActivity(_ context.Context, s *Server, args []byte, _ func(Event)) (any, error) {
	a, err := decodeArgs[InstallsActivityArgs](args)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(ActivityKinds(), a.Kind) {
		return nil, badRequest(fmt.Errorf("unknown activity kind %q", a.Kind))
	}
	s.g.InstallsActivity()
	return struct{}{}, nil
}
