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

func (l *Library) OnCardByName(ctx context.Context, gameID int, fileName string) (bool, error) {
	info, err := l.FetchInfo(ctx, gameID)
	if err != nil {
		return false, err
	}
	if l.Firmware == nil || l.Firmware.Host == nil {
		return false, nil
	}
	for _, dir := range info.Platform.RomDirs {
		entries, err := l.Firmware.Host.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return false, fmt.Errorf("reading %s: %w", dir, err)
		}
		for _, e := range entries {
			if e.Type().IsRegular() && !strings.HasPrefix(e.Name(), ".") && sameGameFile(e.Name(), fileName) {
				return true, nil
			}
		}
	}
	return false, nil
}

func sameGameFile(onCard, fileName string) bool {
	if strings.EqualFold(onCard, fileName) {
		return true
	}
	ext := path.Ext(fileName)
	if !strings.EqualFold(ext, ".zip") && !strings.EqualFold(ext, ".7z") {
		return false
	}
	return strings.EqualFold(strings.TrimSuffix(onCard, path.Ext(onCard)), strings.TrimSuffix(fileName, ext))
}
