package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/rommapp/grout/core/romm"
)

func (l *Library) EnsureGame(ctx context.Context, rom romm.Rom) error {
	missing, err := l.missingPlatform(ctx, rom.PlatformID)
	if err != nil {
		return fmt.Errorf("storing game %d: %w", rom.ID, err)
	}
	tx, err := l.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := savePlatforms(tx, missing); err != nil {
		return err
	}
	if err := saveGames(tx, []romm.Rom{rom}); err != nil {
		return err
	}
	return tx.Commit()
}

func (l *Library) missingPlatform(ctx context.Context, id int) ([]romm.Platform, error) {
	var found int
	err := l.Store.DB.QueryRowContext(ctx, `SELECT 1 FROM platforms WHERE id = ?`, id).Scan(&found)
	if err == nil {
		return nil, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	all, err := l.Client.Platforms(ctx)
	if err != nil {
		return nil, fmt.Errorf("fetching platforms: %w", err)
	}
	for _, p := range all {
		if p.ID == id {
			return []romm.Platform{p}, nil
		}
	}
	return nil, fmt.Errorf("platform %d is not on the server", id)
}

var sidecarExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".bmp": true,
	".txt": true, ".nfo": true, ".md": true, ".xml": true, ".json": true, ".ini": true, ".cfg": true, ".log": true,
	".rtc": true, ".ips": true, ".bps": true, ".ups": true, ".xdelta": true, ".cht": true,
}

func (l *Library) OnCardByName(ctx context.Context, gameID int, fileName string) (string, error) {
	info, err := l.FetchInfo(ctx, gameID)
	if err != nil {
		return "", err
	}
	if l.Firmware == nil || l.Firmware.Host == nil {
		return "", nil
	}
	ext := path.Ext(fileName)
	stem := strings.TrimSuffix(fileName, ext)
	archive := strings.EqualFold(ext, ".zip") || strings.EqualFold(ext, ".7z")
	unzipped := func(name string) bool {
		ext := path.Ext(name)
		return archive && !sidecarExtensions[strings.ToLower(ext)] && !l.Firmware.IsSaveData(name, stem) && strings.EqualFold(strings.TrimSuffix(name, ext), stem)
	}
	for _, dir := range info.Platform.RomDirs {
		entries, err := l.Firmware.Host.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") && (strings.EqualFold(e.Name(), fileName) || unzipped(e.Name())) {
				return path.Join(dir, e.Name()), nil
			}
		}
	}
	return "", nil
}
