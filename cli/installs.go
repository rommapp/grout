package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rommapp/grout/api"
	"github.com/rommapp/grout/core/installs"

	"github.com/spf13/cobra"
)

func newInstallsCmd(env Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "installs",
		Short: "Install games sent from RomM",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			env.Stderr.Write([]byte(cmd.UsageString()))
			return &exitError{code: ExitUsage}
		},
	}
	var mode string
	var active, idleMax int
	watch := &cobra.Command{
		Use:   "watch --mode live|adaptive",
		Short: "Install games as RomM sends them, until interrupted",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			m, err := parseInstallsMode(mode)
			if err != nil {
				return err
			}
			if active < 0 {
				return fmt.Errorf("--active-seconds must not be negative, got %d", active)
			}
			if idleMax < 0 {
				return fmt.Errorf("--idle-max-seconds must not be negative, got %d", idleMax)
			}
			payload, err := json.Marshal(api.InstallsWatchArgs{Mode: m, ActiveSeconds: active, IdleMaxSeconds: idleMax})
			if err != nil {
				return err
			}
			return finish(installsCall(cmd.Context(), env, "installs.watch", payload, true))
		},
	}
	watch.Flags().StringVar(&mode, "mode", "", "live or adaptive")
	watch.Flags().IntVar(&active, "active-seconds", 0, "claim interval while in use (default 30)")
	watch.Flags().IntVar(&idleMax, "idle-max-seconds", 0, "longest claim interval while idle (default 480)")
	check := &cobra.Command{
		Use:   "check",
		Short: "Install the games waiting on RomM, then exit",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return finish(installsCall(cmd.Context(), env, "installs.check", nil, false))
		},
	}
	cmd.AddCommand(watch, check)
	return cmd
}

func parseInstallsMode(s string) (installs.Mode, error) {
	switch m := installs.Mode(s); m {
	case installs.ModeLive, installs.ModeAdaptive:
		return m, nil
	}
	return "", fmt.Errorf("--mode must be one of %s, %s, got %q", installs.ModeLive, installs.ModeAdaptive, s)
}

func installsCall(ctx context.Context, env Env, method string, payload []byte, untilInterrupted bool) ExitCode {
	return withServer(ctx, env, false, func(s *api.Server) ExitCode {
		raw := s.Call(ctx, method, payload, func(e api.Event) { printInstallEvent(env, time.Now(), e) })
		code := codeOfEnvelope(raw)
		if code == "" || (untilInterrupted && code == api.CodeCancelled && ctx.Err() != nil) {
			return ExitOK
		}
		return print(env, raw)
	})
}

func printInstallEvent(env Env, at time.Time, e api.Event) {
	switch e.Type {
	case api.EventInstallsOnline:
		fmt.Fprintf(env.Stdout, "%d online %t via=%s\n", at.Unix(), e.Online != nil && *e.Online, e.Via)
	case api.EventInstall:
		line := fmt.Sprintf("%d install %s game=%d platform=%q name=%q", at.Unix(), e.State, e.GameID, e.Platform, e.Name)
		if e.Reason != "" {
			line += fmt.Sprintf(" reason=%q", e.Reason)
		}
		fmt.Fprintln(env.Stdout, line)
	}
}
