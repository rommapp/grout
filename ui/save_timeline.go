package ui

import (
	"context"
	"errors"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

const (
	screenshotWidth  = 640
	screenshotHeight = 480
)

var (
	saveTimeline       = (*grout.Grout).SaveTimeline
	snapshotScreenshot = (*grout.Grout).SnapshotScreenshot
	showGraphList      = gaba.GraphList
)

var showTimelineMessage = func(message string, footer []gaba.FooterHelpItem) {
	_, _ = gaba.ConfirmationMessage(message, footer, gaba.MessageOptions{})
}

var showSnapshotDetail = func(title string, sections []gaba.Section) error {
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = sections
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ConfirmButton = icons.VirtualButtonUnassigned
	_, err := gaba.DetailScreen(title, options, []gaba.FooterHelpItem{footerBack()})
	if errors.Is(err, gaba.ErrCancelled) {
		return nil
	}
	return err
}

type timelineView struct {
	gameID int
	title  string
	tl     grout.Timeline
	more   bool
	index  int
	start  int
}

func timelineDevice(name string, own bool) string {
	switch {
	case own:
		return localize("timeline_this_device", "This device")
	case name != "":
		return name
	}
	return localize("timeline_unknown_device", "Unknown device")
}

func timelineRows(t grout.Timeline, multi bool) ([]gaba.GraphRow, int) {
	lanes := make(map[string]int, len(t.Channels))
	labels := make(map[string]string, len(t.Channels))
	current := make(map[string]int, len(t.Channels))
	for i, c := range t.Channels {
		lanes[c.ID] = i
		labels[c.ID] = c.Label
		current[c.ID] = c.CurrentID
	}
	now := clock()
	rows := make([]gaba.GraphRow, 0, len(t.Snapshots))
	for _, sn := range t.Snapshots {
		lane, ok := lanes[sn.ChannelID]
		if !ok {
			lane = len(lanes)
			lanes[sn.ChannelID] = lane
		}
		isCurrent := sn.ID != 0 && current[sn.ChannelID] == sn.ID
		text := localizeWith("timeline_row", "{{.Time}} · {{.Device}}", map[string]any{
			"Time":   relativeTime(now, sn.CreatedAt),
			"Device": timelineDevice(sn.Device, sn.IsOwn),
		})
		if multi {
			label := labels[sn.ChannelID]
			if label == "" {
				label = sn.ChannelID
			}
			text = localizeWith("timeline_row_channel", "{{.Row}} · {{.Channel}}", map[string]any{"Row": text, "Channel": label})
		}
		if isCurrent {
			text = localizeWith("timeline_row_current", "{{.Row}} · current", map[string]any{"Row": text})
		}
		rows = append(rows, gaba.GraphRow{ID: sn.ID, ParentID: sn.ParentID, Lane: lane, Current: isCurrent, Text: text, Metadata: sn})
	}
	return rows, len(lanes)
}

func timelineTitle(game string) string {
	if game == "" {
		return localize("timeline_title", "Save Timeline")
	}
	return localizeWith("timeline_game_title", "{{.Game}} - Save Timeline", map[string]any{"Game": game})
}

func (s *screens) loadTimeline(ref grout.GameRef, cursor string) (grout.Timeline, bool, error) {
	ctx, cancel := context.WithCancel(s.ctx)
	defer cancel()
	var tl grout.Timeline
	var err error
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		tl, err = saveTimeline(s.g, ctx, ref, cursor)
	}()
	opts := gaba.ProcessMessageOptions{ShowThemeBackground: true, CancelButton: icons.VirtualButtonB}
	if waitForSync(localize("timeline_loading", "Loading timeline..."), opts, finished) {
		cancel()
		<-finished
		return grout.Timeline{}, true, nil
	}
	<-finished
	return tl, false, err
}

