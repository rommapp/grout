package ui

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
)

func testScreens(t *testing.T) *screens {
	t.Helper()
	g, err := grout.Open(context.Background(), grout.Options{
		DataDir:    t.TempDir(),
		FirmwareID: "testfw",
		Env:        map[string]string{"GROUT_ROOT": t.TempDir()},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { g.Close() })
	return &screens{ctx: context.Background(), g: g, refreshIcon: gaba.NewDynamicStatusBarIcon("")}
}

type managerCall struct {
	names []string
	opts  gaba.DownloadManagerOptions
}

func stubDownloadManager(t *testing.T, result error, seen func()) *managerCall {
	t.Helper()
	call := &managerCall{}
	previous := downloadManager
	downloadManager = func(rows []gaba.Download, _ map[string]string, opts gaba.DownloadManagerOptions) (*gaba.DownloadResult, error) {
		if seen != nil {
			seen()
		}
		call.opts = opts
		for _, row := range rows {
			call.names = append(call.names, row.DisplayName)
			_ = row.Fetch(context.Background(), func(int64, int64) {})
		}
		if result != nil {
			return nil, result
		}
		return &gaba.DownloadResult{}, nil
	}
	t.Cleanup(func() { downloadManager = previous })
	return call
}

func job(name string, err error) downloadJob {
	return downloadJob{name: name, run: func(context.Context, func(library.Progress)) error { return err }}
}

func TestProgressReporterBytesDuringDownload(t *testing.T) {
	var done, total int64
	progressReporter(func(d, tot int64) { done, total = d, tot })(library.Progress{Stage: library.StageDownload, BytesDone: 5, BytesTotal: 10})
	if done != 5 || total != 10 {
		t.Errorf("reported %d/%d, want 5/10", done, total)
	}
}

func TestProgressReporterCountsLaterStages(t *testing.T) {
	for _, stage := range []library.Stage{library.StageExtract, library.StageArt} {
		var done, total int64
		progressReporter(func(d, tot int64) { done, total = d, tot })(library.Progress{Stage: stage, Done: 2, Total: 4})
		if done != 2 || total != 4 {
			t.Errorf("%s reported %d/%d, want 2/4", stage, done, total)
		}
	}
}

func TestRunDownloadsSortsRowsByName(t *testing.T) {
	s := testScreens(t)
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{DownloadArt: new(true)}); err != nil {
		t.Fatal(err)
	}
	call := stubDownloadManager(t, nil, nil)
	if _, err := s.runDownloads([]downloadJob{job("zelda", nil), job("Animal", nil), job("mario", nil)}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"Animal", "mario", "zelda"}; !slices.Equal(call.names, want) {
		t.Errorf("rows = %v, want %v", call.names, want)
	}
	if call.opts.MaxConcurrent != 3 {
		t.Errorf("MaxConcurrent = %d, want 3", call.opts.MaxConcurrent)
	}
	if !call.opts.AutoContinueOnComplete {
		t.Error("AutoContinueOnComplete is false with Download Art on")
	}
	if call.opts.CloseText != "Close" || call.opts.AverageSpeedText != "Average Speed" {
		t.Errorf("labels not filled: %+v", call.opts)
	}

	if _, err := s.g.UpdateSettings(grout.SettingsPatch{DownloadArt: new(false)}); err != nil {
		t.Fatal(err)
	}
	call = stubDownloadManager(t, nil, nil)
	if _, err := s.runDownloads([]downloadJob{job("a", nil)}); err != nil {
		t.Fatal(err)
	}
	if call.opts.AutoContinueOnComplete {
		t.Error("AutoContinueOnComplete is true with Download Art off")
	}
}

