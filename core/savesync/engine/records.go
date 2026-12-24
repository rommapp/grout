package engine

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/store"
)

const (
	SchemaVersion          = 3
	UnshippedSchemaVersion = 1
)

const FileName = "sync.db"

type Record struct {
	DeviceID  string
	RomFileID int
	ChannelID string
	Held      int
	Hashes    savesync.Hashes
	Shape     romm.SaveShape
	Format    romm.SaveFormat
	State     []byte
	PreState  []byte
	SyncedAt  time.Time
}

type Conflict struct {
	RomFileID   int
	GameID      int
	ChannelID   string
	Reason      savesync.Reason
	Local       savesync.Hashes
	LocalShape  romm.SaveShape
	LocalFormat romm.SaveFormat
	HeldID      int
	CurrentID   int
	Current     savesync.Hashes
	BranchID    int
	RecordedAt  time.Time
}

type Records struct{ DB *sql.DB }

func quoted[T ~string](values []T) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = "'" + strings.ReplaceAll(string(v), "'", "''") + "'"
	}
	return strings.Join(parts, ", ")
}

func Tables() []store.Table {
	shapes := quoted(romm.SaveShapes())
	formats := quoted(romm.SaveFormats())
	recordShapes := "'', " + shapes
	recordFormats := "'', " + formats
	return []store.Table{
		{Name: "sync_records", DDL: []string{fmt.Sprintf(`CREATE TABLE sync_records (
			device_id TEXT NOT NULL,
			rom_file_id INTEGER NOT NULL,
			channel_id TEXT NOT NULL,
			held INTEGER NOT NULL,
			content_hash TEXT NOT NULL,
			identity_hash TEXT NOT NULL,
			shape TEXT NOT NULL CHECK (shape IN (%s)),
			format TEXT NOT NULL CHECK (format IN (%s)),
			state BLOB,
			pre_state BLOB,
			synced_at TEXT NOT NULL,
			PRIMARY KEY (device_id, rom_file_id)
		)`, recordShapes, recordFormats)}},
		{Name: "sync_choices", DDL: []string{`CREATE TABLE sync_choices (
			device_id TEXT NOT NULL,
			rom_file_id INTEGER NOT NULL,
			channel_id TEXT NOT NULL,
			PRIMARY KEY (device_id, rom_file_id)
		)`}},
		{Name: "sync_conflicts", DDL: []string{conflictsDDL("sync_conflicts")}},
		{Name: "sync_game_cores", DDL: []string{`CREATE TABLE sync_game_cores (
			device_id TEXT NOT NULL,
			rom_file_id INTEGER NOT NULL,
			core TEXT NOT NULL,
			emulator TEXT NOT NULL,
			PRIMARY KEY (device_id, rom_file_id)
		)`}},
	}
}

func conflictsDDL(name string) string {
	return fmt.Sprintf(`CREATE TABLE %s (
			device_id TEXT NOT NULL,
			rom_file_id INTEGER NOT NULL,
			game_id INTEGER NOT NULL,
			channel_id TEXT NOT NULL,
			reason TEXT NOT NULL CHECK (reason IN (%s)),
			local_content TEXT NOT NULL,
			local_identity TEXT NOT NULL,
			local_shape TEXT NOT NULL CHECK (local_shape IN (%s)),
			local_format TEXT NOT NULL CHECK (local_format IN (%s)),
			held_id INTEGER NOT NULL,
			current_id INTEGER NOT NULL,
			current_content TEXT NOT NULL,
			current_identity TEXT NOT NULL,
			branch_id INTEGER NOT NULL,
			recorded_at TEXT NOT NULL,
			PRIMARY KEY (device_id, rom_file_id)
		)`, name, quoted(savesync.Reasons()), "'', "+quoted(romm.SaveShapes()), quoted(romm.SaveFormats()))
}

const conflictColumns = `device_id, rom_file_id, game_id, channel_id, reason, local_content, local_identity,
	local_shape, local_format, held_id, current_id, current_content, current_identity, branch_id, recorded_at`

func Upgrades() []store.Upgrade {
	return []store.Upgrade{{From: 2, Run: rebuildConflicts}}
}

