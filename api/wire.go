package api

import (
	"fmt"
	"time"

	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/auth"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/fetch"
	"github.com/rommapp/grout/core/firmware"
	"github.com/rommapp/grout/core/library"
	"github.com/rommapp/grout/core/romm"
	"github.com/rommapp/grout/core/savesync"
	"github.com/rommapp/grout/core/savesync/engine"
)

type GameState string

const (
	GameStateNotDownloaded GameState = "not_downloaded"
	GameStatePartial       GameState = "partial"
	GameStateDownloaded    GameState = "downloaded"
)

type GameKind string

const (
	GameKindSingle GameKind = "single"
	GameKindMulti  GameKind = "multi"
	GameKindNested GameKind = "nested"
)

type CollectionKind string

const (
	CollectionKindRegular CollectionKind = "regular"
	CollectionKindSmart   CollectionKind = "smart"
	CollectionKindVirtual CollectionKind = "virtual"
)

type DownloadedGamesMode string

const (
	DownloadedGamesDoNothing DownloadedGamesMode = "do_nothing"
	DownloadedGamesMark      DownloadedGamesMode = "mark"
	DownloadedGamesFilter    DownloadedGamesMode = "filter"
)

type LogLevel string

const (
	LogLevelDebug LogLevel = "DEBUG"
	LogLevelInfo  LogLevel = "INFO"
	LogLevelError LogLevel = "ERROR"
)

type PairOutcome string

const (
	PairOutcomeApproved PairOutcome = "approved"
	PairOutcomeDenied   PairOutcome = "denied"
	PairOutcomeExpired  PairOutcome = "expired"
	PairOutcomeFailed   PairOutcome = "failed"
)

func PairOutcomes() []PairOutcome {
	return []PairOutcome{PairOutcomeApproved, PairOutcomeDenied, PairOutcomeExpired, PairOutcomeFailed}
}

func DownloadedGamesModes() []DownloadedGamesMode {
	return []DownloadedGamesMode{DownloadedGamesDoNothing, DownloadedGamesMark, DownloadedGamesFilter}
}

func LogLevels() []LogLevel {
	return []LogLevel{LogLevelDebug, LogLevelInfo, LogLevelError}
}

type StatusResult struct {
	ConfigSource  string `json:"config_source"`
	Host          string `json:"host"`
	ServerVersion string `json:"server_version"`
	Snapshots     bool   `json:"snapshots"`
}

