package ui

import (
	"errors"
	"testing"

	"github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/router"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/fetch"
)

func TestBiosRows(t *testing.T) {
	rows := biosRows([]fetch.BiosFile{
		{FirmwareID: 7, FileName: "scph1001.bin", Present: true},
		{FirmwareID: 9, FileName: "scph5501.bin"},
	})
	if len(rows) != 2 {
		t.Fatalf("rows = %d", len(rows))
	}
	if rows[0].Text != "scph1001.bin - Ready" || rows[0].Selected || rows[0].Metadata != 7 {
		t.Errorf("present row = %+v", rows[0])
	}
	if rows[1].Text != "scph5501.bin - Missing" || !rows[1].Selected || rows[1].Metadata != 9 {
		t.Errorf("missing row = %+v", rows[1])
	}
}

func TestBiosResult(t *testing.T) {
	cases := []struct {
		installed, failed int
		want              string
	}{
		{3, 0, "Successfully downloaded 3 BIOS file(s)."},
		{2, 1, "Successfully downloaded 2 BIOS file(s).\nFailed to download 1 BIOS file(s)."},
		{0, 2, "Failed to download 2 BIOS file(s)."},
	}
	for _, c := range cases {
		if got := biosResult(c.installed, c.failed); got != c.want {
			t.Errorf("biosResult(%d, %d) = %q, want %q", c.installed, c.failed, got, c.want)
		}
	}
}

func TestBiosCounts(t *testing.T) {
	files := []fetch.BiosFile{{FirmwareID: 1, Present: true}, {FirmwareID: 2}}
	installed, failed := biosCounts([]int{1, 2, 3}, files)
	if installed != 1 || failed != 2 {
		t.Errorf("counts = (%d, %d), want (1, 2)", installed, failed)
	}
}

func TestBiosLoadKind(t *testing.T) {
	cases := map[string]struct {
		err  error
		want OutcomeKind
	}{
		"unauthorized": {&grout.Error{Code: grout.CodeUnauthorized}, OutcomeSignedOut},
		"forbidden":    {&grout.Error{Code: grout.CodeForbidden}, OutcomeBack},
		"unreachable":  {&grout.Error{Code: grout.CodeServerUnreachable}, OutcomeBack},
		"other":        {errors.New("boom"), OutcomeBack},
	}
	for name, c := range cases {
		if got := biosLoadKind(c.err); got != c.want {
			t.Errorf("%s: biosLoadKind = %q, want %q", name, got, c.want)
		}
	}
}

func TestBiosRoutes(t *testing.T) {
	tbl, stack := newTable(), router.NewStack()
	tbl.transition(ScreenPlatforms, Outcome{Kind: OutcomeOpenPlatform}, stack)
	tbl.transition(ScreenGames, Outcome{Kind: OutcomeBios}, stack)
	step(t, tbl, stack, ScreenBios, OutcomeBack, ScreenGames)
	tbl.transition(ScreenGames, Outcome{Kind: OutcomeBios}, stack)
	next, _ := tbl.transition(ScreenBios, Outcome{Kind: OutcomeSignedOut}, stack)
	if next != ScreenSplash || !stack.IsEmpty() {
		t.Errorf("signed out next = %d len = %d", next, stack.Len())
	}
}
