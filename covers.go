package grout

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const (
	coverDirName    = "covers"
	coverExt        = ".png"
	coverTempPrefix = ".tmp-"
	coverTempMaxAge = time.Hour
)

type CoverSyncResult struct {
	Fetched int
	Skipped int
	Failed  int
}

func (g *Grout) coverDir() string {
	return filepath.Join(g.dataDir, coverDirName)
}

func (g *Grout) coverPath(gameID int) string {
	return filepath.Join(g.coverDir(), strconv.Itoa(gameID)+coverExt)
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && st.Size() > 0
}

func (g *Grout) coverClient(cfg *config.Config) (*romm.Client, error) {
	client := newClient(cfg)
	if client == nil {
		return nil, newError(CodeNotConfigured, errNoHost)
	}
	return client.WithContentTimeout(cfg.DownloadTimeout.Duration()), nil
}

func (g *Grout) GameCover(ctx context.Context, gameID int) (string, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return "", err
	}
	defer end()
	cfg, _ := g.settings()
	if cfg.ArtKind == config.ArtKindNone {
		return "", nil
	}
	ref, ok, err := g.snapshot().CoverRef(ctx, gameID)
	if err != nil {
		return "", classify(ctx, err, CodeStorage)
	}
	if !ok {
		return "", newError(CodeBadRequest, fmt.Errorf("game %d: %w", gameID, ErrGameNotFound))
	}
	if ref.Source() == "" {
		return "", nil
	}
	dest := g.coverPath(gameID)
	if fileExists(dest) {
		return dest, nil
	}
	client, err := g.coverClient(cfg)
	if err != nil {
		return "", err
	}
	if err := g.storeCover(ctx, client, ref, dest); err != nil {
		return "", classify(ctx, err, CodeInternal)
	}
	return dest, nil
}

func (g *Grout) SyncCovers(ctx context.Context, progress func(library.Progress)) (CoverSyncResult, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return CoverSyncResult{}, err
	}
	defer end()
	var res CoverSyncResult
	cfg, _ := g.settings()
	if cfg.ArtKind == config.ArtKindNone {
		return res, nil
	}
	refs, err := g.snapshot().CoverRefs(ctx)
	if err != nil {
		return res, classify(ctx, err, CodeStorage)
	}
	client, err := g.coverClient(cfg)
	if err != nil {
		return res, err
	}
	return g.fetchRefs(ctx, client, refs, g.progress(progress))
}

func (g *Grout) CoverPaths(ctx context.Context, gameIDs []int) (map[int]string, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer end()
	out := make(map[int]string)
	cfg, _ := g.settings()
	if cfg.ArtKind == config.ArtKindNone {
		return out, nil
	}
	refs, err := g.snapshot().CoverRefsFor(ctx, gameIDs)
	if err != nil {
		return nil, classify(ctx, err, CodeStorage)
	}
	for _, ref := range refs {
		if ref.Source() != "" {
			out[ref.GameID] = g.coverPath(ref.GameID)
		}
	}
	return out, nil
}

func (g *Grout) FetchCovers(ctx context.Context, gameIDs []int) (CoverSyncResult, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return CoverSyncResult{}, err
	}
	defer end()
	var res CoverSyncResult
	cfg, _ := g.settings()
	if cfg.ArtKind == config.ArtKindNone {
		return res, nil
	}
	refs, err := g.snapshot().CoverRefsFor(ctx, gameIDs)
	if err != nil {
		return res, classify(ctx, err, CodeStorage)
	}
	client, err := g.coverClient(cfg)
	if err != nil {
		return res, err
	}
	return g.fetchRefs(ctx, client, refs, nil)
}

func (g *Grout) ClearCovers(ctx context.Context) error {
	_, end, err := g.beginWrite(ctx)
	if err != nil {
		return err
	}
	defer end()
	if err := g.clearCovers(); err != nil {
		return newError(CodeStorage, err)
	}
	return nil
}

func (g *Grout) fetchRefs(ctx context.Context, client *romm.Client, refs []library.CoverRef, report func(library.Progress)) (CoverSyncResult, error) {
	var res CoverSyncResult
	for i, ref := range refs {
		if ctx.Err() != nil {
			return res, newError(CodeCancelled, ctx.Err())
		}
		dest := g.coverPath(ref.GameID)
		switch {
		case ref.Source() == "" || fileExists(dest):
			res.Skipped++
		default:
			if err := g.storeCover(ctx, client, ref, dest); err != nil {
				err = classify(ctx, err, CodeInternal)
				if ctx.Err() != nil {
					return res, newError(CodeCancelled, ctx.Err())
				}
				if stopsSync(err) {
					return res, err
				}
				g.log.Warn("cover unavailable", "game", ref.GameID, "err", err)
				res.Failed++
			} else {
				res.Fetched++
			}
		}
		if report != nil {
			report(library.Progress{Stage: library.StageArt, Done: i + 1, Total: len(refs)})
		}
	}
	return res, finish(ctx, nil)
}

func (g *Grout) storeCover(ctx context.Context, client *romm.Client, ref library.CoverRef, dest string) error {
	encoded, err := fetch.DownloadPNG(ctx, client, client.AssetURL(ref.Source()), g.artMax)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeFileAtomic(dest, encoded)
}

func writeFileAtomic(dest string, data []byte) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, coverTempPrefix+"*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, dest)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}

func (g *Grout) pruneCovers(ctx context.Context) {
	entries, err := os.ReadDir(g.coverDir())
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			g.log.Warn("cover cleanup failed", "err", err)
		}
		return
	}
	refs, err := g.snapshot().CoverRefs(ctx)
	if err != nil {
		g.log.Warn("cover cleanup failed", "err", err)
		return
	}
	known := make(map[string]bool, len(refs))
	for _, r := range refs {
		known[strconv.Itoa(r.GameID)+coverExt] = true
	}
	for _, e := range entries {
		name := e.Name()
		p := filepath.Join(g.coverDir(), name)
		if strings.HasPrefix(name, coverTempPrefix) {
			if info, err := e.Info(); err != nil || time.Since(info.ModTime()) < coverTempMaxAge {
				continue
			}
		} else if known[name] && validCover(p) {
			continue
		}
		if err := os.RemoveAll(p); err != nil {
			g.log.Warn("cover cleanup failed", "file", name, "err", err)
		}
	}
}

func (g *Grout) clearCovers() error {
	return os.RemoveAll(g.coverDir())
}

func validCover(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = png.DecodeConfig(f)
	return err == nil
}

func stopsSync(err error) bool {
	switch CodeOf(err) {
	case CodeUnauthorized, CodeForbidden:
		return true
	case CodeServerUnreachable:
		var status *romm.StatusError
		return !errors.As(err, &status)
	}
	return false
}