func rebuildConflicts(tx *sql.Tx) error {
	for _, stmt := range []string{
		conflictsDDL("sync_conflicts_new"),
		"INSERT INTO sync_conflicts_new (" + conflictColumns + ") SELECT " + conflictColumns + " FROM sync_conflicts",
		"DROP TABLE sync_conflicts",
		"ALTER TABLE sync_conflicts_new RENAME TO sync_conflicts",
	} {
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("rebuilding sync_conflicts: %w", err)
		}
	}
	return nil
}

func stamp(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func parseStamp(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}

func (r Records) Record(ctx context.Context, deviceID string, romFileID int) (Record, bool, error) {
	var rec Record
	var shape, format, synced string
	err := r.DB.QueryRowContext(ctx, `SELECT device_id, rom_file_id, channel_id, held, content_hash, identity_hash,
		shape, format, state, pre_state, synced_at FROM sync_records WHERE device_id = ? AND rom_file_id = ?`,
		deviceID, romFileID).Scan(&rec.DeviceID, &rec.RomFileID, &rec.ChannelID, &rec.Held, &rec.Hashes.Content,
		&rec.Hashes.Identity, &shape, &format, &rec.State, &rec.PreState, &synced)
	if errors.Is(err, sql.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("reading sync record %d: %w", romFileID, err)
	}
	rec.Shape = romm.SaveShape(shape)
	rec.Format = romm.SaveFormat(format)
	if rec.SyncedAt, err = parseStamp(synced); err != nil {
		return Record{}, false, fmt.Errorf("reading sync record %d: %w", romFileID, err)
	}
	return rec, true, nil
}

func (r Records) PutRecord(ctx context.Context, rec Record) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO sync_records (device_id, rom_file_id, channel_id, held, content_hash,
		identity_hash, shape, format, state, pre_state, synced_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(device_id, rom_file_id) DO UPDATE SET channel_id = excluded.channel_id, held = excluded.held,
			content_hash = excluded.content_hash, identity_hash = excluded.identity_hash, shape = excluded.shape,
			format = excluded.format, state = excluded.state, synced_at = excluded.synced_at`,
		rec.DeviceID, rec.RomFileID, rec.ChannelID, rec.Held, rec.Hashes.Content, rec.Hashes.Identity,
		string(rec.Shape), string(rec.Format), rec.State, rec.PreState, stamp(rec.SyncedAt))
	if err != nil {
		return fmt.Errorf("saving sync record %d: %w", rec.RomFileID, err)
	}
	return nil
}

func (r Records) SetPreState(ctx context.Context, deviceID string, romFileID int, state []byte) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO sync_records (device_id, rom_file_id, channel_id, held, content_hash,
		identity_hash, shape, format, state, pre_state, synced_at)
		VALUES (?, ?, '', 0, '', '', '', '', NULL, ?, '')
		ON CONFLICT(device_id, rom_file_id) DO UPDATE SET pre_state = excluded.pre_state`,
		deviceID, romFileID, state)
	if err != nil {
		return fmt.Errorf("saving pre state %d: %w", romFileID, err)
	}
	return nil
}

func (r Records) Choice(ctx context.Context, deviceID string, romFileID int) (string, bool, error) {
	var channelID string
	err := r.DB.QueryRowContext(ctx, "SELECT channel_id FROM sync_choices WHERE device_id = ? AND rom_file_id = ?",
		deviceID, romFileID).Scan(&channelID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("reading choice %d: %w", romFileID, err)
	}
	return channelID, true, nil
}

func (r Records) SetChoice(ctx context.Context, deviceID string, romFileID int, channelID string) error {
	_, err := r.DB.ExecContext(ctx, `INSERT INTO sync_choices (device_id, rom_file_id, channel_id) VALUES (?, ?, ?)
		ON CONFLICT(device_id, rom_file_id) DO UPDATE SET channel_id = excluded.channel_id`, deviceID, romFileID, channelID)
	if err != nil {
		return fmt.Errorf("saving choice %d: %w", romFileID, err)
	}
	return nil
}

func (r Records) ClearChoice(ctx context.Context, deviceID string, romFileID int) error {
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM sync_choices WHERE device_id = ? AND rom_file_id = ?", deviceID, romFileID); err != nil {
		return fmt.Errorf("clearing choice %d: %w", romFileID, err)
	}
	return nil
}

