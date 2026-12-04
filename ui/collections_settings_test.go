package ui

import (
	"errors"
	"testing"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
)

func TestCollectionsRows(t *testing.T) {
	rows := collectionsRows()
	want := []struct {
		key    settingKey
		label  string
		first  string
		second string
	}{
		{settingKeyCollections, "Collections", "Show", "Hide"},
		{settingKeySmartCollections, "Smart Collections", "Show", "Hide"},
		{settingKeyVirtualCollections, "Virtual Collections", "Show", "Hide"},
		{settingKeyCollectionView, "Collection View", "Platform", "Unified"},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(rows), len(want))
	}
	for i, w := range want {
		r := rows[i]
		if r.key != w.key || r.label != w.label || len(r.options) != 2 ||
			r.options[0].DisplayName != w.first || r.options[1].DisplayName != w.second {
			t.Errorf("row %d = %+v", i, r)
		}
	}
	if rows[3].def != config.CollectionViewPlatform {
		t.Errorf("view default = %v", rows[3].def)
	}
	p := patchFor(rows, settingKeyCollectionView, config.CollectionViewUnified)
	if p.CollectionView == nil || *p.CollectionView != config.CollectionViewUnified {
		t.Error("view patch")
	}
	if p := patchFor(rows, settingKeySmartCollections, true); p.ShowSmartCollections == nil || !*p.ShowSmartCollections {
		t.Error("smart patch")
	}
}

func TestCollectionsTurnedOn(t *testing.T) {
	cases := []struct {
		name          string
		before, after config.Config
		want          bool
	}{
		{"regular on", config.Config{}, config.Config{ShowRegularCollections: true}, true},
		{"smart on", config.Config{}, config.Config{ShowSmartCollections: true}, true},
		{"virtual on", config.Config{}, config.Config{ShowVirtualCollections: true}, true},
		{"view only", config.Config{}, config.Config{CollectionView: config.CollectionViewUnified}, false},
		{"turned off", config.Config{ShowRegularCollections: true}, config.Config{}, false},
		{"already on", config.Config{ShowRegularCollections: true}, config.Config{ShowRegularCollections: true}, false},
		{"one off one on", config.Config{ShowRegularCollections: true}, config.Config{ShowSmartCollections: true}, true},
	}
	for _, c := range cases {
		if got := collectionsTurnedOn(c.before, c.after); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestFinishCollectionsSync(t *testing.T) {
	s := testScreens(t)
	if got := s.finishCollectionsSync(nil); got != "" {
		t.Errorf("success = %q", got)
	}
	if got := s.finishCollectionsSync(&grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}); got != OutcomeSignedOut {
		t.Errorf("401 = %q, want signed out", got)
	}
}
