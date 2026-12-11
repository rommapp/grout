package grout

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const (
	timelinePageSize = 20
	screenshotMax    = 16 << 20
)

var (
	errBadTimelineCursor = errors.New("the timeline cursor is not valid")
	errScreenshotTooBig  = errors.New("the screenshot is too large")
	screenshotExts       = []string{".png", ".jpg", ".jpeg", ".webp", ".gif"}
)

type TimelineChannel struct {
	ID, Label         string
	IsOwn, IsHardcore bool
	CurrentID         int
	Count             int
}

type TimelineHolder struct {
	Device   string
	IsOwn    bool
	SyncedAt time.Time
}

type TimelineSnapshot struct {
	ID, ParentID int
	ChannelID    string
	Kind         romm.SnapshotKind
	Device       string
	Client       string
	IsOwn        bool
	CreatedAt    time.Time
	IsHardcore   bool
	HeldBy       []TimelineHolder
	FileName     string
	FileSize     int64

	Emulator, EmulatorVersion, Core, CoreVersion string

	Screenshot *romm.ScreenshotRef
}

type Timeline struct {
	Channels  []TimelineChannel
	Snapshots []TimelineSnapshot
	Next      string
}

type timelineState struct {
	Last int  `json:"l"`
	Done bool `json:"d"`
}

func decodeTimelineCursor(cursor string) (map[string]timelineState, error) {
	if cursor == "" {
		return nil, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, newError(CodeBadRequest, fmt.Errorf("%w: %v", errBadTimelineCursor, err))
	}
	var state map[string]timelineState
	if err := json.Unmarshal(raw, &state); err != nil {
		return nil, newError(CodeBadRequest, fmt.Errorf("%w: %v", errBadTimelineCursor, err))
	}
	if state == nil {
		return nil, newError(CodeBadRequest, errBadTimelineCursor)
	}
	for _, st := range state {
		if st.Last < 0 {
			return nil, newError(CodeBadRequest, errBadTimelineCursor)
		}
	}
	return state, nil
}

