package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/library"
)

type downloadJob struct {
	name string
	run  func(ctx context.Context, progress func(library.Progress)) error
}

type failedDownload struct {
	name string
	err  error
}

type downloadReport struct {
	cancelled    bool
	failed       []failedDownload
	unauthorized bool
}

const maxFailureLines = 6

var downloadManager = gaba.DownloadManager

var showFailures = showMessage

func downloadReason(err error, host string) string {
	switch grout.CodeOf(err) {
	case grout.CodeBadRequest:
		switch {
		case errors.Is(err, fetch.ErrNoRomDir):
			return localize("download_reason_no_rom_dir", "No ROM folder for this platform")
		case errors.Is(err, fetch.ErrNoFiles):
			return localize("download_reason_no_files", "No files in RomM, refresh the library")
		}
	case grout.CodeMissingOnServer:
		return localize("download_reason_missing", "Missing on the RomM server")
	case grout.CodeBadArchive:
		return localize("download_reason_bad_archive", "The archive could not be extracted safely")
	case grout.CodeStorage:
		return localize("download_reason_storage", "Could not write to the SD card")
	case grout.CodeServerUnreachable:
		return localize("download_reason_unreachable", "Could not reach RomM")
	case grout.CodeForbidden:
		return localize("download_reason_forbidden", "Access forbidden")
	case grout.CodeRateLimited:
		return localize("download_reason_rate_limited", "RomM is limiting requests, try again later")
	case grout.CodeBusy:
		return localize("download_reason_busy", "Grout is busy, try again")
	}
	return unexpectedMessage()
}

func failureMessage(failed []failedDownload, host string) string {
	lines := []string{localize("download_failures_title", "Some downloads failed:")}
	for i, f := range failed {
		if i == maxFailureLines {
			lines = append(lines, localizeWith("download_failures_more", "...and {{.Count}} more",
				map[string]any{"Count": len(failed) - maxFailureLines}))
			break
		}
		lines = append(lines, localizeWith("download_failure_line", "{{.Name}}: {{.Reason}}",
			map[string]any{"Name": f.name, "Reason": downloadReason(f.err, host)}))
	}
	return strings.Join(lines, "\n")
}

func (s *screens) afterDownloads(r downloadReport) OutcomeKind {
	var listed []failedDownload
	for _, f := range r.failed {
		if grout.CodeOf(f.err) != grout.CodeUnauthorized {
			listed = append(listed, f)
		}
	}
	if len(listed) > 0 {
		showFailures(failureMessage(listed, s.hostURL()))
	}
	if r.unauthorized {
		return OutcomeSignedOut
	}
	return ""
}

func (s *screens) runDownloads(jobs []downloadJob) (downloadReport, error) {
	return s.runDownloadsAuto(jobs, false)
}

func (s *screens) runDownloadsAuto(jobs []downloadJob, forceAutoContinue bool) (downloadReport, error) {
	s.pauseBackgroundRefresh()
	sorted := slices.Clone(jobs)
	slices.SortStableFunc(sorted, func(a, b downloadJob) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	var mu sync.Mutex
	errs := make([]error, len(sorted))
	rows := make([]gaba.Download, len(sorted))
	for i, job := range sorted {
		rows[i] = gaba.Download{
			DisplayName: job.name,
			Fetch: func(ctx context.Context, report func(done, total int64)) error {
				err := job.run(ctx, progressReporter(report))
				mu.Lock()
				errs[i] = err
				mu.Unlock()
				return err
			},
		}
	}
	opts := downloadLabels()
	opts.MaxConcurrent = 3
	opts.AutoContinueOnComplete = forceAutoContinue || s.g.Settings().DownloadArt
	_, err := downloadManager(rows, nil, opts)

	var report downloadReport
	if errors.Is(err, gaba.ErrCancelled) {
		report.cancelled = true
		err = nil
	}
	mu.Lock()
	defer mu.Unlock()
	for i, jobErr := range errs {
		code := grout.CodeOf(jobErr)
		if jobErr == nil || code == grout.CodeCancelled {
			continue
		}
		report.failed = append(report.failed, failedDownload{name: sorted[i].name, err: jobErr})
		if code == grout.CodeUnauthorized {
			report.unauthorized = true
		}
	}
	return report, err
}

func gameJob(g *grout.Grout, gameID, fileID int, name string) downloadJob {
	return downloadJob{
		name: name,
		run: func(ctx context.Context, progress func(library.Progress)) error {
			_, err := g.FetchGame(ctx, gameID, fileID, progress)
			return err
		},
	}
}

func progressReporter(report func(done, total int64)) func(library.Progress) {
	return func(p library.Progress) {
		if p.BytesTotal > 0 {
			report(p.BytesDone, p.BytesTotal)
			return
		}
		report(int64(p.Done), int64(p.Total))
	}
}

func downloadLabels() gaba.DownloadManagerOptions {
	return gaba.DownloadManagerOptions{
		CloseText:                 localize("download_close", "Close"),
		CancelDownloadText:        localize("download_cancel_one", "Cancel Download"),
		CancelAllDownloadsText:    localize("download_cancel_all", "Cancel All Downloads"),
		ShowSpeedText:             localize("download_show_speed", "Show Speed"),
		HideSpeedText:             localize("download_hide_speed", "Hide Speed"),
		DownloadCompletedText:     localize("download_completed_one", "Download Completed!"),
		AllDownloadsCompletedText: localize("download_completed_all", "All Downloads Completed!"),
		DownloadFailedText:        localize("download_failed_one", "Download Failed!"),
		AllDownloadsFailedText:    localize("download_failed_all", "All Downloads Failed!"),
		DownloadCanceledText:      localize("download_canceled_one", "Download Canceled!"),
		AllDownloadsCanceledText:  localize("download_canceled_all", "All Downloads Canceled!"),
		AverageSpeedText:          localize("download_average_speed", "Average Speed"),
	}
}
