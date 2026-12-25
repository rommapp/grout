package grout

import (
	"context"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
)

type StartupState string

const (
	StartupNoServer          StartupState = "no_server"
	StartupSignedOut         StartupState = "signed_out"
	StartupUnreachable       StartupState = "unreachable"
	StartupTooOld            StartupState = "too_old"
	StartupNeedsRegistration StartupState = "needs_registration"
	StartupReady             StartupState = "ready"
)

func StartupStates() []StartupState {
	return []StartupState{StartupNoServer, StartupSignedOut, StartupUnreachable, StartupTooOld, StartupNeedsRegistration, StartupReady}
}

type SignedOutReason string

const (
	SignedOutNoToken  SignedOutReason = "no_token"
	SignedOutExpired  SignedOutReason = "expired"
	SignedOutRejected SignedOutReason = "rejected"
)

func SignedOutReasons() []SignedOutReason {
	return []SignedOutReason{SignedOutNoToken, SignedOutExpired, SignedOutRejected}
}

type Startup struct {
	State         StartupState
	SignedOut     SignedOutReason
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
	client := g.newClient(cfg)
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
	if upgraded, ok := upgradedHost(host, hb.FinalURL); ok {
		if err := g.updateHostAt(host.URL(), func(h *config.Host) {
			h.RootURI = upgraded.RootURI
			h.Port = upgraded.Port
		}); err != nil {
			return out, err
		}
		host = upgraded
		client = hostClient(cfg, host)
		out.Host = host.URL()
	}
	if !hb.Snapshots() {
		out.State = StartupTooOld
		return out, nil
	}
	if host.Token == "" {
		out.State = StartupSignedOut
		out.SignedOut = SignedOutNoToken
		return out, nil
	}
	if expired(host.TokenExpiresAt) {
		out.State = StartupSignedOut
		out.SignedOut = SignedOutExpired
		return out, nil
	}
	me, err := client.Me(ctx)
	switch {
	case err == nil:
		out.State = StartupReady
		if host.DeviceID == "" {
			out.State = StartupNeedsRegistration
		}
		out.Username = me.Username
		return out, nil
	case romm.IsUnauthorized(err):
		out.State = StartupSignedOut
		out.SignedOut = SignedOutRejected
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

func upgradedHost(h config.Host, final *url.URL) (config.Host, bool) {
	base, err := url.Parse(h.URL())
	if err != nil || !romm.IsSchemeUpgrade(base, final) {
		return h, false
	}
	root, err := url.Parse(h.RootURI)
	if err != nil {
		return h, false
	}
	root.Scheme = "https"
	root.Host = final.Hostname()
	if strings.Contains(root.Host, ":") {
		root.Host = "[" + root.Host + "]"
	}
	h.RootURI = root.String()
	h.Port = 0
	if p := final.Port(); p != "" {
		port, err := strconv.Atoi(p)
		if err != nil {
			return h, false
		}
		h.Port = port
	}
	return h, true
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
