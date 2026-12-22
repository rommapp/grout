package ui

import (
	"testing"

	gaba "github.com/BrandonKowalski/gabagool/v3/pkg/gabagool"
	"github.com/rommapp/grout/core/savesync/engine"
)

func stubSyncMenu(t *testing.T, row int) *[]gaba.ListOptions {
	t.Helper()
	var lists []gaba.ListOptions
	previous := showList
	t.Cleanup(func() { showList = previous })
	showList = func(o gaba.ListOptions) (*gaba.ListResult, error) {
		lists = append(lists, o)
		return &gaba.ListResult{Items: o.Items, Selected: []int{row}, VisiblePosition: row, Action: gaba.ListActionSelected}, nil
	}
	return &lists
}

func openSyncMenuTwiceWithoutMigrate(t *testing.T, row int) gaba.ListOptions {
	t.Helper()
	s := syncScreens(t, "dev-1")
	s.legacy = []engine.LegacyGame{{}}
	lists := stubSyncMenu(t, row)
	if _, err := s.syncMenu(Outcome{}); err != nil {
		t.Fatal(err)
	}
	s.legacy = nil
	if _, err := s.syncMenu(Outcome{}); err != nil {
		t.Fatal(err)
	}
	return (*lists)[1]
}

func TestSyncMenuCursorFollowsItemWhenMigrateGoes(t *testing.T) {
	got := openSyncMenuTwiceWithoutMigrate(t, 1)
	if got.SelectedIndex != 0 || got.VisibleStartIndex != 0 {
		t.Errorf("index = %d start = %d, want 0 0", got.SelectedIndex, got.VisibleStartIndex)
	}
}

func TestSyncMenuCursorFallsBackToSyncNow(t *testing.T) {
	got := openSyncMenuTwiceWithoutMigrate(t, 0)
	if got.SelectedIndex != 0 || got.Items[got.SelectedIndex].Text != "Sync Now" {
		t.Errorf("index = %d", got.SelectedIndex)
	}
}
