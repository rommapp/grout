package romm

import (
	"context"
	"net/url"
	"strconv"
	"time"
)

const savesBatch = 500

type Save struct {
	ID            int       `json:"id"`
	RomID         int       `json:"rom_id"`
	FileName      string    `json:"file_name"`
	Emulator      string    `json:"emulator"`
	FileSizeBytes int64     `json:"file_size_bytes"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (c *Client) Saves(ctx context.Context, romIDs []int) ([]Save, error) {
	var out []Save
	for start := 0; start < len(romIDs); start += savesBatch {
		end := min(start+savesBatch, len(romIDs))
		q := url.Values{}
		for _, id := range romIDs[start:end] {
			q.Add("rom_ids", strconv.Itoa(id))
		}
		var page []Save
		if err := c.getJSON(ctx, "/api/saves", q, &page); err != nil {
			return nil, err
		}
		out = append(out, page...)
	}
	return out, nil
}
