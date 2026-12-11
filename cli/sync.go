package cli

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/rommapp/grout/api"

	"github.com/spf13/cobra"
)

type syncChoice string

const (
	syncChoiceKeepLocal  syncChoice = "keep-local"
	syncChoiceKeepRemote syncChoice = "keep-remote"
)

func syncChoices() []syncChoice {
	return []syncChoice{syncChoiceKeepLocal, syncChoiceKeepRemote}
}

type syncPhase string

const (
	syncPhaseAll  syncPhase = "all"
	syncPhasePre  syncPhase = "pre"
	syncPhasePost syncPhase = "post"
)

func syncPhases() []syncPhase {
	return []syncPhase{syncPhaseAll, syncPhasePre, syncPhasePost}
}

func (c syncChoice) wire() string {
	switch c {
	case syncChoiceKeepLocal:
		return "keep_local"
	case syncChoiceKeepRemote:
		return "keep_server"
	}
	return ""
}

func parseSyncChoice(s string) (syncChoice, error) {
	c := syncChoice(s)
	if slices.Contains(syncChoices(), c) {
		return c, nil
	}
	names := make([]string, 0, len(syncChoices()))
	for _, v := range syncChoices() {
		names = append(names, string(v))
	}
	return "", fmt.Errorf("--choice must be one of %s, got %q", strings.Join(names, ", "), s)
}

func (p syncPhase) source() api.SyncSource {
	if p == syncPhasePre || p == syncPhasePost {
		return api.SyncSourceLaunch
	}
	return api.SyncSourceCLI
}

func parseSyncPhase(s string) (syncPhase, error) {
	p := syncPhase(s)
	if slices.Contains(syncPhases(), p) {
		return p, nil
	}
	names := make([]string, 0, len(syncPhases()))
	for _, v := range syncPhases() {
		names = append(names, string(v))
	}
	return "", fmt.Errorf("--phase must be one of %s, got %q", strings.Join(names, ", "), s)
}

type syncRef struct {
	path string
	game int
}

func (r *syncRef) bind(cmd *cobra.Command) {
	cmd.Flags().StringVar(&r.path, "path", "", "the ROM's path on the card")
	cmd.Flags().IntVar(&r.game, "game", 0, "the RomM game id")
}

func (r *syncRef) check() error {
	if r.path != "" && r.game != 0 {
		return fmt.Errorf("give --path or --game, not both")
	}
	if r.path == "" && r.game == 0 {
		return fmt.Errorf("give --path or --game")
	}
	if r.game < 0 {
		return fmt.Errorf("--game must be a positive integer, got %d", r.game)
	}
	return nil
}

func reportExit(r api.SyncReport, countUntracked bool) ExitCode {
	var kinds []ExitCode
	add := func(c ExitCode) {
		if !slices.Contains(kinds, c) {
			kinds = append(kinds, c)
		}
	}
	for _, l := range r.Lines {
		outcome := l.Outcome
		reason := l.Reason
		if outcome == api.SyncOutcomeRecorded || (outcome == api.SyncOutcomePlanned && l.Action == api.SyncActionConflict) {
			add(ExitPending)
		}
		if reason == api.SyncReasonNeedsChannelChoice {
			add(ExitChannelChoice)
		}
		if reason == api.SyncReasonNeedsSigilChoice {
			add(ExitSigilChoice)
		}
		if reason == api.SyncReasonUnsupported {
			add(ExitUnsupported)
		}
		if outcome == api.SyncOutcomeFailed {
			add(ExitFailedLines)
		}
		if reason == api.SyncReasonUntracked && countUntracked {
			add(ExitUntracked)
		}
	}
	switch len(kinds) {
	case 0:
		return ExitOK
	case 1:
		return kinds[0]
	}
	return ExitMixed
}

func syncCall(cmd *cobra.Command, env Env, method string, args any, countUntracked, reported bool) error {
	payload, err := json.Marshal(args)
	if err != nil {
		return err
	}
	return finish(withServer(cmd.Context(), env, false, func(s *api.Server) ExitCode {
		raw := s.Call(cmd.Context(), method, payload, nil)
		code := print(env, raw)
		if code != ExitOK || !reported {
			return code
		}
		var e struct {
			Result api.SyncReport `json:"result"`
		}
		if err := json.Unmarshal(raw, &e); err != nil {
			return ExitServer
		}
		return reportExit(e.Result, countUntracked)
	}))
}

