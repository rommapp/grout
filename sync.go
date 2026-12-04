package grout

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/firmware/host"
	"github.com/rommapp/grout/core/ident"
	"github.com/rommapp/grout/core/ident/sigil"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

type SyncOptions struct {
	GameID  int
	RomPath string
	Phase   engine.Phase
	DryRun  bool
}

var (
	errNoDevice    = errors.New("this device is not registered; call device.register")
	errSyncing     = errors.New("a sync is running")
	errDownloading = errors.New("the game is downloading")
	errNotOnCard   = errors.New("the game is not on the card")
)

type syncSession struct {
	cfg *config.Config
	eng *engine.Engine
	lib *library.Library
}

func (g *Grout) checkSync() (*config.Config, config.Source, host.Writable, error) {
	cfg, src := g.settings()
	if err := requireToken(cfg); err != nil {
		return nil, 0, nil, err
	}
	if cfg.Hosts[0].DeviceID == "" {
		return nil, 0, nil, newError(CodeNotConfigured, errNoDevice)
	}
	w, ok := g.Firmware().Host.(host.Writable)
	if !ok {
		return nil, 0, nil, newError(CodeInternal, errReadOnly)
	}
	return cfg, src, w, nil
}

func (g *Grout) prepareSync(ctx context.Context, cfg *config.Config, src config.Source, w host.Writable) (syncSession, error) {
	_, client, err := connect(ctx, cfg, src)
	if err != nil {
		return syncSession{}, err
	}
	fw := g.Firmware()
	return syncSession{
		cfg: cfg,
		lib: g.libraryWith(cfg, client, fw),
		eng: &engine.Engine{
			Firmware:    fw,
			Host:        w,
			Units:       sigil.Units{},
			Server:      client,
			Records:     engine.Records{DB: g.saves.DB},
			DeviceID:    cfg.Hosts[0].DeviceID,
			TempDir:     filepath.Join(g.dataDir, ".cache", "sync-tmp"),
			BackupDir:   filepath.Join(g.dataDir, "backups"),
			BackupLimit: cfg.SaveBackupLimit,
			Clock:       time.Now,
			Log:         g.log,
		},
	}, nil
}

func (g *Grout) lockSync(ctx context.Context) (context.Context, func(), error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	if !g.writer.TryRLock() {
		end()
		return nil, nil, newError(CodeBusy, errBusy)
	}
	if !g.syncMu.TryLock() {
		g.writer.RUnlock()
		end()
		return nil, nil, newError(CodeBusy, errSyncing)
	}
	return ctx, func() {
		g.syncMu.Unlock()
		g.writer.RUnlock()
		end()
	}, nil
}

func (g *Grout) reserve(ids []int) (free, taken []int, release func()) {
	g.fetchMu.Lock()
	defer g.fetchMu.Unlock()
	for _, id := range ids {
		if g.fetching[gameKey(id)] {
			taken = append(taken, id)
			continue
		}
		g.fetching[gameKey(id)] = true
		free = append(free, id)
	}
	return free, taken, func() {
		g.fetchMu.Lock()
		defer g.fetchMu.Unlock()
		for _, id := range free {
			delete(g.fetching, gameKey(id))
		}
	}
}

func (g *Grout) syncGame(ctx context.Context, s syncSession, id int) (engine.Game, error) {
	info, err := s.lib.FetchInfo(ctx, id)
	if err != nil {
		return engine.Game{}, err
	}
	launch, ok, err := s.lib.LaunchFile(ctx, id)
	if err != nil {
		return engine.Game{}, err
	}
	game := engine.Game{ID: id, Name: info.Name, Platform: info.Platform.Slug, Launch: launch}
	if !ok {
		return game, errNotOnCard
	}
	game.RomFileID, err = s.lib.ChannelFile(ctx, id)
	if err != nil {
		return game, err
	}
	found, err := s.lib.Identities(ctx, id)
	if err != nil {
		return game, err
	}
	var rest []engine.Identity
	for _, f := range found {
		if f.Status != ident.StatusOK {
			continue
		}
		e := engine.Identity{
			Platform:  f.Platform,
			TitleID:   f.TitleID,
			SaveID:    f.SaveID,
			RawSerial: f.RawSerial,
			N64Header: f.N64Header,
			N64MD5:    f.N64MD5,
			N64MD5N64: f.N64MD5N64,
			Features:  f.Features,
		}
		if f.Path == launch {
			game.Identities = append([]engine.Identity{e}, game.Identities...)
		} else {
			rest = append(rest, e)
		}
	}
	game.Identities = append(game.Identities, rest...)
	game.LegacyLabel = s.cfg.ChannelPreferences[id]
	return game, nil
}

