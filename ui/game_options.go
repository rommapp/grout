package ui

import (
	"errors"
	"os"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
)

const gameQRSize = 256

func gameOptionsFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerBack(), footerSelect()}
}

func (s *screens) gameOptions(input any) (any, error) {
	in := outcomeOf(input)
	back := Outcome{Kind: OutcomeBack, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
	items := []gaba.ItemWithOptions{{
		Item:    gaba.MenuItem{Text: localize("game_options_show_qr", "Show QR Code"), Selected: true},
		Options: []gaba.Option{{Type: gaba.OptionTypeClickable}},
	}}
	settings := gaba.OptionListSettings{
		UseSmallTitle:   true,
		FooterHelpItems: gameOptionsFooter(),
		StatusBar:       s.statusBar(),
	}
	for {
		res, err := gaba.OptionsList(localize("game_options_title", "Game Options"), settings, items)
		if errors.Is(err, gaba.ErrCancelled) {
			return back, nil
		}
		if err != nil {
			return nil, err
		}
		if res.Action != gaba.ListActionSelected || res.Selected != 0 {
			continue
		}
		if _, err := s.g.GamePage(in.GameID); err != nil {
			gaba.GetLogger().Error("unable to build the game page address", "game", in.GameID, "error", err)
			showMessage(loadErrorMessage(err, s.hostURL()))
			continue
		}
		return Outcome{Kind: OutcomeShowQR, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}, nil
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