func (s *screens) timelineFailed(err error) Outcome {
	if grout.CodeOf(err) == grout.CodeUnauthorized {
		return Outcome{Kind: OutcomeSignedOut}
	}
	gaba.GetLogger().Error("unable to load the save timeline", "error", err)
	showTimelineMessage(localize("timeline_unavailable", "Save timeline is not available right now."), []gaba.FooterHelpItem{footerBack()})
	return Outcome{Kind: OutcomeBack}
}

func (s *screens) openTimeline(gameID int) (*timelineView, *Outcome) {
	if v := s.timeline; v != nil && v.gameID == gameID {
		return v, nil
	}
	v := &timelineView{gameID: gameID}
	if d, err := s.g.GameDetail(s.ctx, gameID); err == nil {
		v.title = d.Name
	}
	tl, cancelled, err := s.loadTimeline(grout.GameRef{ID: gameID}, "")
	switch {
	case s.stopped():
		return nil, nil
	case cancelled:
		return nil, &Outcome{Kind: OutcomeBack}
	case err != nil:
		out := s.timelineFailed(err)
		return nil, &out
	}
	v.tl = tl
	v.more = tl.Next != ""
	return v, nil
}

func (s *screens) loadMoreTimeline(v *timelineView) (Outcome, bool) {
	page, cancelled, err := s.loadTimeline(grout.GameRef{ID: v.gameID}, v.tl.Next)
	switch {
	case s.stopped(), cancelled:
		return Outcome{}, false
	case err != nil:
		if out := s.timelineFailed(err); out.Kind == OutcomeSignedOut {
			return out, true
		}
		v.more = false
		return Outcome{}, false
	}
	if len(page.Channels) > 0 {
		v.tl.Channels = page.Channels
	}
	v.tl.Snapshots = append(v.tl.Snapshots, page.Snapshots...)
	v.tl.Next = page.Next
	v.more = page.Next != ""
	return Outcome{}, false
}

func (s *screens) saveTimelineList(input any) (any, error) {
	in := outcomeOf(input)
	v, out := s.openTimeline(in.GameID)
	s.timeline = nil
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	if out != nil {
		return *out, nil
	}
	for {
		rows, lanes := timelineRows(v.tl, len(v.tl.Channels) > 1)
		options := gaba.DefaultGraphListOptions(timelineTitle(v.title), rows, lanes)
		options.UseSmallTitle = true
		options.EmptyMessage = localize("timeline_empty", "No saves on the server yet.")
		options.FooterHelpItems = []gaba.FooterHelpItem{footerBack(), footerSelect()}
		options.StatusBar = s.statusBar()
		options.MoreAvailable = v.more
		if v.index < len(rows) {
			options.SelectedIndex = v.index
			options.VisibleStartIndex = v.start
		}
		res, err := showGraphList(options)
		if errors.Is(err, gaba.ErrCancelled) {
			return Outcome{Kind: OutcomeBack}, nil
		}
		if err != nil {
			return nil, err
		}
		v.index, v.start = max(res.Selected, 0), max(res.VisibleStartIndex, 0)
		switch res.Action {
		case gaba.GraphListLoadMore:
			if !v.more {
				continue
			}
			if out, done := s.loadMoreTimeline(v); done {
				return out, nil
			}
			if s.stopped() {
				return nil, s.ctx.Err()
			}
		case gaba.GraphListSelected:
			if res.Selected < 0 || res.Selected >= len(rows) {
				continue
			}
			sn, ok := rows[res.Selected].Metadata.(grout.TimelineSnapshot)
			if !ok {
				continue
			}
			s.timeline = v
			return Outcome{Kind: OutcomeOpenSnapshot, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified, Snapshot: &sn}, nil
		}
	}
}

