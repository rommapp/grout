package romm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
)

const maxPushResponse = 1 << 20

type PushPart struct {
	Name     string
	FileName string
	Open     func() (io.ReadCloser, error)
}

func StatePartName(core, slot string) string {
	return "state:" + core + ":" + slot
}

func ScreenshotPartName(core, slot string) string {
	return StatePartName(core, slot) + ":screenshot"
}

func (c *Client) Channels(ctx context.Context, deviceID string, romFileIDs []int) ([]Channel, error) {
	q := url.Values{}
	for _, id := range romFileIDs {
		q.Add("rom_file_id", strconv.Itoa(id))
	}
	q.Set("device_id", deviceID)
	var out []Channel
	if err := c.getJSON(ctx, "/api/channels", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) Snapshots(ctx context.Context, channelID string, limit, cursor int) ([]Snapshot, error) {
	q := url.Values{}
	q.Set("channel_id", channelID)
	q.Set("limit", strconv.Itoa(limit))
	if cursor > 0 {
		q.Set("cursor", strconv.Itoa(cursor))
	}
	var out []Snapshot
	if err := c.getJSON(ctx, "/api/snapshots", q, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *Client) Push(ctx context.Context, deviceID string, m Manifest, parts []PushPart) (PushResult, error) {
	manifest, err := json.Marshal(m)
	if err != nil {
		return PushResult{}, fmt.Errorf("romm: encoding manifest: %w", err)
	}
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		pw.CloseWithError(writePushBody(mw, manifest, parts))
	}()
	resp, err := c.sendRaw(ctx, http.MethodPost, "/api/snapshots", url.Values{"device_id": {deviceID}}, pr, mw.FormDataContentType())
	if err != nil {
		pr.CloseWithError(err)
		return PushResult{}, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPushResponse))
	if err != nil {
		return PushResult{}, fmt.Errorf("romm: reading push response: %w", err)
	}
	return ParsePushResponse(resp.StatusCode, body)
}

func writePushBody(mw *multipart.Writer, manifest []byte, parts []PushPart) error {
	if err := mw.WriteField("manifest", string(manifest)); err != nil {
		return err
	}
	for _, part := range parts {
		if err := writePushPart(mw, part); err != nil {
			return err
		}
	}
	return mw.Close()
}

func writePushPart(mw *multipart.Writer, part PushPart) error {
	w, err := mw.CreateFormFile(part.Name, part.FileName)
	if err != nil {
		return err
	}
	r, err := part.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	_, err = io.Copy(w, r)
	return err
}

func (c *Client) Hold(ctx context.Context, deviceID string, snapshotID int) (Snapshot, error) {
	var s Snapshot
	q := url.Values{"device_id": {deviceID}, "hold": {"true"}}
	if err := c.getJSON(ctx, "/api/snapshots/"+strconv.Itoa(snapshotID), q, &s); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (c *Client) Snapshot(ctx context.Context, snapshotID int) (Snapshot, error) {
	var s Snapshot
	if err := c.getJSON(ctx, "/api/snapshots/"+strconv.Itoa(snapshotID), nil, &s); err != nil {
		return Snapshot{}, err
	}
	return s, nil
}

func (c *Client) DownloadSave(ctx context.Context, s SnapshotSave) (*Body, error) {
	return c.downloadPath(ctx, "save", s.DownloadPath)
}

func (c *Client) DownloadState(ctx context.Context, s SnapshotState) (*Body, error) {
	return c.downloadPath(ctx, "state", s.DownloadPath)
}

func (c *Client) DownloadScreenshot(ctx context.Context, r ScreenshotRef) (*Body, error) {
	return c.downloadPath(ctx, "screenshot", r.DownloadPath)
}

func (c *Client) downloadPath(ctx context.Context, kind, downloadPath string) (*Body, error) {
	u, err := url.Parse(downloadPath)
	if err != nil {
		return nil, fmt.Errorf("romm: %s download path: %w", kind, err)
	}
	return c.Download(ctx, u.Path, u.Query())
}