type HostInfo struct {
	DisplayName        string `json:"display_name"`
	RootURI            string `json:"root_uri"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	HasToken           bool   `json:"has_token"`
	TokenName          string `json:"token_name"`
	TokenExpiresAt     string `json:"token_expires_at"`
	DeviceID           string `json:"device_id"`
	DeviceName         string `json:"device_name"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

type DirectoryMapping struct {
	Slug         string `json:"slug"`
	RelativePath string `json:"relative_path"`
}

type Settings struct {
	Hosts                  []HostInfo                  `json:"hosts"`
	DirectoryMappings      map[string]DirectoryMapping `json:"directory_mappings"`
	ShowRegularCollections bool                        `json:"show_regular_collections"`
	ShowSmartCollections   bool                        `json:"show_smart_collections"`
	ShowVirtualCollections bool                        `json:"show_virtual_collections"`
	DownloadedGames        DownloadedGamesMode         `json:"downloaded_games"`
	APITimeout             int                         `json:"api_timeout"`
	DownloadTimeout        int                         `json:"download_timeout"`
	LogLevel               LogLevel                    `json:"log_level"`
	PlatformOrder          []string                    `json:"platform_order"`

	DownloadArt                  bool                `json:"download_art"`
	UnzipDownloads               bool                `json:"unzip_downloads"`
	ArtKind                      config.ArtKind      `json:"art_kind"`
	DownloadArtScreenshotPreview bool                `json:"download_art_screenshot_preview"`
	DownloadSplashArt            config.ArtKind      `json:"download_splash_art"`
	AdditionalDownloads          AdditionalDownloads `json:"additional_downloads"`
	GamelistOmitsRegion          bool                `json:"gamelist_omits_region"`
}

type AdditionalDownloads struct {
	Marquee   config.ArtKind `json:"marquee"`
	Video     bool           `json:"video"`
	Thumbnail config.ArtKind `json:"thumbnail"`
	Bezel     bool           `json:"bezel"`
	Manual    bool           `json:"manual"`
	BoxBack   bool           `json:"boxback"`
	Fanart    bool           `json:"fanart"`
}

type FetchGameArgs struct {
	GameID int `json:"game_id"`
	FileID int `json:"file_id,omitempty"`
}

type GameIDArgs struct {
	GameID int `json:"game_id"`
}

type GamelistRefreshArgs struct {
	PlatformID int `json:"platform_id,omitempty"`
}

type ExitListArgs struct {
	Clear bool `json:"clear,omitempty"`
}

type ExitActionsResult struct {
	Actions []firmware.PendingAction `json:"actions"`
}

type PlatformIDArgs struct {
	PlatformID int `json:"platform_id"`
}

type FetchBiosResult struct {
	Files []fetch.BiosFile `json:"files"`
}

type HostArgs struct {
	DisplayName        string `json:"display_name"`
	RootURI            string `json:"root_uri"`
	Port               int    `json:"port"`
	Username           string `json:"username"`
	Token              string `json:"token"`
	InsecureSkipVerify bool   `json:"insecure_skip_verify"`
}

type DirectoryMappingArgs struct {
	FSSlug       string `json:"fs_slug"`
	Slug         string `json:"slug"`
	RelativePath string `json:"relative_path"`
	Enabled      bool   `json:"enabled"`
}

type RefreshArgs struct {
	Full bool `json:"full"`
	Scan bool `json:"scan"`
}

type RefreshSummary struct {
	Platforms        int      `json:"platforms"`
	Games            int      `json:"games"`
	Collections      int      `json:"collections"`
	Deleted          int      `json:"deleted"`
	FailedPlatforms  []string `json:"failed_platforms"`
	CollectionErrors []string `json:"collection_errors"`
	PurgeError       string   `json:"purge_error"`
}

type ScanResult struct {
	Files          int      `json:"files"`
	Matched        int      `json:"matched"`
	Platforms      int      `json:"platforms"`
	SkippedFolders []string `json:"skipped_folders"`
}

type RefreshResult struct {
	Refresh RefreshSummary `json:"refresh"`
	Scan    *ScanResult    `json:"scan"`
}

type PlatformsArgs struct {
	All bool `json:"all"`
}

type Platform struct {
	ID       int      `json:"id"`
	Slug     string   `json:"slug"`
	FSSlug   string   `json:"fs_slug"`
	Name     string   `json:"name"`
	RomCount int      `json:"rom_count"`
	Enabled  bool     `json:"enabled"`
	Proposed bool     `json:"proposed"`
	RomDirs  []string `json:"rom_dirs"`
}

type CollectionKey struct {
	Kind     CollectionKind `json:"kind"`
	RemoteID string         `json:"remote_id"`
}

type GamesQuery struct {
	PlatformID     int                 `json:"platform_id"`
	Collection     *CollectionKey      `json:"collection"`
	Search         string              `json:"search"`
	Filters        map[string][]string `json:"filters"`
	HideDownloaded bool                `json:"hide_downloaded"`
}

type GamesArgs struct {
	GamesQuery
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}

type Game struct {
	ID         int       `json:"id"`
	PlatformID int       `json:"platform_id"`
	Name       string    `json:"name"`
	Kind       GameKind  `json:"kind"`
	State      GameState `json:"state"`
}

type GamesResult struct {
	Total int    `json:"total"`
	Games []Game `json:"games"`
}

type FilterValuesArgs struct {
	Query GamesQuery `json:"query"`
	Dim   string     `json:"dim"`
}

type Collection struct {
	Kind     CollectionKind `json:"kind"`
	RemoteID string         `json:"remote_id"`
	Name     string         `json:"name"`
	Games    int            `json:"games"`
}

type GameStateArgs struct {
	GameID int `json:"game_id"`
}

type GameStateResult struct {
	State GameState `json:"state"`
}

type PairStartArgs struct {
	DeviceName string `json:"device_name"`
}

type PairStartResult struct {
	UserCode        string `json:"user_code"`
	VerificationURL string `json:"verification_url"`
	ExpiresAt       string `json:"expires_at"`
}

type PairWaitResult struct {
	Outcome        PairOutcome `json:"outcome"`
	Username       string      `json:"username"`
	DeviceID       string      `json:"device_id"`
	TokenExpiresAt string      `json:"token_expires_at"`
}

type ExchangeCodeArgs struct {
	Code string `json:"code"`
}

type ExchangeCodeResult struct {
	Username       string   `json:"username"`
	DeviceID       string   `json:"device_id"`
	TokenExpiresAt string   `json:"token_expires_at"`
	Scopes         []string `json:"scopes"`
}

type DeviceRegisterArgs struct {
	Name string `json:"name"`
}

type DeviceRegisterResult struct {
	DeviceID string `json:"device_id"`
	Name     string `json:"name"`
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func seconds(d config.DurationSeconds) int {
	return int(d.Duration() / time.Second)
}

func toStatus(s grout.Status) StatusResult {
	return StatusResult{
		ConfigSource:  s.ConfigSource,
		Host:          s.Host,
		ServerVersion: s.ServerVersion,
		Snapshots:     s.Snapshots,
	}
}

func toSettings(c config.Config) Settings {
	out := Settings{
		Hosts:                  []HostInfo{},
		DirectoryMappings:      map[string]DirectoryMapping{},
		ShowRegularCollections: c.ShowRegularCollections,
		ShowSmartCollections:   c.ShowSmartCollections,
		ShowVirtualCollections: c.ShowVirtualCollections,
		DownloadedGames:        toDownloadedGamesMode(c.DownloadedGames),
		APITimeout:             seconds(c.ApiTimeout),
		DownloadTimeout:        seconds(c.DownloadTimeout),
		LogLevel:               toLogLevel(c.LogLevel),
		PlatformOrder:          nonNil(append([]string(nil), c.PlatformOrder...)),

		DownloadArt:                  c.DownloadArt,
		UnzipDownloads:               c.UnzipDownloads,
		ArtKind:                      c.ArtKind,
		DownloadArtScreenshotPreview: c.DownloadArtScreenshotPreview,
		DownloadSplashArt:            c.DownloadSplashArt,
		GamelistOmitsRegion:          c.GamelistOmitsRegion,
		AdditionalDownloads: AdditionalDownloads{
			Marquee:   c.AdditionalDownloads.Marquee,
			Video:     c.AdditionalDownloads.Video,
			Thumbnail: c.AdditionalDownloads.Thumbnail,
			Bezel:     c.AdditionalDownloads.Bezel,
			Manual:    c.AdditionalDownloads.Manual,
			BoxBack:   c.AdditionalDownloads.BoxBack,
			Fanart:    c.AdditionalDownloads.Fanart,
		},
	}
	for _, h := range c.Hosts {
		out.Hosts = append(out.Hosts, HostInfo{
			DisplayName:        h.DisplayName,
			RootURI:            h.RootURI,
			Port:               h.Port,
			Username:           h.Username,
			HasToken:           h.Token != "",
			TokenName:          h.TokenName,
			TokenExpiresAt:     h.TokenExpiresAt,
			DeviceID:           h.DeviceID,
			DeviceName:         h.DeviceName,
			InsecureSkipVerify: h.InsecureSkipVerify,
		})
	}
	for slug, m := range c.DirectoryMappings {
		out.DirectoryMappings[slug] = DirectoryMapping{Slug: m.RomMSlug, RelativePath: m.RelativePath}
	}
	return out
}

func (a HostArgs) host() config.Host {
	return config.Host{
		DisplayName:        a.DisplayName,
		RootURI:            a.RootURI,
		Port:               a.Port,
		Username:           a.Username,
		Token:              a.Token,
		InsecureSkipVerify: a.InsecureSkipVerify,
	}
}

func toRefresh(r grout.RefreshResult) RefreshResult {
	out := RefreshResult{Refresh: RefreshSummary{
		Platforms:        r.Refresh.Platforms,
		Games:            r.Refresh.Games,
		Collections:      r.Refresh.Collections,
		Deleted:          r.Refresh.Deleted,
		FailedPlatforms:  nonNil(r.Refresh.FailedPlatforms),
		CollectionErrors: nonNil(r.Refresh.CollectionErrors),
		PurgeError:       r.Refresh.PurgeError,
	}}
	if r.Scan != nil {
		s := toScan(*r.Scan)
		out.Scan = &s
	}
	return out
}

func toScan(s library.ScanResult) ScanResult {
	return ScanResult{
		Files:          s.Files,
		Matched:        s.Matched,
		Platforms:      s.Platforms,
		SkippedFolders: nonNil(s.SkippedFolders),
	}
}

func toPlatforms(ps []library.Platform) []Platform {
	out := make([]Platform, 0, len(ps))
	for _, p := range ps {
		out = append(out, Platform{
			ID:       p.ID,
			Slug:     p.Slug,
			FSSlug:   p.FSSlug,
			Name:     p.Name,
			RomCount: p.RomCount,
			Enabled:  p.Enabled,
			Proposed: p.Proposed,
			RomDirs:  nonNil(p.RomDirs),
		})
	}
	return out
}

func toGameState(s library.DownloadState) GameState {
	switch s {
	case library.Partial:
		return GameStatePartial
	case library.Downloaded:
		return GameStateDownloaded
	}
	return GameStateNotDownloaded
}

func toGameKind(k library.GameKind) GameKind {
	switch k {
	case library.KindMulti:
		return GameKindMulti
	case library.KindNested:
		return GameKindNested
	}
	return GameKindSingle
}

func toGames(gs []library.Game) []Game {
	out := make([]Game, 0, len(gs))
	for _, g := range gs {
		out = append(out, Game{
			ID:         g.ID,
			PlatformID: g.PlatformID,
			Name:       g.Name,
			Kind:       toGameKind(g.Kind),
			State:      toGameState(g.State),
		})
	}
	return out
}

func toCollectionKind(k romm.CollectionKind) CollectionKind {
	switch k {
	case romm.CollectionSmart:
		return CollectionKindSmart
	case romm.CollectionVirtual:
		return CollectionKindVirtual
	}
	return CollectionKindRegular
}

func toCollections(rows []library.CollectionRow) []Collection {
	out := make([]Collection, 0, len(rows))
	for _, r := range rows {
		out = append(out, Collection{
			Kind:     toCollectionKind(r.Key.Kind),
			RemoteID: r.Key.RemoteID,
			Name:     r.Name,
			Games:    r.Games,
		})
	}
	return out
}

func (k CollectionKey) key() (library.CollectionKey, error) {
	var kind romm.CollectionKind
	switch k.Kind {
	case CollectionKindRegular:
		kind = romm.CollectionRegular
	case CollectionKindSmart:
		kind = romm.CollectionSmart
	case CollectionKindVirtual:
		kind = romm.CollectionVirtual
	default:
		return library.CollectionKey{}, badRequest(fmt.Errorf("unknown collection kind %q", k.Kind))
	}
	return library.CollectionKey{Kind: kind, RemoteID: k.RemoteID}, nil
}

func (q GamesQuery) query() (library.Query, error) {
	out := library.Query{
		PlatformID:     q.PlatformID,
		Search:         q.Search,
		HideDownloaded: q.HideDownloaded,
	}
	if q.Collection != nil {
		k, err := q.Collection.key()
		if err != nil {
			return out, err
		}
		out.Collection = &k
	}
	if len(q.Filters) > 0 {
		out.Filters = make(map[library.Dim][]string, len(q.Filters))
		for d, vs := range q.Filters {
			out.Filters[library.Dim(d)] = vs
		}
	}
	return out, nil
}

func toDownloadedGamesMode(m config.DownloadedGamesMode) DownloadedGamesMode {
	switch m {
	case config.DownloadedGamesModeMark:
		return DownloadedGamesMark
	case config.DownloadedGamesModeFilter:
		return DownloadedGamesFilter
	}
	return DownloadedGamesDoNothing
}

func (m DownloadedGamesMode) mode() (config.DownloadedGamesMode, error) {
	switch m {
	case DownloadedGamesDoNothing:
		return config.DownloadedGamesModeDoNothing, nil
	case DownloadedGamesMark:
		return config.DownloadedGamesModeMark, nil
	case DownloadedGamesFilter:
		return config.DownloadedGamesModeFilter, nil
	}
	return "", badRequest(fmt.Errorf("unknown downloaded games mode %q", m))
}

func toLogLevel(l config.LogLevel) LogLevel {
	switch l {
	case config.LogLevelDebug:
		return LogLevelDebug
	case config.LogLevelError:
		return LogLevelError
	}
	return LogLevelInfo
}

func (l LogLevel) level() (config.LogLevel, error) {
	switch l {
	case LogLevelDebug:
		return config.LogLevelDebug, nil
	case LogLevelInfo:
		return config.LogLevelInfo, nil
	case LogLevelError:
		return config.LogLevelError, nil
	}
	return "", badRequest(fmt.Errorf("unknown log level %q", l))
}

func toPairOutcome(o auth.Outcome) PairOutcome {
	switch o {
	case auth.OutcomeApproved:
		return PairOutcomeApproved
	case auth.OutcomeDenied:
		return PairOutcomeDenied
	case auth.OutcomeExpired:
		return PairOutcomeExpired
	}
	return PairOutcomeFailed
}

func toPairStart(p grout.PairPending) PairStartResult {
	return PairStartResult{
		UserCode:        p.UserCode,
		VerificationURL: p.VerificationURL,
		ExpiresAt:       p.ExpiresAt.UTC().Format(time.RFC3339),
	}
}

func toPairWait(r grout.PairResult) PairWaitResult {
	return PairWaitResult{
		Outcome:        toPairOutcome(r.Outcome),
		Username:       r.Username,
		DeviceID:       r.DeviceID,
		TokenExpiresAt: r.ExpiresAt,
	}
}

func toExchange(r grout.LoginResult) ExchangeCodeResult {
	return ExchangeCodeResult{
		Username:       r.Username,
		DeviceID:       r.DeviceID,
		TokenExpiresAt: r.ExpiresAt,
		Scopes:         nonNil(r.Scopes),
	}
}

type SyncArgs struct {
	GameID  int    `json:"game_id"`
	RomPath string `json:"rom_path"`
	Phase   string `json:"phase"`
	DryRun  bool   `json:"dry_run"`
}

type SyncResolveArgs struct {
	GameID  int    `json:"game_id"`
	RomPath string `json:"rom_path"`
	Choice  string `json:"choice"`
	DryRun  bool   `json:"dry_run"`
}

type SyncChooseArgs struct {
	GameID    int    `json:"game_id"`
	RomPath   string `json:"rom_path"`
	ChannelID string `json:"channel_id"`
}

type SyncGameArgs struct {
	GameID  int    `json:"game_id"`
	RomPath string `json:"rom_path"`
}

type SyncAction string

const (
	SyncActionNothing  = SyncAction(savesync.ActionNothing)
	SyncActionPush     = SyncAction(savesync.ActionPush)
	SyncActionAdopt    = SyncAction(savesync.ActionAdopt)
	SyncActionDownload = SyncAction(savesync.ActionDownload)
	SyncActionConflict = SyncAction(savesync.ActionConflict)
	SyncActionSkip     = SyncAction(savesync.ActionSkip)
)

func SyncActions() []SyncAction {
	var out []SyncAction
	for _, a := range savesync.Actions() {
		out = append(out, SyncAction(a))
	}
	return out
}

type SyncOutcome string

const (
	SyncOutcomeDone     = SyncOutcome(engine.OutcomeDone)
	SyncOutcomePlanned  = SyncOutcome(engine.OutcomePlanned)
	SyncOutcomeDeferred = SyncOutcome(engine.OutcomeDeferred)
	SyncOutcomeRecorded = SyncOutcome(engine.OutcomeRecorded)
	SyncOutcomeSkipped  = SyncOutcome(engine.OutcomeSkipped)
	SyncOutcomeFailed   = SyncOutcome(engine.OutcomeFailed)
)

func SyncOutcomes() []SyncOutcome {
	var out []SyncOutcome
	for _, o := range engine.Outcomes() {
		out = append(out, SyncOutcome(o))
	}
	return out
}

type SyncReason string

const (
	SyncReasonNothingNoSave             = SyncReason(savesync.ReasonNothingNoSave)
	SyncReasonNothingUpToDate           = SyncReason(savesync.ReasonNothingUpToDate)
	SyncReasonPushEmptyChannel          = SyncReason(savesync.ReasonPushEmptyChannel)
	SyncReasonPushLocalChanged          = SyncReason(savesync.ReasonPushLocalChanged)
	SyncReasonAdoptMatchesCurrent       = SyncReason(savesync.ReasonAdoptMatchesCurrent)
	SyncReasonDownloadFirstSync         = SyncReason(savesync.ReasonDownloadFirstSync)
	SyncReasonDownloadLocalMissing      = SyncReason(savesync.ReasonDownloadLocalMissing)
	SyncReasonDownloadServerAhead       = SyncReason(savesync.ReasonDownloadServerAhead)
	SyncReasonConflictFirstSync         = SyncReason(savesync.ReasonConflictFirstSync)
	SyncReasonConflictBothChanged       = SyncReason(savesync.ReasonConflictBothChanged)
	SyncReasonConflictMoved             = SyncReason(savesync.ReasonConflictMoved)
	SyncReasonConflictMovedFromOlder    = SyncReason(savesync.ReasonConflictMovedFromOlder)
	SyncReasonConflictHardcoreDowngrade = SyncReason(savesync.ReasonConflictHardcoreDowngrade)
	SyncReasonNeedsChannelChoice        = SyncReason(savesync.ReasonNeedsChannelChoice)
	SyncReasonNeedsSigilChoice          = SyncReason(savesync.ReasonNeedsSigilChoice)
	SyncReasonUntracked                 = SyncReason(savesync.ReasonUntracked)
	SyncReasonUnsupported               = SyncReason(savesync.ReasonUnsupported)
	SyncReasonFailed                    = SyncReason(savesync.ReasonFailed)
)

func SyncReasons() []SyncReason {
	var out []SyncReason
	for _, r := range savesync.Reasons() {
		out = append(out, SyncReason(r))
	}
	return out
}

type SyncLine struct {
	GameID        int         `json:"game_id"`
	Game          string      `json:"game"`
	RomFileID     int         `json:"rom_file_id"`
	RomPath       string      `json:"rom_path"`
	ChannelID     string      `json:"channel_id"`
	ChannelLabel  string      `json:"channel_label"`
	Format        string      `json:"format"`
	Shape         string      `json:"shape"`
	Emulator      string      `json:"emulator"`
	LocalHash     string      `json:"local_hash"`
	RecordedHash  string      `json:"recorded_hash"`
	ServerCurrent *int        `json:"server_current"`
	ServerHash    string      `json:"server_hash"`
	Action        SyncAction  `json:"action"`
	Reason        SyncReason  `json:"reason"`
	Outcome       SyncOutcome `json:"outcome"`
	Snapshot      *int        `json:"snapshot"`
	SavePath      string      `json:"save_path"`
	Backup        string      `json:"backup"`
	Error         string      `json:"error"`
}

type SyncReport struct {
	Phase  string     `json:"phase"`
	DryRun bool       `json:"dry_run"`
	Lines  []SyncLine `json:"lines"`
}

type SyncSnapshot struct {
	ID          int    `json:"id"`
	CreatedAt   string `json:"created_at"`
	Device      string `json:"device"`
	IsHardcore  bool   `json:"is_hardcore"`
	Format      string `json:"format"`
	Shape       string `json:"shape"`
	ContentHash string `json:"content_hash"`
}

type SyncChannel struct {
	ID         string        `json:"id"`
	Label      string        `json:"label"`
	IsOwn      bool          `json:"is_own"`
	IsHardcore bool          `json:"is_hardcore"`
	InUse      bool          `json:"in_use"`
	Current    *SyncSnapshot `json:"current"`
}

type SyncChannelsResult struct {
	Channels []SyncChannel `json:"channels"`
}

func toSyncReport(r engine.Report) SyncReport {
	lines := make([]SyncLine, 0, len(r.Lines))
	for _, l := range r.Lines {
		lines = append(lines, SyncLine{
			GameID:        l.GameID,
			Game:          l.Game,
			RomFileID:     l.RomFileID,
			RomPath:       l.RomPath,
			ChannelID:     l.ChannelID,
			ChannelLabel:  l.ChannelLabel,
			Format:        string(l.Format),
			Shape:         string(l.Shape),
			Emulator:      l.Emulator,
			LocalHash:     l.LocalHash,
			RecordedHash:  l.RecordedHash,
			ServerCurrent: l.ServerCurrent,
			ServerHash:    l.ServerHash,
			Action:        SyncAction(l.Action),
			Reason:        SyncReason(l.Reason),
			Outcome:       SyncOutcome(l.Outcome),
			Snapshot:      l.Snapshot,
			SavePath:      l.SavePath,
			Backup:        l.Backup,
			Error:         l.Error,
		})
	}
	return SyncReport{Phase: string(r.Phase), DryRun: r.DryRun, Lines: lines}
}

func toSyncChannels(chs []engine.ChannelInfo) SyncChannelsResult {
	out := make([]SyncChannel, 0, len(chs))
	for _, c := range chs {
		sc := SyncChannel{ID: c.ID, Label: c.Label, IsOwn: c.IsOwn, IsHardcore: c.IsHardcore, InUse: c.InUse}
		if c.Current != nil {
			sc.Current = toSyncSnapshot(*c.Current)
		}
		out = append(out, sc)
	}
	return SyncChannelsResult{Channels: out}
}

func toSyncSnapshot(s romm.Snapshot) *SyncSnapshot {
	out := &SyncSnapshot{
		ID:         s.ID,
		CreatedAt:  s.CreatedAt.UTC().Format(time.RFC3339),
		IsHardcore: s.IsHardcore,
	}
	if s.Device != nil && s.Device.Name != nil {
		out.Device = *s.Device.Name
	}
	if s.Save != nil {
		out.Format = string(s.Save.Format)
		out.Shape = string(s.Save.Shape)
		out.ContentHash = s.Save.ContentHash
	}
	return out
}
