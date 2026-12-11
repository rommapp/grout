package ui

import (
	"testing"
	"time"
)

func TestRelativeTime(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	cases := []struct {
		ago  time.Duration
		want string
	}{
		{-time.Minute, "Just now"},
		{0, "Just now"},
		{time.Second, "1 second ago"},
		{42 * time.Second, "42 seconds ago"},
		{time.Minute, "1 minute ago"},
		{59 * time.Minute, "59 minutes ago"},
		{time.Hour, "1 hour ago"},
		{23 * time.Hour, "23 hours ago"},
		{24 * time.Hour, "1 day ago"},
		{6 * 24 * time.Hour, "6 days ago"},
		{7 * 24 * time.Hour, "Dec 4, 2026"},
		{400 * 24 * time.Hour, "Nov 6, 2025"},
	}
	for _, c := range cases {
		if got := relativeTime(now, now.Add(-c.ago)); got != c.want {
			t.Errorf("%s ago = %q, want %q", c.ago, got, c.want)
		}
	}
}
