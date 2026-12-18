package ui

import (
	"errors"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

var syncChannels = (*grout.Grout).SyncChannels

var chooseChannel = (*grout.Grout).ChooseChannel

func snapshotDevice(sn *romm.Snapshot) string {
	switch {
	case sn.Device == nil:
	case sn.Device.IsOwn:
		return localize("channel_picker_this_device", "This device")
	case sn.Device.Name != nil && *sn.Device.Name != "":
		return *sn.Device.Name
	}
	return localize("channel_picker_unknown_device", "Unknown device")
}

func channelRow(c engine.ChannelInfo, now time.Time) string {
	if c.Current == nil {
		return c.Label
	}
	return localizeWith("channel_picker_row", "{{.Label}} ({{.Device}}, {{.Time}})", map[string]any{
		"Label":  c.Label,
		"Device": snapshotDevice(c.Current),
		"Time":   relativeTime(now, c.Current.CreatedAt),
	})
}

func (s *screens) channelPickerTitle(gameID int) string {
	d, err := s.g.GameDetail(s.ctx, gameID)
	if err != nil || d.Name == "" {
		return localize("channel_picker_title", "Choose Save Channel")
	}
	return localizeWith("channel_picker_game_title", "{{.Game}} - Choose Save Channel", map[string]any{"Game": d.Name})
}

func (s *screens) channelPicker(input any) (any, error) {
	for _, id := range outcomeOf(input).GameIDs {
		out, done, err := s.pickChannel(id)
		if err != nil || done {
			return out, err
		}
	}
	return Outcome{Kind: OutcomeBack}, nil
}

func (s *screens) pickChannel(gameID int) (Outcome, bool, error) {
	ref := grout.GameRef{ID: gameID}
	channels, err := syncChannels(s.g, s.ctx, ref)
	if err != nil {
		return s.syncFailed(err, "unable to list the save channels"), true, nil
	}
	if len(channels) == 0 {
		return Outcome{}, false, nil
	}
	now := clock()
	items := make([]gaba.MenuItem, len(channels))
	for i, c := range channels {
		items[i] = gaba.MenuItem{Text: channelRow(c, now), Metadata: c.ID}
	}
	options := gaba.DefaultListOptions(s.channelPickerTitle(gameID), items)
	options.UseSmallTitle = true
	options.FooterHelpItems = []gaba.FooterHelpItem{footerCancel(), footerSelect()}
	options.StatusBar = s.statusBar()
	sel, err := showList(options)
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeBack}, true, nil
	}
	if err != nil {
		return Outcome{}, true, err
	}
	if sel.Action != gaba.ListActionSelected || len(sel.Selected) == 0 {
		return Outcome{Kind: OutcomeBack}, true, nil
	}
	channelID, _ := sel.Items[sel.Selected[0]].Metadata.(string)
	res := untilDone(localize("channel_picker_switching", "Switching save channel..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func() (engine.Report, error) {
			return chooseChannel(s.g, s.ctx, grout.ChooseOptions{Ref: ref, ChannelID: channelID, Source: history.SourceUI})
		})
	if s.stopped() {
		return Outcome{}, true, s.ctx.Err()
	}
	if res.err != nil {
		return s.syncFailed(res.err, "unable to switch the save channel"), true, nil
	}
	if l, ok := gameLine(res.value, gameID); ok {
		if _, err := showSyncLine(l, false); err != nil {
			return Outcome{}, true, err
		}
	}
	return Outcome{}, false, nil
}

func gameLine(r engine.Report, gameID int) (engine.Line, bool) {
	for _, l := range r.Lines {
		if l.GameID == gameID {
			return l, true
		}
	}
	return engine.Line{}, false
}
