package grout

import (
	"context"
	"errors"
	"fmt"
	"net/url"

	"github.com/rommapp/grout/core/auth"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
)

type Status struct {
	ConfigSource  string
	Host          string
	ServerVersion string
	Snapshots     bool
}

func (g *Grout) Status(ctx context.Context) (Status, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return Status{}, err
	}
	defer end()
	g.log.Debug("checking server status")
	cfg, src := g.settings()
	st, _, err := g.connect(ctx, cfg, src)
	return st, err
}

func (g *Grout) connect(ctx context.Context, cfg *config.Config, src config.Source) (Status, *romm.Client, error) {
	st := Status{ConfigSource: src.String()}
	client := g.newClient(cfg)
	if client == nil {
		return st, nil, newError(CodeNotConfigured, errNoHost)
	}
	st.Host = cfg.Hosts[0].URL()
	hb, err := client.Heartbeat(ctx)
	if err != nil {
		return st, nil, classify(ctx, err, CodeServerUnreachable)
	}
	st.ServerVersion = hb.System.Version
	st.Snapshots = hb.Snapshots()
	if err := hb.RequireSnapshots(); err != nil {
		return st, nil, newError(CodeServerTooOld, err)
	}
	return st, client, nil
}

func (g *Grout) Settings() config.Config {
	cfg, _ := g.settings()
	return *cloneConfig(cfg)
}

func (g *Grout) SetHost(h config.Host) error {
	_, end, err := g.begin(context.Background())
	if err != nil {
		return err
	}
	defer end()
	if err := validateHostURL(h); err != nil {
		return err
	}
	h.TokenExpiresAt = auth.NormalizeExpiry(h.TokenExpiresAt)
	moved := false
	err = g.update(func(c *config.Config) error {
		if len(c.Hosts) == 0 {
			c.Hosts = []config.Host{h}
			moved = true
		} else {
			old := c.Hosts[0]
			moved = old.URL() != h.URL()
			c.Hosts[0] = mergeHost(old, h, moved)
		}
		return nil
	})
	if err == nil && moved {
		g.pairMu.Lock()
		g.pending = nil
		g.pairMu.Unlock()
		if err := g.clearCovers(); err != nil {
			g.log.Warn("cover cleanup failed", "err", err)
		}
	}
	return err
}

func validateHostURL(h config.Host) error {
	u, err := url.Parse(h.RootURI)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return newError(CodeBadRequest, fmt.Errorf("host url %q must be an http or https url", h.RootURI))
	}
	return nil
}

type HostCheck struct {
	SignInAccepted bool
	ServerVersion  string
}

func (g *Grout) CheckHost(ctx context.Context, h config.Host) (HostCheck, error) {
	ctx, end, err := g.begin(ctx)
	if err != nil {
		return HostCheck{}, err
	}
	defer end()
	if err := validateHostURL(h); err != nil {
		return HostCheck{}, err
	}
	cfg, _ := g.settings()
	if len(cfg.Hosts) > 0 {
		h = mergeHost(cfg.Hosts[0], h, false)
	}
	client := hostClient(cfg, h)
	hb, err := client.Heartbeat(ctx)
	if err != nil {
		return HostCheck{}, classify(ctx, err, CodeServerUnreachable)
	}
	res := HostCheck{ServerVersion: hb.System.Version}
	if err := hb.RequireSnapshots(); err != nil {
		return res, newError(CodeServerTooOld, err)
	}
	if h.Token == "" {
		return res, nil
	}
	_, err = client.Me(ctx)
	switch {
	case err == nil:
		res.SignInAccepted = true
	case romm.IsUnauthorized(err) && ctx.Err() == nil:
	default:
		return res, classify(ctx, err, CodeServerUnreachable)
	}
	return res, nil
}

func (g *Grout) MoveHost(h config.Host) error {
	_, end, err := g.begin(context.Background())
	if err != nil {
		return err
	}
	defer end()
	if err := validateHostURL(h); err != nil {
		return err
	}
	h.TokenExpiresAt = auth.NormalizeExpiry(h.TokenExpiresAt)
	return g.update(func(c *config.Config) error {
		if len(c.Hosts) == 0 {
			c.Hosts = []config.Host{h}
		} else {
			c.Hosts[0] = mergeHost(c.Hosts[0], h, false)
		}
		return nil
	})
}

func mergeHost(old, h config.Host, moved bool) config.Host {
	h.ClientDeviceID = old.ClientDeviceID
	switch {
	case !moved && h.Token == "":
		h.Token = old.Token
		h.TokenName = old.TokenName
		h.TokenExpiresAt = old.TokenExpiresAt
		h.Username = old.Username
		h.DeviceID = old.DeviceID
		h.DeviceName = old.DeviceName
		h.DeviceClientVersion = old.DeviceClientVersion
	case moved && (h.Token == "" || h.Token == old.Token):
		clearSignIn(&h)
	}
	return h
}

func (g *Grout) SetDirectoryMapping(fsSlug string, m *config.DirectoryMapping) error {
	_, end, err := g.begin(context.Background())
	if err != nil {
		return err
	}
	defer end()
	if fsSlug == "" {
		return newError(CodeBadRequest, errors.New("platform slug is required"))
	}
	return g.update(func(c *config.Config) error {
		if m == nil {
			delete(c.DirectoryMappings, fsSlug)
			return nil
		}
		if c.DirectoryMappings == nil {
			c.DirectoryMappings = map[string]config.DirectoryMapping{}
		}
		c.DirectoryMappings[fsSlug] = *m
		return nil
	})
}