func TestRunDownloadsCollectsFailures(t *testing.T) {
	s := testScreens(t)
	stubDownloadManager(t, nil, nil)
	storage := &grout.Error{Code: grout.CodeStorage, Err: errors.New("disk full")}
	report, err := s.runDownloads([]downloadJob{job("good", nil), job("bad", storage)})
	if err != nil {
		t.Fatal(err)
	}
	if report.cancelled || report.unauthorized {
		t.Errorf("report = %+v, want not cancelled and not unauthorized", report)
	}
	if len(report.failed) != 1 || report.failed[0].name != "bad" || report.failed[0].err != storage {
		t.Errorf("failed = %+v, want only bad with the storage error", report.failed)
	}
}

func TestRunDownloadsUnauthorized(t *testing.T) {
	s := testScreens(t)
	stubDownloadManager(t, nil, nil)
	unauthorized := &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}
	report, err := s.runDownloads([]downloadJob{job("a", unauthorized)})
	if err != nil {
		t.Fatal(err)
	}
	if !report.unauthorized {
		t.Error("unauthorized is false after a 401")
	}
}

func TestRunDownloadsCancelled(t *testing.T) {
	s := testScreens(t)
	stubDownloadManager(t, gaba.ErrCancelled, nil)
	storage := &grout.Error{Code: grout.CodeStorage, Err: errors.New("disk full")}
	cancelled := &grout.Error{Code: grout.CodeCancelled, Err: context.Canceled}
	report, err := s.runDownloads([]downloadJob{job("a", storage), job("b", cancelled), job("c", nil)})
	if err != nil {
		t.Fatal(err)
	}
	if !report.cancelled {
		t.Error("cancelled is false")
	}
	if len(report.failed) != 1 || report.failed[0].name != "a" {
		t.Errorf("failed = %+v, want only a", report.failed)
	}
}

func TestRunDownloadsStopsBackgroundRefreshFirst(t *testing.T) {
	s := testScreens(t)
	var finished atomic.Bool
	running := make(chan struct{})
	s.background.start(context.Background(), func(ctx context.Context) error {
		close(running)
		<-ctx.Done()
		time.Sleep(20 * time.Millisecond)
		finished.Store(true)
		return ctx.Err()
	})
	<-running
	var sawFinished bool
	stubDownloadManager(t, nil, func() { sawFinished = finished.Load() })
	if _, err := s.runDownloads([]downloadJob{job("a", nil)}); err != nil {
		t.Fatal(err)
	}
	if !finished.Load() {
		t.Error("runDownloads returned before the background refresh did")
	}
	if !sawFinished {
		t.Error("download manager ran before the background refresh finished")
	}
}

