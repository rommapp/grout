package catalog

import (
	"fmt"
	"slices"
	"strings"

	"grout/cache"
	"grout/romm"
	"grout/settings"
	"grout/textmatch"
)

// GameEntry is one row of the games list.
type GameEntry struct {
	// Game is the rom itself, left as it came, so callers can key off its
	// identity rather than off anything shown on screen.
	Game romm.Rom
	// Name is what to show: the rom's readable name, prefixed with its platform
	// when a collection mixes several. Download and multi-file markers are
	// glyphs the screen owns and are not in here.
	Name string
	// Downloaded is only filled in when the config asks for the markers, since
	// answering costs a look at the card for every game in the list.
	Downloaded DownloadState
	// MultipleFiles marks a game holding several selectable versions.
	MultipleFiles bool
}

// GameList is everything a games screen needs to draw itself.
type GameList struct {
	Entries []GameEntry
	// Title names what is being browsed, without the search and filter
	// prefixes the screen adds.
	Title string
	// AllMappedOut means the collection had games but none of them are on a
	// platform the user has mapped a folder for. That needs its own message,
	// since "no games" would be misleading.
	AllMappedOut bool
	// AllDownloaded means hiding downloaded games is what emptied the list.
	AllDownloaded bool
}

// BrowseRequest asks for the list of games to show.
type BrowseRequest struct {
	Config     settings.Config
	Games      []romm.Rom
	Platform   romm.Platform
	Collection romm.Collection
	Filter     cache.GameFilter
	Search     string
}

// IsCollection reports whether a collection is set, real or virtual.
func IsCollection(c romm.Collection) bool {
	return c.ID != 0 || c.VirtualID != ""
}

// Browse decides which games a screen shows and what each one is called.
func Browse(request BrowseRequest) GameList {
	games := sortedByName(request.Games)

	if request.Filter.HasMetadataFilters() {
		games = applyMetadataFilter(games, request)
	}

	list := GameList{Title: request.Platform.Name}

	if HidesDownloaded(request.Config, request.Filter) {
		// Only a game that is entirely on the card is hidden. Hiding one whose
		// later discs are still missing would leave no way to finish it.
		before := len(games)
		games = slices.DeleteFunc(games, func(game romm.Rom) bool {
			return DownloadStateOf(request.Config, game) == FullyDownloaded
		})
		list.AllDownloaded = before > 0 && len(games) == 0
	}

	if IsCollection(request.Collection) {
		before := len(games)
		games = slices.DeleteFunc(games, func(game romm.Rom) bool {
			_, mapped := request.Config.DirectoryMappings[game.PlatformFSSlug]
			return !mapped
		})
		list.AllMappedOut = before > 0 && len(games) == 0
		list.Title = collectionTitle(request.Collection, request.Platform)
	}

	if request.Search != "" {
		games = FilterByName(games, request.Search)
	}

	list.Entries = entriesFor(request, games)
	return list
}

// sortedByName copies the games and orders them the way they are read, leaving
// the caller's slice alone: it is the unfiltered list the screen hands back.
func sortedByName(games []romm.Rom) []romm.Rom {
	sorted := slices.Clone(games)
	slices.SortFunc(sorted, func(a, b romm.Rom) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})
	return sorted
}

// applyMetadataFilter narrows the list by genre, region and the rest, which
// only the cache can answer.
//
// A collection is narrowed by intersection, since its membership is its own
// and the cache query cannot express it. A cache that cannot answer leaves the
// list as it was, which shows too much rather than too little.
func applyMetadataFilter(games []romm.Rom, request BrowseRequest) []romm.Rom {
	manager := cache.GetCacheManager()
	if manager == nil {
		return games
	}

	filter := request.Filter
	filter.PlatformID = request.Platform.ID

	matched, err := manager.GetFilteredGames(filter)
	if err != nil {
		return games
	}

	if !IsCollection(request.Collection) {
		return sortedByName(matched)
	}

	allowed := make(map[int]struct{}, len(matched))
	for _, game := range matched {
		allowed[game.ID] = struct{}{}
	}
	return slices.DeleteFunc(games, func(game romm.Rom) bool {
		_, ok := allowed[game.ID]
		return !ok
	})
}

// collectionTitle names a collection, and the platform too once one has been
// picked out of it.
func collectionTitle(collection romm.Collection, platform romm.Platform) string {
	if platform.ID == 0 {
		return collection.Name
	}
	return fmt.Sprintf("%s - %s", collection.Name, platform.Name)
}

