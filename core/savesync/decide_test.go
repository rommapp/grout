package savesync

import (
	"slices"
	"testing"

	"github.com/rommapp/grout/core/romm"
)

func ptr(n int) *int { return &n }

func sameIntPtr(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func TestDecide(t *testing.T) {
	a := Hashes{Content: "aaaa", Identity: "aaaa"}
	b := Hashes{Content: "bbbb", Identity: "bbbb"}
	c := Hashes{Content: "cccc", Identity: "cccc"}
	cases := []struct {
		reason Reason
		in     Input
		snap   *int
	}{
		{"nothing-no-save", Input{}, nil},
		{"push-empty-channel", Input{Local: &a}, nil},
		{"download-first-sync", Input{Current: &Point{ID: 5, Save: &a}}, ptr(5)},
		{"adopt-matches-current", Input{Current: &Point{ID: 5, Save: &a}, Local: &a}, ptr(5)},
		{"conflict-first-sync", Input{Current: &Point{ID: 5, Save: &a}, Local: &b}, ptr(5)},
		{"nothing-up-to-date", Input{Held: &Point{ID: 5, Save: &a}, Current: &Point{ID: 5, Save: &a}, Local: &a}, nil},
		{"push-local-changed", Input{Held: &Point{ID: 5, Save: &a}, Current: &Point{ID: 5, Save: &a}, Local: &b}, ptr(5)},
		{"download-local-missing", Input{Held: &Point{ID: 5, Save: &a}, Current: &Point{ID: 5, Save: &a}}, ptr(5)},
		{"download-server-ahead", Input{Held: &Point{ID: 4, Save: &a}, Current: &Point{ID: 5, Save: &b}, Local: &a}, ptr(5)},
		{"adopt-changed-to-current", Input{Held: &Point{ID: 4, Save: &a}, Current: &Point{ID: 5, Save: &b}, Local: &b}, ptr(5)},
		{"conflict-both-changed", Input{Held: &Point{ID: 4, Save: &a}, Current: &Point{ID: 5, Save: &b}, Local: &c}, ptr(5)},
	}
	for _, c := range cases {
		t.Run(string(c.reason), func(t *testing.T) {
			d := Decide(c.in)
			if d.Reason != c.reason || d.Action != c.reason.Action() || !sameIntPtr(d.Snapshot, c.snap) {
				t.Fatalf("got %+v", d)
			}
		})
	}
}

func TestDecideClockOnlyChangeIsUnchanged(t *testing.T) {
	a := Hashes{Content: "aaaa", Identity: "aaaa"}
	clock := Hashes{Content: "cccc", Identity: "aaaa"}
	d := Decide(Input{Held: &Point{ID: 5, Save: &a}, Current: &Point{ID: 5, Save: &a}, Local: &clock})
	if d.Reason != "nothing-up-to-date" {
		t.Fatalf("got %+v", d)
	}
}

func TestDecideHeldOlderLocalMissingDownloads(t *testing.T) {
	a := Hashes{Content: "aaaa", Identity: "aaaa"}
	d := Decide(Input{Held: &Point{ID: 4, Save: &a}, Current: &Point{ID: 5, Save: &a}})
	if d.Reason != "download-server-ahead" || !sameIntPtr(d.Snapshot, ptr(5)) {
		t.Fatalf("got %+v", d)
	}
}

func TestDecideHeldWithoutSaveAndLocalIsDirty(t *testing.T) {
	a := Hashes{Content: "aaaa", Identity: "aaaa"}
	d := Decide(Input{Held: &Point{ID: 5}, Current: &Point{ID: 5}, Local: &a})
	if d.Reason != "push-local-changed" {
		t.Fatalf("got %+v", d)
	}
}

func TestPushConflict(t *testing.T) {
	current := &romm.Snapshot{ID: 9}
	cases := []struct {
		reason Reason
		r      romm.PushResult
		snap   *int
	}{
		{"conflict-moved", romm.PushResult{Kind: romm.PushMoved, Reason: romm.ReasonMoved, Current: current}, ptr(9)},
		{"conflict-moved-from-older", romm.PushResult{Kind: romm.PushMoved, Reason: romm.ReasonMovedFromOlder, Current: current}, ptr(9)},
		{"conflict-hardcore-downgrade", romm.PushResult{Kind: romm.PushHardcoreDowngrade}, nil},
	}
	for _, c := range cases {
		t.Run(string(c.reason), func(t *testing.T) {
			d, ok := PushConflict(c.r)
			if !ok || d.Reason != c.reason || d.Action != ActionConflict || !sameIntPtr(d.Snapshot, c.snap) {
				t.Fatalf("got %+v %v", d, ok)
			}
		})
	}
	for _, k := range []romm.PushKind{romm.PushWritten, romm.PushUnchanged, romm.PushMissing, romm.PushParentNotFound} {
		if _, ok := PushConflict(romm.PushResult{Kind: k}); ok {
			t.Fatalf("%s reported a conflict", k)
		}
	}
}

func TestEveryReasonHasDescriptionAndAction(t *testing.T) {
	seen := map[Reason]bool{}
	for _, r := range Reasons() {
		if seen[r] {
			t.Fatalf("duplicate %s", r)
		}
		seen[r] = true
		if r.Description() == "" || !slices.Contains(Actions(), r.Action()) {
			t.Fatalf("%s: %q %q", r, r.Description(), r.Action())
		}
	}
	if len(Reasons()) != 20 {
		t.Fatalf("%d reasons", len(Reasons()))
	}
}

func TestSkipReasonsSkip(t *testing.T) {
	for _, r := range []Reason{ReasonNeedsChannelChoice, ReasonNeedsSigilChoice, ReasonUntracked, ReasonUnsupported, ReasonSkipLegacySaves, ReasonFailed} {
		if r.Action() != ActionSkip {
			t.Fatalf("%s: %q", r, r.Action())
		}
	}
}