func (r Records) Conflicts(ctx context.Context, deviceID string) ([]Conflict, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT rom_file_id FROM sync_conflicts WHERE device_id = ?
		ORDER BY recorded_at DESC, rom_file_id`, deviceID)
	if err != nil {
		return nil, fmt.Errorf("listing conflicts: %w", err)
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, fmt.Errorf("listing conflicts: %w", err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, fmt.Errorf("listing conflicts: %w", err)
	}
	out := make([]Conflict, 0, len(ids))
	for _, id := range ids {
		c, ok, err := r.Conflict(ctx, deviceID, id)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (r Records) Conflict(ctx context.Context, deviceID string, romFileID int) (Conflict, bool, error) {
	var c Conflict
	var reason, shape, format, recorded string
	err := r.DB.QueryRowContext(ctx, `SELECT rom_file_id, game_id, channel_id, reason, local_content, local_identity,
		local_shape, local_format, held_id, current_id, current_content, current_identity, branch_id, recorded_at
		FROM sync_conflicts WHERE device_id = ? AND rom_file_id = ?`, deviceID, romFileID).Scan(&c.RomFileID, &c.GameID, &c.ChannelID, &reason,
		&c.Local.Content, &c.Local.Identity, &shape, &format, &c.HeldID, &c.CurrentID, &c.Current.Content,
		&c.Current.Identity, &c.BranchID, &recorded)
	if errors.Is(err, sql.ErrNoRows) {
		return Conflict{}, false, nil
	}
	if err != nil {
		return Conflict{}, false, fmt.Errorf("reading conflict %d: %w", romFileID, err)
	}
	c.Reason = savesync.Reason(reason)
	c.LocalShape = romm.SaveShape(shape)
	c.LocalFormat = romm.SaveFormat(format)
	if c.RecordedAt, err = parseStamp(recorded); err != nil {
		return Conflict{}, false, fmt.Errorf("reading conflict %d: %w", romFileID, err)
	}
	return c, true, nil
}

func (r Records) PutConflict(ctx context.Context, deviceID string, c Conflict) error {
	_, err := r.DB.ExecContext(ctx, `INSERT OR REPLACE INTO sync_conflicts (device_id, rom_file_id, game_id, channel_id, reason,
		local_content, local_identity, local_shape, local_format, held_id, current_id, current_content,
		current_identity, branch_id, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		deviceID, c.RomFileID, c.GameID, c.ChannelID, string(c.Reason), c.Local.Content, c.Local.Identity,
		string(c.LocalShape), string(c.LocalFormat), c.HeldID, c.CurrentID, c.Current.Content,
		c.Current.Identity, c.BranchID, stamp(c.RecordedAt))
	if err != nil {
		return fmt.Errorf("saving conflict %d: %w", c.RomFileID, err)
	}
	return nil
}

func (r Records) ClearConflict(ctx context.Context, deviceID string, romFileID int) error {
	if _, err := r.DB.ExecContext(ctx, "DELETE FROM sync_conflicts WHERE device_id = ? AND rom_file_id = ?", deviceID, romFileID); err != nil {
		return fmt.Errorf("clearing conflict %d: %w", romFileID, err)
	}
	return nil
}

func (r Records) GameCore(ctx context.Context, deviceID string, romFileID int) (core, emulator string, ok bool, err error) {
	err = r.DB.QueryRowContext(ctx, "SELECT core, emulator FROM sync_game_cores WHERE device_id = ? AND rom_file_id = ?",
		deviceID, romFileID).Scan(&core, &emulator)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, fmt.Errorf("reading game core %d: %w", romFileID, err)
	}
	return core, emulator, true, nil
}

func (r Records) PutGameCore(ctx context.Context, deviceID string, romFileID int, core, emulator string) error {
	if core == "" {
		return fmt.Errorf("saving game core %d: empty core", romFileID)
	}
	_, err := r.DB.ExecContext(ctx, `INSERT INTO sync_game_cores (device_id, rom_file_id, core, emulator) VALUES (?, ?, ?, ?)
		ON CONFLICT(device_id, rom_file_id) DO UPDATE SET core = excluded.core, emulator = excluded.emulator`,
		deviceID, romFileID, core, emulator)
	if err != nil {
		return fmt.Errorf("saving game core %d: %w", romFileID, err)
	}
	return nil
}