func newSyncCmd(env Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "sync",
		Short: "Sync saves with the server",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env.Stderr.Write([]byte(cmd.UsageString()))
			return &exitError{code: ExitUsage}
		},
	}

	var romRef syncRef
	var phase string
	var romDry bool
	rom := &cobra.Command{
		Use:   "rom (--path <rom> | --game <id>)",
		Short: "Sync the save of one game",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := romRef.check(); err != nil {
				return err
			}
			p, err := parseSyncPhase(phase)
			if err != nil {
				return err
			}
			return syncCall(cmd, env, "sync.run", api.SyncArgs{GameID: romRef.game, RomPath: romRef.path, Phase: string(p), DryRun: romDry, Source: p.source()}, true, true)
		},
	}
	romRef.bind(rom)
	rom.Flags().StringVar(&phase, "phase", string(syncPhaseAll), "which half to run: all, pre or post")
	rom.Flags().BoolVar(&romDry, "dry-run", false, "report what would happen without changing anything")

	var allDry bool
	all := &cobra.Command{
		Use:   "all",
		Short: "Sync the saves of every game on the card",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return syncCall(cmd, env, "sync.run", api.SyncArgs{Phase: string(syncPhaseAll), DryRun: allDry, Source: api.SyncSourceCLI}, false, true)
		},
	}
	all.Flags().BoolVar(&allDry, "dry-run", false, "report what would happen without changing anything")

	var resolveRef syncRef
	var choice string
	var resolveDry bool
	resolve := &cobra.Command{
		Use:   "resolve (--path <rom> | --game <id>) --choice keep-local|keep-remote",
		Short: "Settle a pending conflict",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := resolveRef.check(); err != nil {
				return err
			}
			c, err := parseSyncChoice(choice)
			if err != nil {
				return err
			}
			return syncCall(cmd, env, "sync.resolve", api.SyncResolveArgs{GameID: resolveRef.game, RomPath: resolveRef.path, Choice: c.wire(), DryRun: resolveDry, Source: api.SyncSourceCLI}, true, true)
		},
	}
	resolveRef.bind(resolve)
	resolve.Flags().StringVar(&choice, "choice", "", "keep-local or keep-remote")
	resolve.Flags().BoolVar(&resolveDry, "dry-run", false, "report what would happen without changing anything")

	var chooseRef syncRef
	var channel string
	var automatic bool
	choose := &cobra.Command{
		Use:   "choose (--path <rom> | --game <id>) (--channel <channel-id> | --automatic)",
		Short: "Pick the channel a game syncs to",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := chooseRef.check(); err != nil {
				return err
			}
			if channel != "" && automatic {
				return fmt.Errorf("give --channel or --automatic, not both")
			}
			if channel == "" && !automatic {
				return fmt.Errorf("give --channel or --automatic")
			}
			return syncCall(cmd, env, "sync.choose_channel", api.SyncChooseArgs{GameID: chooseRef.game, RomPath: chooseRef.path, ChannelID: channel, Source: api.SyncSourceCLI}, true, true)
		},
	}
	chooseRef.bind(choose)
	choose.Flags().StringVar(&channel, "channel", "", "the channel id to use")
	choose.Flags().BoolVar(&automatic, "automatic", false, "let Grout pick the channel again")

	var channelsRef syncRef
	channels := &cobra.Command{
		Use:   "channels (--path <rom> | --game <id>)",
		Short: "List the channels a game can sync to",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := channelsRef.check(); err != nil {
				return err
			}
			return syncCall(cmd, env, "sync.channels", api.SyncGameArgs{GameID: channelsRef.game, RomPath: channelsRef.path}, false, false)
		},
	}
	channelsRef.bind(channels)

	history := &cobra.Command{
		Use:   "history [id]",
		Short: "List past sync runs, or show one run's lines",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				return syncCall(cmd, env, "sync.history_run", api.SyncHistoryRunArgs{ID: args[0]}, false, false)
			}
			return syncCall(cmd, env, "sync.history", nil, false, false)
		},
	}

	conflicts := &cobra.Command{
		Use:   "conflicts",
		Short: "List the conflicts waiting for a choice",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return syncCall(cmd, env, "sync.conflicts", nil, false, false)
		},
	}

	var timelineRef syncRef
	var cursor string
	timeline := &cobra.Command{
		Use:   "timeline (--path <rom> | --game <id>) [--cursor <c>]",
		Short: "List a game's save snapshots, newest first",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := timelineRef.check(); err != nil {
				return err
			}
			return syncCall(cmd, env, "sync.timeline", api.SyncTimelineArgs{GameID: timelineRef.game, RomPath: timelineRef.path, Cursor: cursor}, false, false)
		},
	}
	timelineRef.bind(timeline)
	timeline.Flags().StringVar(&cursor, "cursor", "", "the next value from the previous page")

	cmd.AddCommand(rom, all, resolve, choose, channels, history, conflicts, timeline)
	return cmd
}
