package ui

import (
	"fmt"
	"time"

	"github.com/rommapp/grout/core/library"
)

func cursorIndex(games []library.Game, gameID int) int {
	for i, g := range games {
		if g.ID == gameID {
			return i
		}
	}
	return 0
}

func releaseDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("January 2, 2006")
}

func rating(r float64) string {
	if r == 0 {
		return ""
	}
	return fmt.Sprintf("%.1f/100", r)
}

func fileSize(b int64) string {
	const unit int64 = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := unit, 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func listTitle(name string, q library.Query, hideDefault bool) string {
	if q.Search != "" {
		return localizeWith("games_list_search_prefix", `[Search: "{{.Query}}"]`, map[string]any{"Query": q.Search}) + " " + name
	}
	if len(q.Filters) > 0 || q.HideDownloaded != hideDefault {
		return localize("games_list_filtered", "[Filtered]") + " " + name
	}
	return name
}
