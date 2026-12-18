package ui

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/gamelist"
	"github.com/rommapp/grout/core/library"
)

func stubGamelistRefresh(t *testing.T, fn func(int) (grout.GamelistRefreshResult, error)) *[]int {
	t.Helper()
	var calls []int
	previous := gamelistRefresh
	gamelistRefresh = func(_ *grout.Grout, _ context.Context, id int) (grout.GamelistRefreshResult, error) {
		calls = append(calls, id)
		return fn(id)
	}
	t.Cleanup(func() { gamelistRefresh = previous })
	return &calls
}

func TestRefreshGamelistsStopsOnUnauthorized(t *testing.T) {
	calls := stubGamelistRefresh(t, func(id int) (grout.GamelistRefreshResult, error) {
		if id == 2 {
			return grout.GamelistRefreshResult{}, &grout.Error{Code: grout.CodeUnauthorized, Err: errors.New("401")}
		}
		return grout.GamelistRefreshResult{Games: 3}, nil
	})
	picked := []pickedPlatform{{platform: library.Platform{ID: 1}}, {platform: library.Platform{ID: 2}}, {platform: library.Platform{ID: 3}}}
	_, err := refreshGamelists(context.Background(), nil, picked, func(float64) {})
	if grout.CodeOf(err) != grout.CodeUnauthorized {
		t.Errorf("err = %v, want unauthorized", err)
	}
	if !slices.Equal(*calls, []int{1, 2}) {
		t.Errorf("calls = %v, want [1 2]", *calls)
	}
}

func TestRefreshGamelistsCarriesOnPastOtherErrors(t *testing.T) {
	stubGamelistRefresh(t, func(id int) (grout.GamelistRefreshResult, error) {
		if id == 2 {
			return grout.GamelistRefreshResult{}, &grout.Error{Code: grout.CodeForbidden, Err: errors.New("403")}
		}
		return grout.GamelistRefreshResult{Games: 3, Result: gamelist.Result{Failed: []gamelist.Failure{{GameID: 9}}}}, nil
	})
	picked := []pickedPlatform{
		{platform: library.Platform{ID: 1}},
		{platform: library.Platform{ID: 2}, games: make([]library.Game, 4)},
		{platform: library.Platform{ID: 3}},
	}
	var last float64
	got, err := refreshGamelists(context.Background(), nil, picked, func(f float64) { last = f })
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if want := (metadataTally{updated: 4, failed: 6, errored: true}); got != want {
		t.Errorf("tally = %+v, want %+v", got, want)
	}
	if last != 1 {
		t.Errorf("progress = %v", last)
	}
}

func TestToolsRows(t *testing.T) {
	cases := []struct {
		fw   string
		want []string
	}{
		{"muos", []string{"Download Missing Art", "Update Metadata", "Kid Mode"}},
		{"nextui", []string{"Download Missing Art", "Kid Mode"}},
	}
	for _, c := range cases {
		rows := toolsRows(loadFirmware(t, c.fw))
		var labels []string
		for _, r := range rows {
			labels = append(labels, r.label)
		}
		if len(labels) != len(c.want) {
			t.Fatalf("%s labels = %v, want %v", c.fw, labels, c.want)
		}
		for i := range labels {
			if labels[i] != c.want[i] {
				t.Errorf("%s labels = %v, want %v", c.fw, labels, c.want)
			}
		}
	}
	rows := toolsRows(loadFirmware(t, "muos"))
	if !rowByKey(rows, settingKeyDownloadMissingArt).leadsSomewhere() || !rowByKey(rows, settingKeyUpdateMetadata).leadsSomewhere() {
		t.Error("tool rows should lead somewhere")
	}
	kid := rowByKey(rows, settingKeyKidMode)
	if len(kid.options) != 2 || kid.options[0].DisplayName != "Disabled" || kid.options[1].DisplayName != "Enabled" {
		t.Errorf("kid options = %+v", kid.options)
	}
	if kid.get(config.Config{KidMode: true}) != true {
		t.Error("kid get")
	}
	if p := patchFor(rows, settingKeyKidMode, true); p.KidMode == nil || !*p.KidMode {
		t.Error("kid patch")
	}
}

func TestApplyKidModeSave(t *testing.T) {
	var live atomic.Bool
	applyKidModeSave(config.Config{}, config.Config{KidMode: true}, &live)
	if !live.Load() {
		t.Error("turning on should lock")
	}
	applyKidModeSave(config.Config{KidMode: true}, config.Config{}, &live)
	if live.Load() {
		t.Error("turning off should unlock")
	}
	applyKidModeSave(config.Config{KidMode: true}, config.Config{KidMode: true}, &live)
	if live.Load() {
		t.Error("unchanged should leave an unlocked session unlocked")
	}
}

func TestTallyArt(t *testing.T) {
	results := map[int]grout.FetchArtResult{
		1: {ArtResult: fetch.ArtResult{Written: []fetch.ArtFile{{Kind: firmware.ArtCover, Path: "a"}}}},
		2: {},
		3: {ArtResult: fetch.ArtResult{Failed: []firmware.ArtKind{firmware.ArtCover}}},
		4: {ArtResult: fetch.ArtResult{Written: []fetch.ArtFile{{Kind: firmware.ArtCover}}, Failed: []firmware.ArtKind{firmware.ArtPreview}}},
	}
	errs := map[int]error{5: errors.New("boom")}
	got := tallyArt(results, errs)
	want := artTally{written: 1, present: 1, failed: 3}
	if got != want {
		t.Errorf("tally = %+v, want %+v", got, want)
	}
}

func TestArtResultMessage(t *testing.T) {
	cases := []struct {
		tally artTally
		want  string
	}{
		{artTally{written: 3}, "Art written for 3 games"},
		{artTally{written: 3, present: 2}, "Art written for 3 games\n2 already had it"},
		{artTally{written: 3, present: 2, failed: 1}, "Art written for 3 games\n2 already had it\n1 failed\nCheck the logs for more info."},
		{artTally{failed: 4}, "Art written for 0 games\n4 failed\nCheck the logs for more info."},
	}
	for _, c := range cases {
		if got := artResultMessage(c.tally); got != c.want {
			t.Errorf("%+v = %q, want %q", c.tally, got, c.want)
		}
	}
}

func TestMetadataResultMessage(t *testing.T) {
	cases := []struct {
		tally metadataTally
		want  string
	}{
		{metadataTally{updated: 4}, "Updated metadata for 4 games"},
		{metadataTally{updated: 4, failed: 2}, "Updated metadata for 4 games\n2 failed\nCheck the logs for more info."},
		{metadataTally{failed: 2, errored: true}, "Could not update the metadata.\nCheck the logs for more info."},
		{metadataTally{updated: 1, failed: 2, errored: true}, "Updated metadata for 1 games\n2 failed\nCheck the logs for more info."},
	}
	for _, c := range cases {
		if got := metadataResultMessage(c.tally); got != c.want {
			t.Errorf("%+v = %q, want %q", c.tally, got, c.want)
		}
	}
}
