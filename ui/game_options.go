package ui

import (
	"errors"
	"os"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/savesync/engine"
	"github.com/rommapp/grout/core/savesync/history"
)

const gameQRSize = 256

type gameOption string

const (
	gameOptionSaveChannel gameOption = "save_channel"
	gameOptionSyncStatus  gameOption = "sync_status"
	gameOptionTimeline    gameOption = "save_timeline"
	gameOptionShowQR      gameOption = "show_qr"
)

func gameOptionKinds() []gameOption {
	return []gameOption{gameOptionSaveChannel, gameOptionSyncStatus, gameOptionTimeline, gameOptionShowQR}
}

var drawGameOptions = gaba.OptionsList

var gameOnCard = (*screens).downloaded

var latestSyncLine = (*grout.Grout).LatestSyncLine

func gameOptionsFooter(saveChannel bool) []gaba.FooterHelpItem {
	if saveChannel {
		return append(generalFooter(), footerSelect())
	}
	return []gaba.FooterHelpItem{footerBack(), footerSelect()}
}

func saveChannelOptions(channels []engine.ChannelInfo) ([]gaba.Option, int) {
	options := []gaba.Option{{DisplayName: localize("game_options_automatic", "Automatic"), Value: ""}}
	selected := 0
	for _, c := range channels {
		if c.Chosen {
			selected = len(options)
		}
		options = append(options, gaba.Option{DisplayName: c.Label, Value: c.ID})
	}
	return options, selected
}

func clickableOption(text string, kind gameOption) gaba.ItemWithOptions {
	return gaba.ItemWithOptions{
		Item:    gaba.MenuItem{Text: text, Metadata: kind},
		Options: []gaba.Option{{Type: gaba.OptionTypeClickable}},
	}
}

func syncStatusLabel(l engine.Line, ok bool) string {
	if !ok {
		return localize("sync_label_not_synced", "Not Synced")
	}
	r := resultRow{line: l, kept: choiceSkip}
	switch groupOf(r) {
	case groupUnresolved, groupFailed, groupSkipped:
		return rowLabel(r)
	}
	return localize("sync_label_up_to_date", "Up to Date")
}

func gameOptionItems(channels []engine.ChannelInfo, sync bool, status string) []gaba.ItemWithOptions {
	var items []gaba.ItemWithOptions
	if sync {
		options, selected := saveChannelOptions(channels)
		items = append(items,
			gaba.ItemWithOptions{
				Item:           gaba.MenuItem{Text: localize("game_options_save_channel", "Save Channel"), Metadata: gameOptionSaveChannel},
				Options:        options,
				SelectedOption: selected,
			},
			gaba.ItemWithOptions{
				Item:    gaba.MenuItem{Text: localize("game_options_sync_status", "Sync Status"), Metadata: gameOptionSyncStatus},
				Options: []gaba.Option{{DisplayName: status}},
			},
			clickableOption(localize("game_options_save_timeline", "Save Timeline"), gameOptionTimeline),
		)
	}
	return append(items, clickableOption(localize("game_options_show_qr", "Show QR Code"), gameOptionShowQR))
}

func pickedChannel(items []gaba.ItemWithOptions) (string, bool) {
	for _, item := range items {
		if item.Item.Metadata != gameOptionSaveChannel {
			continue
		}
		if item.SelectedOption < 0 || item.SelectedOption >= len(item.Options) {
			return "", false
		}
		id, ok := item.Options[item.SelectedOption].Value.(string)
		return id, ok
	}
	return "", false
}

