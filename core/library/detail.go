package library

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

const (
	readyStream = "library"
	millisFloor = 100_000_000_000
)

type GameDetail struct {
	ID            int
	PlatformID    int
	PlatformName  string
	Name          string
	Summary       string
	ReleaseDate   time.Time
	AverageRating float64
	Genres        []string
	Companies     []string
	GameModes     []string
	Regions       []string
	Languages     []string
	SizeBytes     int64
	Kind          GameKind
	FileCount     int
}

func releaseTime(v int64) time.Time {
	if v == 0 {
		return time.Time{}
	}
	if v >= millisFloor || v <= -millisFloor {
		return time.UnixMilli(v)
	}
	return time.Unix(v, 0)
}

func (l *Library) GameDetail(ctx context.Context, gameID int) (GameDetail, bool, error) {
	d := GameDetail{ID: gameID}
	var release int64
	var kind string
	err := l.Store.DB.QueryRowContext(ctx, `SELECT g.platform_id, COALESCE(NULLIF(p.custom_name, ''), p.name, ''), g.name, g.summary,
			g.first_release_date, g.average_rating, g.fs_size_bytes, g.kind,
			(SELECT COUNT(*) FROM game_files f WHERE f.game_id = g.id)
		FROM games g LEFT JOIN platforms p ON p.id = g.platform_id WHERE g.id = ?`, gameID).
		Scan(&d.PlatformID, &d.PlatformName, &d.Name, &d.Summary, &release, &d.AverageRating, &d.SizeBytes, &kind, &d.FileCount)
	if errors.Is(err, sql.ErrNoRows) {
		return GameDetail{}, false, nil
	}
	if err != nil {
		return GameDetail{}, false, err
	}
	d.Kind = GameKind(kind)
	d.ReleaseDate = releaseTime(release)
	for dim, dst := range map[Dim]*[]string{
		DimGenre:    &d.Genres,
		DimCompany:  &d.Companies,
		DimGameMode: &d.GameModes,
		DimRegion:   &d.Regions,
		DimLanguage: &d.Languages,
	} {
		vs, err := l.detailValues(ctx, gameID, dim)
		if err != nil {
			return GameDetail{}, false, err
		}
		*dst = vs
	}
	return d, true, nil
}

func (l *Library) detailValues(ctx context.Context, gameID int, dim Dim) ([]string, error) {
	rows, err := l.Store.DB.QueryContext(ctx, `SELECT value FROM game_meta WHERE game_id = ? AND dim = ? ORDER BY value COLLATE NOCASE`, gameID, string(dim))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (l *Library) Ready(ctx context.Context) (bool, error) {
	var v string
	err := l.Store.DB.QueryRowContext(ctx, `SELECT value FROM cursors WHERE stream = ?`, readyStream).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

func (r *refreshRun) markReady() error {
	return r.inTx(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO cursors (stream, value) VALUES (?, ?)
			ON CONFLICT(stream) DO UPDATE SET value = excluded.value`,
			readyStream, time.Now().UTC().Format(time.RFC3339Nano))
		return err
	})
}