func (s *screens) screenshotSection(shot *romm.ScreenshotRef) (gaba.Section, bool, func()) {
	if shot == nil {
		return gaba.Section{}, false, func() {}
	}
	load := gaba.NewImageLoad()
	ctx, cancel := context.WithCancel(s.ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		got, err := snapshotScreenshot(s.g, ctx, *shot, func(p library.Progress) {
			if p.BytesTotal > 0 {
				load.SetProgress(float64(p.BytesDone) / float64(p.BytesTotal))
			}
		})
		if err != nil || got == "" {
			if err != nil && ctx.Err() == nil {
				gaba.GetLogger().Warn("unable to download the snapshot screenshot", "screenshot", shot.ID, "error", err)
			}
			load.Fail()
			return
		}
		load.Ready(got)
	}()
	stop := func() {
		cancel()
		<-done
	}
	return gaba.NewLoadingImageSection("", localize("snapshot_loading_screenshot", "Loading screenshot..."), load, screenshotWidth, screenshotHeight, icons.TextAlignCenter), true, stop
}

func (s *screens) timelineChannelLabel(id string) string {
	if v := s.timeline; v != nil {
		for _, c := range v.tl.Channels {
			if c.ID == id && c.Label != "" {
				return c.Label
			}
		}
	}
	return id
}

func withVersion(name, version string) string {
	if name == "" || version == "" {
		return name
	}
	return localizeWith("snapshot_with_version", "{{.Name}} {{.Version}}", map[string]any{"Name": name, "Version": version})
}

func snapshotSections(sn grout.TimelineSnapshot, channel string, now time.Time) []gaba.Section {
	device := timelineDevice(sn.Device, sn.IsOwn)
	if sn.Client != "" {
		device = localizeWith("snapshot_device_client", "{{.Device}} ({{.Client}})", map[string]any{"Device": device, "Client": sn.Client})
	}
	hardcore := localize("snapshot_no", "No")
	if sn.IsHardcore {
		hardcore = localize("snapshot_yes", "Yes")
	}
	var size string
	if sn.FileName != "" || sn.FileSize > 0 {
		size = fileSize(sn.FileSize)
	}
	rows := []gaba.MetadataItem{
		{Label: localize("snapshot_time", "Time"), Value: sn.CreatedAt.In(now.Location()).Format(localize("snapshot_time_layout", "Jan 2, 2006 15:04"))},
		{Label: localize("snapshot_device", "Device"), Value: device},
		{Label: localize("snapshot_channel", "Channel"), Value: channel},
		{Label: localize("snapshot_hardcore", "Hardcore"), Value: hardcore},
		{Label: localize("snapshot_emulator", "Emulator"), Value: withVersion(sn.Emulator, sn.EmulatorVersion)},
		{Label: localize("snapshot_core", "Core"), Value: withVersion(sn.Core, sn.CoreVersion)},
		{Label: localize("snapshot_file", "File"), Value: sn.FileName},
		{Label: localize("snapshot_size", "Size"), Value: size},
	}
	var set []gaba.MetadataItem
	for _, r := range rows {
		if r.Value != "" {
			set = append(set, r)
		}
	}
	sections := []gaba.Section{gaba.NewInfoSection("", set)}
	if len(sn.HeldBy) > 0 {
		held := make([]gaba.MetadataItem, len(sn.HeldBy))
		for i, h := range sn.HeldBy {
			held[i] = gaba.MetadataItem{Label: timelineDevice(h.Device, h.IsOwn), Value: relativeTime(now, h.SyncedAt)}
		}
		sections = append(sections, gaba.NewInfoSection(localize("snapshot_held_by", "Held by"), held))
	}
	return sections
}

func (s *screens) snapshotDetail(input any) (any, error) {
	sn := outcomeOf(input).Snapshot
	if sn == nil {
		return Outcome{Kind: OutcomeBack}, nil
	}
	shot, hasShot, stop := s.screenshotSection(sn.Screenshot)
	defer stop()
	sections := snapshotSections(*sn, s.timelineChannelLabel(sn.ChannelID), clock())
	if hasShot {
		sections = append([]gaba.Section{shot}, sections...)
	}
	if err := showSnapshotDetail(localize("snapshot_title", "Snapshot Details"), sections); err != nil {
		return nil, err
	}
	return Outcome{Kind: OutcomeBack}, nil
}
