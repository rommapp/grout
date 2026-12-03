package ui

import (
	"testing"

	"github.com/rommapp/grout/core/library"
)

func TestRefreshProgress(t *testing.T) {
	tests := []struct {
		p    library.Progress
		want float64
		ok   bool
	}{
		{library.Progress{Stage: library.StagePlatforms}, 0, true},
		{library.Progress{Stage: library.StageGames, Done: 5, Total: 10}, 0.3, true},
		{library.Progress{Stage: library.StageGames, Done: 20, Total: 10}, 0.4, true},
		{library.Progress{Stage: library.StageScan, Done: 1, Total: 1}, 1, true},
		{library.Progress{Stage: library.StageDownload, Done: 1, Total: 2}, 0, false},
	}
	for _, tt := range tests {
		got, ok := refreshProgress(tt.p)
		if ok != tt.ok || got < tt.want-1e-9 || got > tt.want+1e-9 {
			t.Errorf("refreshProgress(%+v) = %v, %v, want %v, %v", tt.p, got, ok, tt.want, tt.ok)
		}
	}
}