func (g *Grout) scopedGame(ctx context.Context, s syncSession, id int) (engine.Game, error) {
	game, err := g.syncGame(ctx, s, id)
	switch {
	case err == nil:
		return game, nil
	case errors.Is(err, errNotOnCard):
		return game, newError(CodeBadRequest, fmt.Errorf("game %d: %w", id, err))
	case errors.Is(err, library.ErrNoChannelFile):
		return game, newError(CodeMissingOnServer, err)
	}
	return game, libraryError(ctx, err)
}

func failedGameLine(id int, name, launch string, err error) engine.Line {
	return engine.Line{
		GameID:  id,
		Game:    name,
		RomPath: launch,
		Action:  savesync.ReasonFailed.Action(),
		Reason:  savesync.ReasonFailed,
		Outcome: engine.OutcomeFailed,
		Error:   err.Error(),
	}
}

func syncError(ctx context.Context, err error) error {
	if err == nil && ctx.Err() != nil {
		return newError(CodeCancelled, ctx.Err())
	}
	if errors.Is(err, engine.ErrNoConflict) || errors.Is(err, engine.ErrUnknownChannel) {
		return newError(CodeBadRequest, err)
	}
	return classify(ctx, err, CodeInternal)
}

func checkSyncScope(o SyncOptions) (engine.Phase, error) {
	phase := o.Phase
	if phase == "" {
		phase = engine.PhaseAll
	}
	if !slices.Contains(engine.Phases(), phase) {
		return "", newError(CodeBadRequest, fmt.Errorf("unknown sync phase %q", phase))
	}
	if o.GameID != 0 && o.RomPath != "" {
		return "", newError(CodeBadRequest, errors.New("sync takes a game id or a rom path, not both"))
	}
	if o.GameID == 0 && o.RomPath == "" && phase != engine.PhaseAll {
		return "", newError(CodeBadRequest, fmt.Errorf("sync phase %q needs a game", phase))
	}
	return phase, nil
}

func (g *Grout) Sync(ctx context.Context, o SyncOptions, progress func(library.Progress)) (engine.Report, error) {
	phase, err := checkSyncScope(o)
	if err != nil {
		return engine.Report{}, err
	}
	cfg, src, w, err := g.checkSync()
	if err != nil {
		return engine.Report{}, err
	}
	ctx, end, err := g.lockSync(ctx)
	if err != nil {
		return engine.Report{}, err
	}
	defer end()
	s, err := g.prepareSync(ctx, cfg, src, w)
	if err != nil {
		return engine.Report{}, err
	}

	var ids []int
	var untracked []string
	switch {
	case o.GameID != 0:
		ids = []int{o.GameID}
	case o.RomPath != "":
		id, ok, err := s.lib.GameAt(ctx, o.RomPath)
		if err != nil {
			return engine.Report{}, classify(ctx, err, CodeStorage)
		}
		if ok {
			ids = []int{id}
		} else {
			untracked = []string{o.RomPath}
		}
	default:
		if ids, err = s.lib.LocalGames(ctx); err != nil {
			return engine.Report{}, classify(ctx, err, CodeStorage)
		}
		if untracked, err = s.lib.Untracked(ctx); err != nil {
			return engine.Report{}, classify(ctx, err, CodeStorage)
		}
	}

	free, taken, release := g.reserve(ids)
	defer release()
	lines := map[int]engine.Line{}
	for _, id := range taken {
		lines[id] = failedGameLine(id, "", "", errDownloading)
	}
	var games []engine.Game
	for _, id := range free {
		game, err := g.syncGame(ctx, s, id)
		if err != nil {
			if ctx.Err() != nil {
				return engine.Report{}, finish(ctx, err)
			}
			if o.GameID != 0 && errors.Is(err, library.ErrUnknownGame) {
				return engine.Report{}, libraryError(ctx, err)
			}
			lines[id] = failedGameLine(id, game.Name, game.Launch, err)
			continue
		}
		games = append(games, game)
	}

	report := g.progress(progress)
	offset := len(lines)
	var tick func(done, total int)
	if report != nil {
		tick = func(done, _ int) {
			report(library.Progress{Stage: library.StageSync, Done: offset + done, Total: len(ids)})
		}
	}
	rep, runErr := s.eng.Run(ctx, games, untracked, engine.RunOptions{Phase: phase, DryRun: o.DryRun}, tick)

	ran := map[int]engine.Line{}
	var out []engine.Line
	for _, l := range rep.Lines {
		if l.GameID == 0 {
			out = append(out, l)
		} else {
			ran[l.GameID] = l
		}
	}
	for _, id := range ids {
		if l, ok := lines[id]; ok {
			out = append(out, l)
		} else if l, ok := ran[id]; ok {
			out = append(out, l)
		}
	}
	rep.Lines = out
	rep.Phase = phase
	return rep, finish(ctx, runErr)
}