// entryName is a game's readable name with its regions, or with every tag of
// its file when the config asks for them.
func entryName(config settings.Config, game romm.Rom) string {
	if !config.ShowFileTags {
		return textmatch.PrepareRomName(game.Name, game.Regions)
	}

	return textmatch.ListRomName(game.Name, taggedFileName(game), game.Regions)
}

// taggedFileName is the file name whose tags describe a game. A rom in a folder
// of its own has fs_name naming the folder, which often carries no tags, so
// when the folder holds a single version that file speaks for the game. A
// multi-disc game, or a folder of several versions, has no one file that does,
// and keeps the folder's name.
func taggedFileName(game romm.Rom) string {
	if !game.HasMultipleFiles {
		if versions := game.PlayableFiles(); len(versions) == 1 && versions[0].FileName != "" {
			return versions[0].FileName
		}
	}

	if game.FsNameNoExt != "" {
		return game.FsNameNoExt
	}
	return game.FsName
}

func entriesFor(request BrowseRequest, games []romm.Rom) []GameEntry {
	// A collection with no platform picked mixes them, so each row says which
	// one it came from.
	unified := IsCollection(request.Collection) && request.Platform.ID == 0
	marked := request.Config.DownloadedGames == settings.DownloadedGamesModeMark

	entries := make([]GameEntry, 0, len(games))
	for _, game := range games {
		name := entryName(request.Config, game)
		if unified {
			name = fmt.Sprintf("[%s] %s", game.PlatformFSSlug, name)
		}

		entry := GameEntry{
			Game:          game,
			Name:          name,
			MultipleFiles: game.HasNestedSingleFile,
		}
		if marked {
			entry.Downloaded = DownloadStateOf(request.Config, game)
		}
		entries = append(entries, entry)
	}

	return entries
}

// PlatformGroup is a platform and the games of it in some list.
type PlatformGroup struct {
	Name   string
	FSSlug string
	Games  []romm.Rom
}

// GroupByPlatform gathers games under their platform, keeping only platforms
// the user has a folder mapped for, and orders both the groups and the games
// within them by name.
//
// A platform with no mapping is left out rather than shown empty: there is
// nowhere on the device for its games to be.
func GroupByPlatform(games []romm.Rom, platforms []romm.Platform) []PlatformGroup {
	known := make(map[string]bool, len(platforms))
	for _, platform := range platforms {
		known[platform.FSSlug] = true
	}
	return groupByPlatform(games, func(fsSlug string) bool { return known[fsSlug] })
}

// groupByPlatform is the grouping itself, with what counts as a platform worth
// keeping left to the caller.
func groupByPlatform(games []romm.Rom, keep func(fsSlug string) bool) []PlatformGroup {
	byslug := make(map[string]*PlatformGroup)
	for _, game := range games {
		if !keep(game.PlatformFSSlug) {
			continue
		}

		group, ok := byslug[game.PlatformFSSlug]
		if !ok {
			name := game.PlatformDisplayName
			if name == "" {
				name = game.PlatformFSSlug
			}
			group = &PlatformGroup{Name: name, FSSlug: game.PlatformFSSlug}
			byslug[game.PlatformFSSlug] = group
		}
		group.Games = append(group.Games, game)
	}

	groups := make([]PlatformGroup, 0, len(byslug))
	for _, group := range byslug {
		slices.SortFunc(group.Games, func(a, b romm.Rom) int {
			return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		})
		groups = append(groups, *group)
	}
	slices.SortFunc(groups, func(a, b PlatformGroup) int {
		return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
	})

	return groups
}

// Reordered returns the platforms in the order they now appear, or nil when
// nothing moved.
//
// The list the user dragged is compared against the one they started with, so
// a run that changed nothing does not rewrite the saved order.
func Reordered(original, shown []romm.Platform) []romm.Platform {
	if len(shown) != len(original) {
		return nil
	}

	moved := false
	for i := range original {
		if original[i].FSSlug != shown[i].FSSlug {
			moved = true
			break
		}
	}
	if !moved {
		return nil
	}

	return slices.Clone(shown)
}

// HidesDownloaded reports whether a browse leaves out games already on the
// device: the filters screen's choice if one was made, else the setting.
func HidesDownloaded(config settings.Config, filter cache.GameFilter) bool {
	if filter.HideDownloaded != nil {
		return *filter.HideDownloaded
	}
	return config.DownloadedGames == settings.DownloadedGamesModeFilter
}
