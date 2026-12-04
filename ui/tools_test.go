package ui

import (
	"errors"
	"sync/atomic"
	"testing"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware"
)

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
	if got := artResultMessage(artTally{written: 3, present: 2}); got != "Art written for 3 games, 2 already had it." {
		t.Errorf("message = %q", got)
	}
	want := "Art written for 3 games, 2 already had it.\n1 failed. Check the logs for more info."
	if got := artResultMessage(artTally{written: 3, present: 2, failed: 1}); got != want {
		t.Errorf("message = %q", got)
	}
}

func TestMetadataResultMessage(t *testing.T) {
	cases := []struct {
		tally metadataTally
		want  string
	}{
		{metadataTally{updated: 4}, "Updated metadata for 4 games."},
		{metadataTally{updated: 4, failed: 2}, "Updated metadata for 4 games, 2 failed.\nCheck the logs for more info."},
		{metadataTally{failed: 2, errored: true}, "Could not update the metadata.\nCheck the logs for more info."},
		{metadataTally{updated: 1, failed: 2, errored: true}, "Updated metadata for 1 games, 2 failed.\nCheck the logs for more info."},
	}
	for _, c := range cases {
		if got := metadataResultMessage(c.tally); got != c.want {
			t.Errorf("%+v = %q, want %q", c.tally, got, c.want)
		}
	}
}
