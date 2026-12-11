package grout

import (
	"context"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/test/fakeromm"
)

var timelineBase = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func seedHistory(srv *fakeromm.Server, channel string, ids []int, minutes []int) {
	snaps := make([]romm.Snapshot, 0, len(ids))
	for i, id := range ids {
		ch := channel
		s := romm.Snapshot{
			ID:        id,
			Kind:      romm.KindChannel,
			ChannelID: &ch,
			CreatedAt: timelineBase.Add(time.Duration(minutes[i]) * time.Minute),
			Save:      &romm.SnapshotSave{ID: id, FileName: "game1.srm", FileSizeBytes: 8},
		}
		if i > 0 {
			parent := ids[i-1]
			s.ParentSnapshotID = &parent
		}
		snaps = append(snaps, s)
	}
	srv.SeedSnapshots(snaps...)
}

func seq(from, to int) []int {
	var out []int
	for i := from; i <= to; i++ {
		out = append(out, i)
	}
	return out
}

func allTimeline(t *testing.T, e *fetchEnv, ref GameRef) []TimelineSnapshot {
	t.Helper()
	var out []TimelineSnapshot
	cursor := ""
	for range 100 {
		tl, err := e.g.SaveTimeline(context.Background(), ref, cursor)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, tl.Snapshots...)
		if tl.Next == "" {
			return out
		}
		cursor = tl.Next
	}
	t.Fatal("timeline never ended")
	return nil
}

func TestTimelineSingleChannel(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("server save"), 25, 3)
	seedHistory(e.srv, "c1", seq(1, 25), seq(1, 25))
	ctx := context.Background()
	first, err := e.g.SaveTimeline(ctx, GameRef{ID: 1}, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Snapshots) != 20 || first.Next == "" {
		t.Fatalf("first page = %d snapshots, next %q", len(first.Snapshots), first.Next)
	}
	for i, s := range first.Snapshots {
		if s.ID != 25-i {
			t.Fatalf("first page order: %d at %d", s.ID, i)
		}
	}
	if len(first.Channels) != 1 || first.Channels[0].ID != "c1" || first.Channels[0].CurrentID != 25 {
		t.Fatalf("channels = %+v", first.Channels)
	}
	if s := first.Snapshots[0]; s.ParentID != 24 || s.ChannelID != "c1" || s.FileName != "game1.srm" {
		t.Fatalf("snapshot = %+v", s)
	}
	second, err := e.g.SaveTimeline(ctx, GameRef{ID: 1}, first.Next)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Snapshots) != 5 || second.Next != "" || len(second.Channels) != 1 {
		t.Fatalf("second page = %d snapshots, next %q, channels %d", len(second.Snapshots), second.Next, len(second.Channels))
	}
	for i, s := range second.Snapshots {
		if s.ID != 5-i {
			t.Fatalf("second page order: %d at %d", s.ID, i)
		}
	}
}

func TestTimelineMergesAcrossPages(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "a", 101, []byte("a save"), 60, 3)
	seedChannelAt(e.srv, "b", 101, []byte("b save"), 63, 4)
	seedHistory(e.srv, "a", seq(1, 60), seq(1, 60))
	seedHistory(e.srv, "b", []int{61, 62, 63}, []int{5, 6, 7})
	got := allTimeline(t, e, GameRef{ID: 1})
	if len(got) != 63 {
		t.Fatalf("got %d snapshots", len(got))
	}
	seen := map[int]bool{}
	for i, s := range got {
		if seen[s.ID] {
			t.Fatalf("snapshot %d twice", s.ID)
		}
		seen[s.ID] = true
		if i > 0 && s.CreatedAt.After(got[i-1].CreatedAt) {
			t.Fatalf("snapshot %d at %d is newer than the one before", s.ID, i)
		}
	}
	for id := 1; id <= 63; id++ {
		if !seen[id] {
			t.Fatalf("snapshot %d missing", id)
		}
	}
}

func TestTimelineNoDeviceID(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("server save"), 3, 3)
	seedHistory(e.srv, "c1", seq(1, 3), seq(1, 3))
	if _, err := e.g.SaveTimeline(context.Background(), GameRef{ID: 1}, ""); err != nil {
		t.Fatal(err)
	}
	q := e.srv.LastSnapshotsQuery()
	if q == nil || q.Get("channel_id") != "c1" {
		t.Fatalf("query = %v", q)
	}
	if q.Has("device_id") {
		t.Fatalf("query has device_id: %v", q)
	}
}

func TestTimelineByPath(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("server save"), 3, 3)
	seedHistory(e.srv, "c1", seq(1, 3), seq(1, 3))
	byID, err := e.g.SaveTimeline(context.Background(), GameRef{ID: 1}, "")
	if err != nil {
		t.Fatal(err)
	}
	byPath, err := e.g.SaveTimeline(context.Background(), GameRef{Path: path.Join(e.romDir(t), "game1.gba")}, "")
	if err != nil {
		t.Fatal(err)
	}
	ids := func(tl Timeline) []int {
		var out []int
		for _, s := range tl.Snapshots {
			out = append(out, s.ID)
		}
		return out
	}
	if !slices.Equal(ids(byID), ids(byPath)) || len(byPath.Snapshots) != 3 {
		t.Fatalf("by id %v, by path %v", ids(byID), ids(byPath))
	}
}

func TestTimelineBadCursor(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("server save"), 3, 3)
	for _, c := range []string{"not base64!", "bm90IGpzb24"} {
		_, err := e.g.SaveTimeline(context.Background(), GameRef{ID: 1}, c)
		wantCode(t, err, CodeBadRequest)
	}
}

func TestTimelineUnauthorized(t *testing.T) {
	e := newSyncEnv(t)
	seedChannelAt(e.srv, "c1", 101, []byte("server save"), 3, 3)
	e.srv.SetPathStatus("/api/snapshots", http.StatusForbidden)
	_, err := e.g.SaveTimeline(context.Background(), GameRef{ID: 1}, "")
	wantCode(t, err, CodeForbidden)
	e.srv.SetPathStatus("/api/snapshots", 0)
	e.srv.SetUnauthorized(true)
	_, err = e.g.SaveTimeline(context.Background(), GameRef{ID: 1}, "")
	wantCode(t, err, CodeUnauthorized)
}

func TestSnapshotScreenshotCaches(t *testing.T) {
	e := newSyncEnv(t)
	shotPath := "/api/screenshots/9/content/shot.jpg"
	e.srv.Mutate(func() {
		e.srv.Assets = map[string][]byte{shotPath: []byte("jpeg bytes")}
	})
	shot := romm.ScreenshotRef{ID: 9, DownloadPath: shotPath}
	ctx := context.Background()
	first, err := e.g.SnapshotScreenshot(ctx, shot, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(e.dataDir, ".cache", "screenshots", "9.jpg")
	if first != want {
		t.Fatalf("path = %q, want %q", first, want)
	}
	data, err := os.ReadFile(first)
	if err != nil || string(data) != "jpeg bytes" {
		t.Fatalf("file = %q, %v", data, err)
	}
	second, err := e.g.SnapshotScreenshot(ctx, shot, nil)
	if err != nil || second != want {
		t.Fatalf("second = %q, %v", second, err)
	}
	if n := len(e.srv.CallsTo(shotPath)); n != 1 {
		t.Fatalf("screenshot requests = %d", n)
	}
}
