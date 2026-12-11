package ui

import "time"

var clock = time.Now

func countAgo(n int, oneID, oneFallback, manyID, manyFallback string) string {
	if n == 1 {
		return localize(oneID, oneFallback)
	}
	return localizeWith(manyID, manyFallback, map[string]any{"Count": n})
}

func relativeTime(now, t time.Time) string {
	d := now.Sub(t)
	switch {
	case d < time.Second:
		return localize("reltime_just_now", "Just now")
	case d < time.Minute:
		return countAgo(int(d/time.Second), "reltime_second", "1 second ago", "reltime_seconds", "{{.Count}} seconds ago")
	case d < time.Hour:
		return countAgo(int(d/time.Minute), "reltime_minute", "1 minute ago", "reltime_minutes", "{{.Count}} minutes ago")
	case d < 24*time.Hour:
		return countAgo(int(d/time.Hour), "reltime_hour", "1 hour ago", "reltime_hours", "{{.Count}} hours ago")
	case d < 7*24*time.Hour:
		return countAgo(int(d/(24*time.Hour)), "reltime_day", "1 day ago", "reltime_days", "{{.Count}} days ago")
	}
	return t.In(now.Location()).Format(localize("reltime_date_layout", "Jan 2, 2006"))
}
