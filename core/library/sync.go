package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrNoChannelFile = errors.New("RomM names no channel file for this game")

func (l *Library) ChannelFile(ctx context.Context, gameID int) (int, error) {
	var fileID int
	err := l.Store.DB.QueryRowContext(ctx, `SELECT c.file_id FROM channel_files c JOIN games g ON g.id = c.game_id
		WHERE c.game_id = ? AND c.game_updated_at = g.updated_at`, gameID).Scan(&fileID)
	if err == nil {
		return fileID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var updatedAt string
	err = l.Store.DB.QueryRowContext(ctx, `SELECT updated_at FROM games WHERE id = ?`, gameID).Scan(&updatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("game %d: %w", gameID, ErrUnknownGame)
	}
	if err != nil {
		return 0, err
	}
	detail, err := l.Client.RomDetail(ctx, gameID)
	if err != nil {
		return 0, fmt.Errorf("game %d detail: %w", gameID, err)
	}
	if detail.ChannelFileID == nil {
		return 0, fmt.Errorf("game %d: %w", gameID, ErrNoChannelFile)
	}
	_, err = l.Store.DB.ExecContext(ctx, `INSERT INTO channel_files (game_id, file_id, game_updated_at) VALUES (?, ?, ?)
		ON CONFLICT(game_id) DO UPDATE SET file_id = excluded.file_id, game_updated_at = excluded.game_updated_at`,
		gameID, *detail.ChannelFileID, updatedAt)
	if err != nil {
		return 0, err
	}
	return *detail.ChannelFileID, nil
}

func (l *Library) LocalGames(ctx context.Context) ([]int, error) {
	rows, err := l.Store.DB.QueryContext(ctx, `SELECT DISTINCT game_id FROM local_files WHERE game_id <> 0 ORDER BY game_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (l *Library) Untracked(ctx context.Context) ([]string, error) {
	rows, err := l.Store.DB.QueryContext(ctx, `SELECT path FROM local_files WHERE game_id = 0 ORDER BY path`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (l *Library) GameAt(ctx context.Context, cardPath string) (int, bool, error) {
	var id int
	err := l.Store.DB.QueryRowContext(ctx, `SELECT game_id FROM local_files WHERE path = ? AND game_id <> 0`, cardPath).Scan(&id)
	if err == nil {
		return id, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, err
	}
	err = l.Store.DB.QueryRowContext(ctx, `SELECT game_id FROM downloads WHERE launch_path = ? AND game_id <> 0`, cardPath).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return id, true, nil
}
