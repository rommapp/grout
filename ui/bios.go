package ui

import (
	"context"
	"errors"
	"fmt"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/library"
)

func (s *screens) bios(input any) (any, error) {
	in := outcomeOf(input)
	back := Outcome{Kind: OutcomeBack, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}
	res := process(s.ctx, localizeWith("games_list_loading", "Loading {{.Name}}...", map[string]any{"Name": localize("button_bios", "BIOS")}),
		gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func(ctx context.Context) ([]fetch.BiosFile, error) {
			return s.g.LibraryBios(ctx, in.Query.PlatformID)
		})
	if !res.done && !res.cancelled {
		return nil, s.ctx.Err()
	}
	if !res.done {
		return back, nil
	}
	files, err := res.value, res.err
	if err != nil {
		if s.stopped() {
			return nil, err
		}
		if s.cancelledCall(err) {
			return back, nil
		}
		if biosLoadKind(err) == OutcomeSignedOut {
			return Outcome{Kind: OutcomeSignedOut}, nil
		}
		gaba.GetLogger().Error("unable to read the BIOS files", "platform", in.Query.PlatformID, "error", err)
		showMessage(loadErrorMessage(err, s.hostURL()))
		return back, nil
	}
	if len(files) == 0 {
		showMessage(localize("bios_no_files_required", "This platform doesn't require any BIOS files."))
		return back, nil
	}
	options := gaba.DefaultListOptions(in.Title+" - "+localize("button_bios", "BIOS"), biosRows(files))
	options.UseSmallTitle = true
	options.InitialMultiSelectMode = true
	options.StatusBar = s.statusBar()
	options.FooterHelpItems = []gaba.FooterHelpItem{
		footerBack(),
		{ButtonName: "Start", HelpText: localize("button_start_download", "Start Download"), IsConfirmButton: true},
	}

	sel, err := gaba.List(options)
	if errors.Is(err, gaba.ErrCancelled) {
		return back, nil
	}
	if err != nil {
		return nil, err
	}
	ids := tickedFirmware(sel)
	if sel.Action != gaba.ListActionSelected || len(ids) == 0 {
		return back, nil
	}
	return s.downloadBios(in, ids, back), nil
}

func (s *screens) downloadBios(in Outcome, ids []int, back Outcome) Outcome {
	var files []fetch.BiosFile
	job := downloadJob{
		name: in.Title,
		run: func(ctx context.Context, progress func(library.Progress)) error {
			var err error
			files, err = s.g.FetchBios(ctx, in.Query.PlatformID, ids, progress)
			return err
		},
	}
	report, err := s.runDownloadsAuto([]downloadJob{job}, true)
	if err != nil {
		gaba.GetLogger().Error("the download window closed", "platform", in.Query.PlatformID, "error", err)
		return back
	}
	if report.unauthorized {
		return Outcome{Kind: OutcomeSignedOut}
	}
	if report.cancelled {
		return back
	}
	showMessage(biosResult(biosCounts(ids, files)))
	return back
}

func biosLoadKind(err error) OutcomeKind {
	if grout.CodeOf(err) == grout.CodeUnauthorized {
		return OutcomeSignedOut
	}
	return OutcomeBack
}

func tickedFirmware(sel *gaba.ListResult) []int {
	ids := make([]int, 0, len(sel.Selected))
	for _, i := range sel.Selected {
		if id, ok := sel.Items[i].Metadata.(int); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

func biosRows(files []fetch.BiosFile) []gaba.MenuItem {
	rows := make([]gaba.MenuItem, len(files))
	for i, f := range files {
		status := localize("bios_status_not_installed", "Missing")
		if f.Present {
			status = localize("bios_status_ready", "Ready")
		}
		rows[i] = gaba.MenuItem{
			Text:     f.FileName + " - " + status,
			Selected: !f.Present,
			Metadata: f.FirmwareID,
		}
	}
	return rows
}

func biosCounts(ticked []int, files []fetch.BiosFile) (installed, failed int) {
	present := make(map[int]bool, len(files))
	for _, f := range files {
		present[f.FirmwareID] = f.Present
	}
	for _, id := range ticked {
		if present[id] {
			installed++
		} else {
			failed++
		}
	}
	return installed, failed
}

func biosResult(installed, failed int) string {
	var lines []string
	if installed > 0 {
		lines = append(lines, fmt.Sprintf(localize("bios_download_complete", "Successfully downloaded %d BIOS file(s)."), installed))
	}
	if failed > 0 {
		lines = append(lines, fmt.Sprintf(localize("bios_download_failed", "Failed to download %d BIOS file(s)."), failed))
	}
	return strings.Join(lines, "\n")
}
