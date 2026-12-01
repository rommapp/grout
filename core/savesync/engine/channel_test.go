package engine

import (
	"regexp"
	"testing"
	"time"

	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
)

var channelBase = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func testChannel(id, label string, own bool, currentHours int) romm.Channel {
	c := romm.Channel{ID: id, Label: label, IsOwn: own, UpdatedAt: channelBase}
	if currentHours >= 0 {
		c.Current = &romm.Snapshot{CreatedAt: channelBase.Add(time.Duration(currentHours) * time.Hour)}
	}
	return c
}

func TestPickChosenChannel(t *testing.T) {
	chs := []romm.Channel{testChannel("a", "default", true, 1), testChannel("b", "Shared", false, 0)}
	p := PickChannel(chs, "a", "b", "")
	if p.Channel == nil || p.Channel.ID != "b" || p.Create || p.Seeded != "" || p.Reason != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestReasonNeedsChannelChoice(t *testing.T) {
	chs := []romm.Channel{testChannel("a", "default", true, 1)}
	p := PickChannel(chs, "a", "gone", "")
	if p.Reason != savesync.ReasonNeedsChannelChoice || p.Channel != nil || p.Create || p.Seeded != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestPickRecorded(t *testing.T) {
	chs := []romm.Channel{testChannel("a", "default", true, 5), testChannel("b", "Speedrun", true, 0)}
	p := PickChannel(chs, "b", "", "")
	if p.Channel == nil || p.Channel.ID != "b" || p.Create {
		t.Fatalf("got %+v", p)
	}
}

func TestPickRecordedGoneFallsToDefault(t *testing.T) {
	chs := []romm.Channel{testChannel("a", "default", true, 1)}
	p := PickChannel(chs, "gone", "", "")
	if p.Channel == nil || p.Channel.ID != "a" || p.Create || p.Seeded != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestPickDefaultNewestCurrent(t *testing.T) {
	chs := []romm.Channel{
		testChannel("none", "default", true, -1),
		testChannel("old", "default", true, 1),
		testChannel("new", "Default", true, 2),
		testChannel("speed", "Speedrun", true, 9),
	}
	p := PickChannel(chs, "", "", "")
	if p.Channel == nil || p.Channel.ID != "new" {
		t.Fatalf("got %+v", p)
	}
}

func TestPickIgnoresOthersDefault(t *testing.T) {
	chs := []romm.Channel{testChannel("x", "default", false, 3)}
	p := PickChannel(chs, "", "", "")
	if p.Channel != nil || !p.Create {
		t.Fatalf("got %+v", p)
	}
}

func TestPickLegacyLabelSeeds(t *testing.T) {
	chs := []romm.Channel{
		testChannel("d", "default", true, 9),
		testChannel("s1", "Speedrun", true, 1),
		testChannel("s2", "speedrun", true, 2),
		testChannel("s3", "speedrun", false, 8),
	}
	p := PickChannel(chs, "", "", "SPEEDRUN")
	if p.Channel == nil || p.Channel.ID != "s2" || p.Seeded != "s2" || p.Create {
		t.Fatalf("got %+v", p)
	}
}

func TestPickLegacyLabelMissingFallsBack(t *testing.T) {
	chs := []romm.Channel{testChannel("d", "default", true, 1)}
	p := PickChannel(chs, "", "", "nothing")
	if p.Channel == nil || p.Channel.ID != "d" || p.Seeded != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestPickCreatesWhenNone(t *testing.T) {
	p := PickChannel(nil, "", "", "")
	if p.Channel != nil || !p.Create || p.Reason != "" || p.Seeded != "" {
		t.Fatalf("got %+v", p)
	}
}

func TestNewChannelIDFormat(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	a, err := NewChannelID()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewChannelID()
	if err != nil {
		t.Fatal(err)
	}
	if !re.MatchString(a) || !re.MatchString(b) || a == b {
		t.Fatalf("got %q %q", a, b)
	}
}
