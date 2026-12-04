package ui

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	icons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/library"
	"go.uber.org/atomic"
)

type row struct {
	label string
	value string
}

func (s *screens) details(input any) (any, error) {
	in := outcomeOf(input)
	back := Outcome{Kind: OutcomeBack, Query: in.Query, GameID: in.GameID, Title: in.Title, Unified: in.Unified}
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
	picker, picks := s.loadPicker(d)
	onCard := s.downloaded(d.ID)
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = detailSections(d, cover)
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ConfirmButton = icons.VirtualButtonA
	kid := s.kidMode.Load()
	if !kid {
		options.ActionButton = icons.VirtualButtonY
		options.AllowAction = true
	}
	confirm := "A"
	legend := atomic.NewString(downloadLegend(onCard))
	if picks {
		options.ConfirmButton = icons.VirtualButtonX
		confirm = "X"
		legend.Store(downloadLegend(picker.files[picker.index].OnCard))
		options.Sections = withPicker(options.Sections, picker.section(legend), cover != "")
	}
	footer := detailsFooter(kid, confirm, legend)
	for {
		res, err := gaba.DetailScreen(d.Name, options, footer)
		if errors.Is(err, gaba.ErrCancelled) {
			return back, nil
		}
		if err != nil {
			return nil, err
		}
		switch res.Action {
		case gaba.DetailActionTriggered:
			return Outcome{Kind: OutcomeOptions, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}, nil
		case gaba.DetailActionConfirmed:
			return s.downloadGame(d, pickedFile(res.DropdownSelections), back), nil
		}
	}
}

func detailsFooter(kid bool, confirm string, legend *atomic.String) []gaba.FooterHelpItem {
	footer := []gaba.FooterHelpItem{footerBack()}
	if !kid {
		footer = append(footer, footerItem("Y", "button_options", "Options"))
	}
	return append(footer, gaba.FooterHelpItem{ButtonName: confirm, HelpText: legend.Load(), HelpTextDynamic: legend})
}

func (s *screens) loadPicker(d library.GameDetail) (versionPicker, bool) {
	files, err := s.g.GameFiles(s.ctx, d.ID)
	if err != nil {
		gaba.GetLogger().Error("unable to load the game files", "game", d.ID, "error", err)
		return versionPicker{}, false
	}
	return pickerFor(d.Kind, files)
}

func (s *screens) downloaded(gameID int) bool {
	state, err := s.g.GameState(s.ctx, gameID)
	if err != nil {
		gaba.GetLogger().Error("unable to load the game state", "game", gameID, "error", err)
	}
	return state == library.Downloaded
}

func (s *screens) downloadGame(d library.GameDetail, fileID int, back Outcome) Outcome {
	report, err := s.runDownloads([]downloadJob{gameJob(s.g, d.ID, fileID, d.Name)})
	if err != nil {
		gaba.GetLogger().Error("the download window closed", "game", d.ID, "error", err)
		return back
	}
	if s.afterDownloads(report) == OutcomeSignedOut {
		return Outcome{Kind: OutcomeSignedOut}
	}
	return back
}

const fileVersionDropdown = "file_version"

type versionPicker struct {
	files []library.GameFile
	index int
}

func pickerFor(kind library.GameKind, files []library.GameFile) (versionPicker, bool) {
	if kind != library.KindNested || len(files) < 2 {
		return versionPicker{}, false
	}
	p := versionPicker{files: files}
	for i, f := range files {
		if f.OnCard {
			p.index = i
			break
		}
	}
	return p, true
}

func (p versionPicker) section(legend *atomic.String) gaba.Section {
	options := make([]gaba.DropdownOption, len(p.files))
	for i, f := range p.files {
		label := f.FileName
		if f.OnCard {
			label = icons.Download + " " + label
		}
		options[i] = gaba.DropdownOption{Label: label, Value: strconv.Itoa(f.ID)}
	}
	section := gaba.NewDropdownSection(localize("game_details_file_version", "File Version"), fileVersionDropdown, options, p.index)
	section.OnChange = func(option gaba.DropdownOption) {
		for _, f := range p.files {
			if strconv.Itoa(f.ID) == option.Value {
				legend.Store(downloadLegend(f.OnCard))
				return
			}
		}
	}
	return section
}

func withPicker(sections []gaba.Section, picker gaba.Section, hasCover bool) []gaba.Section {
	at := 0
	if hasCover {
		at = 1
	}
	return slices.Insert(sections, at, picker)
}

func pickedFile(selections []gaba.DropdownSelection) int {
	for _, sel := range selections {
		if sel.ID == fileVersionDropdown {
			id, _ := strconv.Atoi(sel.Option.Value)
			return id
		}
	}
	return 0
}

func downloadLegend(onCard bool) string {
	if onCard {
		return localize("button_redownload", "Redownload")
	}
	return localize("button_download", "Download")
}

func (s *screens) detailCover(d library.GameDetail) (string, bool) {
	res := process(s.ctx, localizeWith("games_list_loading", "Loading {{.Name}}...", map[string]any{"Name": d.Name}),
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
