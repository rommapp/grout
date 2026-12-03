package library

import (
	"context"
	"database/sql"
	"errors"
)

type CoverRef struct {
	GameID int
	Small  string
	Large  string
	URL    string
}

func (r CoverRef) Source() string {
	switch {
	case r.Small != "":
		return r.Small
	case r.Large != "":
		return r.Large
	}
	return r.URL
}

func (l *Library) CoverRef(ctx context.Context, gameID int) (CoverRef, bool, error) {
	r := CoverRef{GameID: gameID}
	err := l.Store.DB.QueryRowContext(ctx, `SELECT cover_small, cover_large, cover_url FROM games WHERE id = ?`, gameID).
		Scan(&r.Small, &r.Large, &r.URL)
	if errors.Is(err, sql.ErrNoRows) {
		return CoverRef{}, false, nil
	}
	if err != nil {
		return CoverRef{}, false, err
	}
	return r, true, nil
}

func (l *Library) CoverRefs(ctx context.Context) ([]CoverRef, error) {
	rows, err := l.Store.DB.QueryContext(ctx, `SELECT id, cover_small, cover_large, cover_url FROM games ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CoverRef
	for rows.Next() {
		var r CoverRef
		if err := rows.Scan(&r.GameID, &r.Small, &r.Large, &r.URL); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
