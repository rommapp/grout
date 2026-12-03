package ui

import (
	"context"
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
)

type row struct {
	label string
	value string
}

func (s *screens) details(input any) (any, error) {
	in := outcomeOf(input)
	back := Outcome{Kind: OutcomeBack, Query: in.Query, GameID: in.GameID, Title: in.Title}
	var d library.GameDetail
	for {
		var err error
		d, err = s.g.GameDetail(s.ctx, in.GameID)
		if err == nil {
			break
		}
		if s.stopped() {
			return nil, err
		}
		if errors.Is(err, grout.ErrGameNotFound) {
			tell(localize("game_details_gone", "This game is no longer in your library"))
			return back, nil
		}
		kind, err := s.loadFailed(err, choice{label: localize("button_back", "Back"), kind: OutcomeBack})
		if err != nil {
			return nil, err
		}
		if kind != OutcomeRetry {
			return back, nil
		}
	}
	cover, ok := s.detailCover(d)
	if !ok {
		return back, nil
	}
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = detailSections(d, cover)
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ConfirmButton = icons.VirtualButtonUnassigned
	options.StatusBar = s.statusBar()
	for {
		_, err := gaba.DetailScreen(d.Name, options, []gaba.FooterHelpItem{footerBack()})
		if errors.Is(err, gaba.ErrCancelled) {
			return back, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func (s *screens) detailCover(d library.GameDetail) (string, bool) {
	res := process(s.ctx, localizeWith("game_details_loading", "Loading {{.Name}}...", map[string]any{"Name": d.Name}),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func(ctx context.Context) (string, error) {
			return s.g.GameCover(ctx, d.ID)
		})
	switch {
	case !res.done && !res.cancelled:
		return "", false
	case !res.done:
		return "", true
	case res.err != nil:
		if !s.cancelledCall(res.err) {
			gaba.GetLogger().Error("unable to load the cover", "game", d.ID, "error", res.err)
		}
		return "", true
	}
	return res.value, true
}

func detailSections(d library.GameDetail, cover string) []gaba.Section {
	var sections []gaba.Section
	if cover != "" {
		sections = append(sections, gaba.NewImageSection("", cover, 640, 480, icons.TextAlignCenter))
	}
	if d.Summary != "" {
		sections = append(sections, gaba.NewDescriptionSection("", d.Summary))
	}
	if rows := detailRows(d); len(rows) > 0 {
		facts := make([]gaba.MetadataItem, len(rows))
		for i, r := range rows {
			facts[i] = gaba.MetadataItem{Label: r.label, Value: r.value}
		}
		sections = append(sections, gaba.NewInfoSection("", facts))
	}
	if len(sections) == 0 {
		sections = append(sections, gaba.NewInfoSection("", []gaba.MetadataItem{
			{Label: localize("game_details_game", "Game"), Value: d.Name},
			{Label: localize("game_details_platform", "Platform"), Value: d.PlatformName},
		}))
	}
	return sections
}

func detailRows(d library.GameDetail) []row {
	size := ""
	if d.SizeBytes > 0 {
		size = fileSize(d.SizeBytes)
	}
	kind := ""
	if d.Kind == library.KindMulti {
		kind = localize("game_details_multi_file_rom", "Multi-file ROM")
	}
	all := []row{
		{localize("game_details_release_date", "Release Date"), releaseDate(d.ReleaseDate)},
		{localize("game_details_average_rating", "Average Rating"), rating(d.AverageRating)},
		{localize("game_details_genres", "Genres"), strings.Join(d.Genres, ", ")},
		{localize("game_details_companies", "Companies"), strings.Join(d.Companies, ", ")},
		{localize("game_details_game_modes", "Game Modes"), strings.Join(d.GameModes, ", ")},
		{localize("game_details_regions", "Regions"), strings.Join(d.Regions, ", ")},
		{localize("game_details_languages", "Languages"), strings.Join(d.Languages, ", ")},
		{localize("game_details_file_size", "File Size"), size},
		{localize("game_details_type", "Type"), kind},
	}
	rows := make([]row, 0, len(all))
	for _, r := range all {
		if r.value != "" {
			rows = append(rows, r)
		}
	}
	return rows
}