func encodeTimelineCursor(state map[string]timelineState) (string, error) {
	raw, err := json.Marshal(state)
	if err != nil {
		return "", newError(CodeInternal, err)
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

func (g *Grout) SaveTimeline(ctx context.Context, ref GameRef, cursor string) (Timeline, error) {
	if err := checkGameRef(ref); err != nil {
		return Timeline{}, err
	}
	state, err := decodeTimelineCursor(cursor)
	if err != nil {
		return Timeline{}, err
	}
	cfg, src, w, err := g.checkSync()
	if err != nil {
		return Timeline{}, err
	}
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return Timeline{}, err
	}
	defer end()
	if !g.writer.TryRLock() {
		return Timeline{}, newError(CodeBusy, errBusy)
	}
	defer g.writer.RUnlock()
	s, err := g.prepareSync(ctx, cfg, src, w)
	if err != nil {
		return Timeline{}, err
	}
	gameID, err := g.refID(ctx, s, ref)
	if err != nil {
		return Timeline{}, err
	}
	fileID, err := s.lib.ChannelFile(ctx, gameID)
	if errors.Is(err, library.ErrNoChannelFile) {
		return Timeline{}, newError(CodeMissingOnServer, err)
	}
	if err != nil {
		return Timeline{}, libraryError(ctx, err)
	}
	client := s.lib.Client
	all, err := client.Channels(ctx, cfg.Hosts[0].DeviceID, []int{fileID})
	if err != nil {
		return Timeline{}, syncError(ctx, err)
	}
	var channels []romm.Channel
	for _, c := range all {
		if c.RomFileID != nil && *c.RomFileID == fileID {
			channels = append(channels, c)
		}
	}
	tl := Timeline{Channels: make([]TimelineChannel, 0, len(channels))}
	for _, c := range channels {
		tc := TimelineChannel{ID: c.ID, Label: c.Label, IsOwn: c.IsOwn, IsHardcore: c.IsHardcore, Count: c.SnapshotCount}
		if c.CurrentSnapshotID != nil {
			tc.CurrentID = *c.CurrentSnapshotID
		}
		tl.Channels = append(tl.Channels, tc)
	}
	snaps, next, err := mergeTimeline(ctx, client, channels, state)
	if err != nil {
		return Timeline{}, syncError(ctx, err)
	}
	tl.Snapshots = make([]TimelineSnapshot, 0, len(snaps))
	for _, sn := range snaps {
		tl.Snapshots = append(tl.Snapshots, timelineSnapshot(sn))
	}
	if next != nil {
		if tl.Next, err = encodeTimelineCursor(next); err != nil {
			return Timeline{}, err
		}
	}
	return tl, nil
}

type timelineBatch struct {
	channel string
	state   timelineState
	snaps   []romm.Snapshot
	full    bool
}

func mergeTimeline(ctx context.Context, client *romm.Client, channels []romm.Channel, state map[string]timelineState) ([]romm.Snapshot, map[string]timelineState, error) {
	next := make(map[string]timelineState, len(channels))
	var batches []timelineBatch
	for _, c := range channels {
		st, ok := state[c.ID]
		if state != nil && !ok {
			st.Done = true
		}
		if st.Done {
			next[c.ID] = st
			continue
		}
		snaps, err := client.Snapshots(ctx, c.ID, timelinePageSize, st.Last)
		if err != nil {
			return nil, nil, err
		}
		batches = append(batches, timelineBatch{channel: c.ID, state: st, snaps: snaps, full: len(snaps) >= timelinePageSize})
	}
	var watermark time.Time
	limited := false
	for _, b := range batches {
		if !b.full {
			continue
		}
		oldest := b.snaps[0].CreatedAt
		for _, sn := range b.snaps[1:] {
			if sn.CreatedAt.Before(oldest) {
				oldest = sn.CreatedAt
			}
		}
		if !limited || oldest.After(watermark) {
			watermark = oldest
		}
		limited = true
	}
	var out []romm.Snapshot
	more := false
	for _, b := range batches {
		st := b.state
		n := 0
		for _, sn := range b.snaps {
			if limited && sn.CreatedAt.Before(watermark) {
				break
			}
			out = append(out, sn)
			st.Last = sn.ID
			n++
		}
		st.Done = !b.full && n == len(b.snaps)
		if !st.Done {
			more = true
		}
		next[b.channel] = st
	}
	slices.SortStableFunc(out, func(a, b romm.Snapshot) int {
		if c := b.CreatedAt.Compare(a.CreatedAt); c != 0 {
			return c
		}
		return b.ID - a.ID
	})
	if !more {
		return out, nil, nil
	}
	return out, next, nil
}

func deviceName(d romm.SnapshotDevice) string {
	if d.Name != nil && *d.Name != "" {
		return *d.Name
	}
	if d.ID != nil {
		return *d.ID
	}
	return ""
}

func timelineSnapshot(sn romm.Snapshot) TimelineSnapshot {
	ts := TimelineSnapshot{
		ID:         sn.ID,
		Kind:       sn.Kind,
		CreatedAt:  sn.CreatedAt,
		IsHardcore: sn.IsHardcore,
		Screenshot: sn.Thumbnail,
	}
	if sn.ParentSnapshotID != nil {
		ts.ParentID = *sn.ParentSnapshotID
	}
	if sn.ChannelID != nil {
		ts.ChannelID = *sn.ChannelID
	}
	if sn.Device != nil {
		ts.Device = deviceName(*sn.Device)
		ts.IsOwn = sn.Device.IsOwn
		if sn.Device.Client != nil {
			ts.Client = *sn.Device.Client
		}
	}
	for _, h := range sn.HeldBy {
		ts.HeldBy = append(ts.HeldBy, TimelineHolder{Device: deviceName(h.Device), IsOwn: h.Device.IsOwn, SyncedAt: h.SyncedAt})
	}
	if sv := sn.Save; sv != nil {
		ts.FileName = sv.FileName
		ts.FileSize = sv.FileSizeBytes
		ts.Emulator = sv.Emulator
		ts.EmulatorVersion = sv.EmulatorVersion
		ts.Core = sv.Core
		ts.CoreVersion = sv.CoreVersion
		if sv.Screenshot != nil {
			ts.Screenshot = sv.Screenshot
		}
	}
	return ts
}

func screenshotExt(p string) string {
	ext := strings.ToLower(path.Ext(p))
	if slices.Contains(screenshotExts, ext) {
		return ext
	}
	return ".png"
}

func (g *Grout) SnapshotScreenshot(ctx context.Context, shot romm.ScreenshotRef, progress func(library.Progress)) (string, error) {
	if shot.ID <= 0 || shot.DownloadPath == "" {
		return "", newError(CodeBadRequest, errors.New("the screenshot has no id or download path"))
	}
	u, err := url.Parse(shot.DownloadPath)
	if err != nil {
		return "", newError(CodeBadRequest, fmt.Errorf("screenshot download path: %w", err))
	}
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return "", err
	}
	defer end()
	dest := filepath.Join(g.dataDir, ".cache", "screenshots", strconv.Itoa(shot.ID)+screenshotExt(u.Path))
	if fileExists(dest) {
		return dest, nil
	}
	cfg, _ := g.settings()
	if err := requireToken(cfg); err != nil {
		return "", err
	}
	client, err := g.coverClient(cfg)
	if err != nil {
		return "", err
	}
	var body *romm.Body
	if u.IsAbs() {
		body, err = client.DownloadURL(ctx, shot.DownloadPath)
	} else {
		body, err = client.Download(ctx, u.Path, u.Query())
	}
	if err != nil {
		return "", classify(ctx, err, CodeInternal)
	}
	defer body.Close()
	if err := storeScreenshot(dest, body, g.progress(progress)); err != nil {
		return "", classify(ctx, err, CodeInternal)
	}
	return dest, nil
}

type progressWriter struct {
	done, total int64
	report      func(library.Progress)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.report != nil {
		p.report(library.Progress{Stage: library.StageArt, BytesDone: p.done, BytesTotal: p.total})
	}
	return len(b), nil
}

func storeScreenshot(dest string, body *romm.Body, report func(library.Progress)) error {
	dir := filepath.Dir(dest)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, coverTempPrefix+"*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	pw := &progressWriter{total: max(body.Size, 0), report: report}
	n, err := io.Copy(io.MultiWriter(f, pw), io.LimitReader(body, screenshotMax+1))
	if err == nil && n > screenshotMax {
		err = errScreenshotTooBig
	}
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
