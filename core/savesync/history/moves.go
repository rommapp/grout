package history

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

type Direction string

const (
	DirectionUpload   Direction = "upload"
	DirectionDownload Direction = "download"
	DirectionMigrate  Direction = "migrate"
)

func Directions() []Direction {
	return []Direction{DirectionUpload, DirectionDownload, DirectionMigrate}
}

type Move struct {
	At        time.Time `json:"at"`
	DeviceID  string    `json:"device_id"`
	GameID    int       `json:"game_id"`
	Game      string    `json:"game"`
	Direction Direction `json:"direction"`
}

func MovesOf(lines []engine.Line, deviceID string, at time.Time) []Move {
	var moves []Move
	for _, l := range lines {
		add := func(d Direction) {
			moves = append(moves, Move{At: at, DeviceID: deviceID, GameID: l.GameID, Game: l.Game, Direction: d})
		}
		if l.MigratedFrom != nil {
			add(DirectionMigrate)
		}
		if l.Outcome != engine.OutcomeDone {
			continue
		}
		switch l.Action {
		case savesync.ActionPush:
			add(DirectionUpload)
		case savesync.ActionDownload:
			add(DirectionDownload)
		}
	}
	return moves
}

type MoveLog struct {
	Path string
}

func (m MoveLog) Append(moves []Move) error {
	if len(moves) == 0 {
		return nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	for _, mv := range moves {
		if err := enc.Encode(mv); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(m.Path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(m.Path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, werr := f.Write(buf.Bytes())
	return errors.Join(werr, f.Close())
}

func (m MoveLog) Newest(deviceID string, limit int) ([]Move, error) {
	data, err := readFile(m.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var moves []Move
	lines := bytes.Split(data, []byte("\n"))
	for _, line := range slices.Backward(lines) {
		if len(moves) >= limit {
			break
		}
		var mv Move
		if json.Unmarshal(line, &mv) != nil || mv.DeviceID != deviceID {
			continue
		}
		moves = append(moves, mv)
	}
	return moves, nil
}