type GameRef struct {
	ID   int
	Path string
}

func checkGameRef(ref GameRef) error {
	if (ref.ID != 0) == (ref.Path != "") {
		return newError(CodeBadRequest, errors.New("name a game by id or by rom path, not both or neither"))
	}
	return nil
}

func (g *Grout) refID(ctx context.Context, s syncSession, ref GameRef) (int, error) {
	if ref.ID != 0 {
		return ref.ID, nil
	}
	id, ok, err := s.lib.GameAt(ctx, ref.Path)
	if err != nil {
		return 0, classify(ctx, err, CodeStorage)
	}
	if !ok {
		return 0, newError(CodeBadRequest, fmt.Errorf("no game at %s", ref.Path))
	}
	return id, nil
}

func (g *Grout) lockGame(ctx context.Context, ref GameRef) (context.Context, syncSession, int, func(), error) {
	if err := checkGameRef(ref); err != nil {
		return nil, syncSession{}, 0, nil, err
	}
	cfg, src, w, err := g.checkSync()
	if err != nil {
		return nil, syncSession{}, 0, nil, err
	}
	ctx, end, err := g.lockSync(ctx)
	if err != nil {
		return nil, syncSession{}, 0, nil, err
	}
	s, err := g.prepareSync(ctx, cfg, src, w)
	if err != nil {
		end()
		return nil, syncSession{}, 0, nil, err
	}
	id, err := g.refID(ctx, s, ref)
	if err != nil {
		end()
		return nil, syncSession{}, 0, nil, err
	}
	free, _, release := g.reserve([]int{id})
	if len(free) == 0 {
		end()
		return nil, syncSession{}, 0, nil, newError(CodeBusy, errFetching)
	}
	return ctx, s, id, func() {
		release()
		end()
	}, nil
}

func (g *Grout) ResolveConflict(ctx context.Context, ref GameRef, choice engine.Choice, dryRun bool) (engine.Report, error) {
	if !slices.Contains(engine.Choices(), choice) {
		return engine.Report{}, newError(CodeBadRequest, fmt.Errorf("unknown choice %q", choice))
	}
	ctx, s, gameID, end, err := g.lockGame(ctx, ref)
	if err != nil {
		return engine.Report{}, err
	}
	defer end()
	game, err := g.scopedGame(ctx, s, gameID)
	if err != nil {
		return engine.Report{}, err
	}
	rep, err := s.eng.Resolve(ctx, game, choice, dryRun)
	return rep, syncError(ctx, err)
}

func (g *Grout) ChooseChannel(ctx context.Context, ref GameRef, channelID string) (engine.Report, error) {
	ctx, s, gameID, end, err := g.lockGame(ctx, ref)
	if err != nil {
		return engine.Report{}, err
	}
	defer end()
	game, err := g.scopedGame(ctx, s, gameID)
	if err != nil {
		return engine.Report{}, err
	}
	rep, err := s.eng.Choose(ctx, game, channelID)
	return rep, syncError(ctx, err)
}

func (g *Grout) SyncChannels(ctx context.Context, ref GameRef) ([]engine.ChannelInfo, error) {
	if err := checkGameRef(ref); err != nil {
		return nil, err
	}
	cfg, src, w, err := g.checkSync()
	if err != nil {
		return nil, err
	}
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	if !g.writer.TryRLock() {
		return nil, newError(CodeBusy, errBusy)
	}
	defer g.writer.RUnlock()
	s, err := g.prepareSync(ctx, cfg, src, w)
	if err != nil {
		return nil, err
	}
	gameID, err := g.refID(ctx, s, ref)
	if err != nil {
		return nil, err
	}
	game, err := g.scopedGame(ctx, s, gameID)
	if err != nil {
		return nil, err
	}
	chs, err := s.eng.Channels(ctx, game)
	if err != nil {
		return nil, syncError(ctx, err)
	}
	return chs, nil
}
