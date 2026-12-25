package installs

import "time"

var idleSteps = []time.Duration{120 * time.Second, 240 * time.Second}

type Schedule struct {
	active, idleMax time.Duration
	now             func() time.Time
	lastClaim       time.Time
	lastInput       time.Time
	claimed         bool
	idle            int
}

func NewSchedule(active, idleMax time.Duration, now func() time.Time) *Schedule {
	return &Schedule{active: active, idleMax: idleMax, now: now}
}

func (s *Schedule) Input() {
	s.lastInput = s.now()
	s.idle = 0
}

func (s *Schedule) Claimed() {
	s.lastClaim = s.now()
	s.claimed = true
	if s.lastInput.IsZero() || s.lastClaim.Sub(s.lastInput) >= s.active {
		s.idle++
	}
}

func (s *Schedule) ClaimedOffSchedule() {
	if !s.claimed {
		s.Claimed()
		return
	}
	s.lastClaim = s.now()
}

func (s *Schedule) Next() time.Time {
	return s.nextAt(s.now())
}

func (s *Schedule) Due(now time.Time) bool {
	return !s.nextAt(now).After(now)
}

func (s *Schedule) nextAt(now time.Time) time.Time {
	if !s.claimed {
		return now
	}
	wait := s.active
	if s.idle > 0 {
		wait = s.idleMax
		if s.idle <= len(idleSteps) {
			wait = min(idleSteps[s.idle-1], s.idleMax)
		}
	}
	next := s.lastClaim.Add(wait)
	if next.Before(now) {
		return now
	}
	return next
}