func (s *screens) gameOptions(input any) (any, error) {
	in := outcomeOf(input)
	carry := func(kind OutcomeKind) Outcome {
		return Outcome{Kind: kind, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
	}
	sync := s.syncAvailable() && gameOnCard(s, in.GameID)
	var channels []engine.ChannelInfo
	if sync {
		s.yieldBackgroundRefresh()
		res := untilDone(localize("game_options_loading_channels", "Loading save channels..."),
			gaba.ProcessMessageOptions{ShowThemeBackground: true},
			func() ([]engine.ChannelInfo, error) {
				return syncChannels(s.g, s.ctx, grout.GameRef{ID: in.GameID})
			})
		if s.stopped() {
			return nil, s.ctx.Err()
		}
		channels = res.value
		if err := res.err; err != nil {
			if out := s.syncFailed(err, "unable to list the save channels"); out.Kind == OutcomeSignedOut {
				return out, nil
			}
			sync = false
		}
	}
	status := ""
	if sync {
		l, _, ok, err := latestSyncLine(s.g, s.ctx, in.GameID)
		switch {
		case grout.CodeOf(err) == grout.CodeUnauthorized:
			return Outcome{Kind: OutcomeSignedOut}, nil
		case err != nil:
			gaba.GetLogger().Error("unable to read the latest sync line", "game", in.GameID, "error", err)
		default:
			status = syncStatusLabel(l, ok)
		}
	}
	items := gameOptionItems(channels, sync, status)
	settings := gaba.OptionListSettings{
		UseSmallTitle:   true,
		FooterHelpItems: gameOptionsFooter(sync),
		StatusBar:       s.statusBar(),
	}
	if sync {
		settings.ListPickerButton = icons.VirtualButtonA
	}
	for {
		res, err := drawGameOptions(localize("game_options_title", "Game Options"), settings, items)
		if errors.Is(err, gaba.ErrCancelled) {
			return carry(OutcomeBack), nil
		}
		if err != nil {
			return nil, err
		}
		items = res.Items
		settings.InitialSelectedIndex = max(res.Selected, 0)
		settings.VisibleStartIndex = res.VisibleStartIndex
		switch res.Action {
		case gaba.ListActionConfirmed:
			if !sync {
				continue
			}
			if out, done, err := s.saveChannel(in.GameID, items); done || err != nil {
				return out, err
			}
		case gaba.ListActionSelected:
			if res.Selected < 0 || res.Selected >= len(items) {
				continue
			}
			kind, _ := items[res.Selected].Item.Metadata.(gameOption)
			if out, done := s.openGameOption(kind, in, carry); done {
				return out, nil
			}
		}
	}
}

func (s *screens) openGameOption(kind gameOption, in Outcome, carry func(OutcomeKind) Outcome) (Outcome, bool) {
	switch kind {
	case gameOptionTimeline:
		return carry(OutcomeOpenTimeline), true
	case gameOptionShowQR:
		if _, err := s.g.GamePage(in.GameID); err != nil {
			gaba.GetLogger().Error("unable to build the game page address", "game", in.GameID, "error", err)
			showMessage(loadErrorMessage(err, s.hostURL()))
			return Outcome{}, false
		}
		return carry(OutcomeShowQR), true
	}
	return Outcome{}, false
}

func (s *screens) saveChannel(gameID int, items []gaba.ItemWithOptions) (Outcome, bool, error) {
	channelID, ok := pickedChannel(items)
	if !ok {
		return Outcome{}, false, nil
	}
	ref := grout.GameRef{ID: gameID}
	s.yieldBackgroundRefresh()
	res := untilDone(localize("save_sync_syncing", "Syncing saves..."),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func() (engine.Report, error) {
			return chooseChannel(s.g, s.ctx, grout.ChooseOptions{Ref: ref, ChannelID: channelID, Source: history.SourceUI})
		})
	if s.stopped() {
		return Outcome{}, true, s.ctx.Err()
	}
	if res.err != nil {
		out := s.syncFailed(res.err, "unable to switch the save channel")
		return out, out.Kind == OutcomeSignedOut, nil
	}
	reportChannelSwitch(gameID, res.value.Lines)
	return Outcome{}, false, nil
}

func reportChannelSwitch(gameID int, lines []engine.Line) {
	for _, l := range lines {
		if l.GameID == gameID && l.Outcome == engine.OutcomeFailed {
			showRowMessage(failedMessage(resultRow{line: l}))
			return
		}
	}
}

func (s *screens) gameQR(input any) (any, error) {
	in := outcomeOf(input)
	back := Outcome{Kind: OutcomeBack, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
	page, err := s.g.GamePage(in.GameID)
	if err != nil {
		gaba.GetLogger().Error("unable to build the game page address", "game", in.GameID, "error", err)
		return back, nil
	}
	d, err := s.g.GameDetail(s.ctx, in.GameID)
	if err != nil {
		if s.stopped() {
			return nil, err
		}
		gaba.GetLogger().Error("unable to load the game", "game", in.GameID, "error", err)
		return back, nil
	}
	file, err := stageQR("grout-game-qr-*.png", page, gameQRSize)
	if err != nil {
		gaba.GetLogger().Error("unable to stage the game QR code", "game", in.GameID, "error", err)
		return back, nil
	}
	defer os.Remove(file)
	options := gaba.DefaultInfoScreenOptions()
	options.ShowThemeBackground = false
	options.Sections = []gaba.Section{
		gaba.NewImageSection(localize("game_qr_title", "RomM Game Page"), file, gameQRSize, gameQRSize, icons.TextAlignCenter),
	}
	if _, err := gaba.DetailScreen(d.Name, options, []gaba.FooterHelpItem{footerBack()}); err != nil && !errors.Is(err, gaba.ErrCancelled) {
		return nil, err
	}
	return back, nil
}

func stageQR(pattern, text string, size int) (string, error) {
	png, err := qrPNG(text, size)
	if err != nil {
		return "", err
	}
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return "", err
	}
	_, err = file.Write(png)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file.Name())
		return "", err
	}
	return file.Name(), nil
}
