package installs

import (
	"testing"
	"time"
)

type manualClock struct{ t time.Time }

func (c *manualClock) now() time.Time { return c.t }

func (c *manualClock) advance(d time.Duration) { c.t = c.t.Add(d) }

func newManualClock() *manualClock {
	return &manualClock{t: time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)}
}

func wantNext(t *testing.T, s *Schedule, c *manualClock, d time.Duration) {
	t.Helper()
	if got := s.Next().Sub(c.now()); got != d {
		t.Fatalf("next in %v, want %v", got, d)
	}
}

func TestScheduleFirstClaimIsNow(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	wantNext(t, s, c, 0)
}

func TestScheduleBacksOff(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	for _, d := range []time.Duration{120, 240, 480, 480, 480} {
		s.Claimed()
		wantNext(t, s, c, d*time.Second)
		c.advance(d * time.Second)
	}
}

func TestScheduleActive(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	s.Claimed()
	for range 4 {
		start := c.now()
		for range 6 {
			c.advance(5 * time.Second)
			s.Input()
			if got := s.Next().Sub(start); got != 30*time.Second {
				t.Fatalf("next %v after the claim, want 30s", got)
			}
		}
		s.Claimed()
		wantNext(t, s, c, 30*time.Second)
	}
}

func TestScheduleInputAfterQuiet(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	s.Claimed()
	c.advance(45 * time.Second)
	wantNext(t, s, c, 75*time.Second)
	s.Input()
	wantNext(t, s, c, 0)
}

func TestScheduleInputResetsBackoff(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	for _, d := range []time.Duration{120, 240, 480} {
		s.Claimed()
		c.advance(d * time.Second)
	}
	s.Input()
	s.Claimed()
	wantNext(t, s, c, 30*time.Second)
	c.advance(30 * time.Second)
	s.Claimed()
	wantNext(t, s, c, 120*time.Second)
}

func TestScheduleOverrides(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(10*time.Second, 60*time.Second, c.now)
	for _, d := range []time.Duration{60, 60} {
		s.Claimed()
		wantNext(t, s, c, d*time.Second)
		c.advance(d * time.Second)
	}
	s.Input()
	s.Claimed()
	wantNext(t, s, c, 10*time.Second)
}

func TestScheduleOffScheduleClaimKeepsStep(t *testing.T) {
	c := newManualClock()
	s := NewSchedule(30*time.Second, 480*time.Second, c.now)
	s.Claimed()
	for range 10 {
		c.advance(30 * time.Second)
		s.ClaimedOffSchedule()
		wantNext(t, s, c, 120*time.Second)
	}
	c.advance(120 * time.Second)
	s.Claimed()
	wantNext(t, s, c, 240*time.Second)
}