func TestDownloadReasons(t *testing.T) {
	host := "https://romm.example"
	unreachable := &grout.Error{Code: grout.CodeServerUnreachable, Cause: romm.CauseTimeout}
	tests := map[string]struct {
		err  error
		want string
	}{
		"no rom dir":  {&grout.Error{Code: grout.CodeBadRequest, Err: fetch.ErrNoRomDir}, "No ROM folder for this platform"},
		"no files":    {&grout.Error{Code: grout.CodeBadRequest, Err: fetch.ErrNoFiles}, "No files in RomM, refresh the library"},
		"missing":     {&grout.Error{Code: grout.CodeMissingOnServer}, "Missing on the RomM server"},
		"bad archive": {&grout.Error{Code: grout.CodeBadArchive}, "The archive could not be extracted safely"},
		"storage":     {&grout.Error{Code: grout.CodeStorage}, "Could not write to the SD card"},
		"unreachable": {unreachable, "Could not reach RomM"},
		"forbidden":   {&grout.Error{Code: grout.CodeForbidden}, "Access forbidden"},
		"rate":        {&grout.Error{Code: grout.CodeRateLimited}, "RomM is limiting requests, try again later"},
		"busy":        {&grout.Error{Code: grout.CodeBusy}, "Grout is busy, try again"},
		"other":       {errors.New("boom"), unexpectedMessage()},
		"bad request": {&grout.Error{Code: grout.CodeBadRequest, Err: errors.New("x")}, unexpectedMessage()},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			if got := downloadReason(tt.err, host); got != tt.want {
				t.Errorf("downloadReason = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFailureMessageListsEachGame(t *testing.T) {
	failed := []failedDownload{
		{name: "Zelda", err: &grout.Error{Code: grout.CodeMissingOnServer}},
		{name: "Mario", err: &grout.Error{Code: grout.CodeStorage}},
	}
	want := "Some downloads failed:\nZelda: Missing on the RomM server\nMario: Could not write to the SD card"
	if got := failureMessage(failed, "h"); got != want {
		t.Errorf("failureMessage = %q, want %q", got, want)
	}
}

func TestFailureMessageCapsTheList(t *testing.T) {
	var failed []failedDownload
	for i := range 8 {
		failed = append(failed, failedDownload{name: string(rune('A' + i)), err: &grout.Error{Code: grout.CodeBusy}})
	}
	lines := strings.Split(failureMessage(failed, "h"), "\n")
	if len(lines) != 8 {
		t.Fatalf("lines = %d, want 8: %q", len(lines), lines)
	}
	if lines[6] != "F: Grout is busy, try again" || lines[7] != "...and 2 more" {
		t.Errorf("tail = %q, %q", lines[6], lines[7])
	}
}

func TestFailureMessageSixFitsWithoutMore(t *testing.T) {
	var failed []failedDownload
	for i := range 6 {
		failed = append(failed, failedDownload{name: string(rune('A' + i)), err: &grout.Error{Code: grout.CodeBusy}})
	}
	if got := failureMessage(failed, "h"); strings.Contains(got, "more") {
		t.Errorf("failureMessage = %q, want no more line", got)
	}
}

func TestProgressReporterBytesForBios(t *testing.T) {
	var done, total int64
	progressReporter(func(d, tot int64) { done, total = d, tot })(library.Progress{Stage: library.StageBios, Done: 1, Total: 2, BytesDone: 5, BytesTotal: 10})
	if done != 5 || total != 10 {
		t.Errorf("reported %d/%d, want 5/10", done, total)
	}
	progressReporter(func(d, tot int64) { done, total = d, tot })(library.Progress{Stage: library.StageBios, Done: 1, Total: 2})
	if done != 1 || total != 2 {
		t.Errorf("reported %d/%d, want 1/2", done, total)
	}
}

func TestRunDownloadsForcedAutoContinue(t *testing.T) {
	s := testScreens(t)
	if _, err := s.g.UpdateSettings(grout.SettingsPatch{DownloadArt: new(false)}); err != nil {
		t.Fatal(err)
	}
	call := stubDownloadManager(t, nil, nil)
	if _, err := s.runDownloadsAuto([]downloadJob{job("a", nil)}, true); err != nil {
		t.Fatal(err)
	}
	if !call.opts.AutoContinueOnComplete {
		t.Error("AutoContinueOnComplete is false when forced")
	}
}

func TestDownloadReportUnauthorized(t *testing.T) {
	s := testScreens(t)
	var shown []string
	prev := showFailures
	showFailures = func(m string) { shown = append(shown, m) }
	t.Cleanup(func() { showFailures = prev })

	if got := s.afterDownloads(downloadReport{unauthorized: true}); got != OutcomeSignedOut {
		t.Errorf("unauthorized = %q, want %q", got, OutcomeSignedOut)
	}
	if got := s.afterDownloads(downloadReport{}); got != "" {
		t.Errorf("clean report = %q, want empty", got)
	}
	if len(shown) != 0 {
		t.Errorf("shown %v, want nothing", shown)
	}
	failed := []failedDownload{{name: "a", err: &grout.Error{Code: grout.CodeBusy}}}
	if got := s.afterDownloads(downloadReport{failed: failed}); got != "" {
		t.Errorf("failed report = %q, want empty", got)
	}
	if len(shown) != 1 {
		t.Errorf("shown %d messages, want 1", len(shown))
	}
}
