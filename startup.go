package grout

import (
	"context"
	"os"
	"time"

	"github.com/rommapp/grout/core/romm"
)

type StartupState string

const (
	StartupNoServer    StartupState = "no_server"
	StartupSignedOut   StartupState = "signed_out"
	StartupUnreachable StartupState = "unreachable"
	StartupTooOld      StartupState = "too_old"
	StartupReady       StartupState = "ready"
)

func StartupStates() []StartupState {
	return []StartupState{StartupNoServer, StartupSignedOut, StartupUnreachable, StartupTooOld, StartupReady}
}

type Startup struct {
	State         StartupState
	Host          string
	Cause         romm.Cause
	ServerVersion string
	Username      string
}

func (g *Grout) Startup(ctx context.Context) (Startup, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return Startup{}, err
	}
	defer end()
	cfg, _ := g.settings()
	client := newClient(cfg)
	if client == nil {
		return Startup{State: StartupNoServer}, nil
	}
	host := cfg.Hosts[0]
	out := Startup{Host: host.URL()}
	hb, err := client.Heartbeat(ctx)
	if err != nil {
		return unreachable(ctx, out, err)
	}
	out.ServerVersion = hb.System.Version
	if !hb.Snapshots() {
		out.State = StartupTooOld
		return out, nil
	}
	if host.Token == "" || expired(host.TokenExpiresAt) {
		out.State = StartupSignedOut
		return out, nil
	}
	me, err := client.Me(ctx)
	switch {
	case err == nil:
		out.State = StartupReady
		out.Username = me.Username
		return out, nil
	case romm.IsUnauthorized(err):
		out.State = StartupSignedOut
		return out, nil
	}
	return unreachable(ctx, out, err)
}

func unreachable(ctx context.Context, out Startup, err error) (Startup, error) {
	wrapped := classify(ctx, err, CodeServerUnreachable)
	if code := CodeOf(wrapped); code == CodeCancelled || code == CodeStorage {
		return out, wrapped
	}
	out.State = StartupUnreachable
	out.Cause = romm.CauseOf(err)
	return out, nil
}

func expired(expiresAt string) bool {
	t, err := time.Parse(time.RFC3339, expiresAt)
	return err == nil && t.Before(time.Now())
}

func (g *Grout) DefaultDeviceName() string {
	cfg, _ := g.settings()
	if len(cfg.Hosts) > 0 && cfg.Hosts[0].DeviceName != "" {
		return cfg.Hosts[0].DeviceName
	}
	if name, err := os.Hostname(); err == nil && name != "" {
		return name
	}
	return "Grout"
}
