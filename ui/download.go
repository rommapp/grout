package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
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

var downloadManager = gaba.DownloadManager

func (s *screens) runDownloads(jobs []downloadJob) (downloadReport, error) {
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
	opts.AutoContinueOnComplete = s.g.Settings().DownloadArt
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
		if p.Stage == library.StageDownload {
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
