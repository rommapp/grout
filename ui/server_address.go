package ui

import (
	"context"
	"errors"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/core/romm"
)

var (
	drawServerFormFn = drawServerForm
	checkHost        = (*grout.Grout).CheckHost
	moveHost         = (*grout.Grout).MoveHost
	setHost          = (*grout.Grout).SetHost
)

var validateHost = (*screens).runHostCheck

func (s *screens) runHostCheck(edited config.Host) processed[grout.HostCheck] {
	return process(s.ctx, localize("server_address_validating", "Validating new server address..."), gaba.ProcessMessageOptions{
		ShowThemeBackground: true,
	}, func(ctx context.Context) (grout.HostCheck, error) {
		return checkHost(s.g, ctx, edited)
	})
}

func hostCheckMessage(err error, host, version string) string {
	switch grout.CodeOf(err) {
	case grout.CodeServerUnreachable:
		return causeMessage(grout.CauseOf(err), host)
	case grout.CodeForbidden:
		return causeMessage(romm.CauseForbidden, host)
	case grout.CodeServerTooOld:
		return tooOldMessage(version)
	case grout.CodeBadRequest:
		return setHostMessage(err)
	}
	return unexpectedMessage()
}

func (s *screens) changeServerAddress() (OutcomeKind, error) {
	var host config.Host
	if cfg := s.g.Settings(); len(cfg.Hosts) > 0 {
		host = cfg.Hosts[0]
	}
	for {
		edited, err := drawServerFormFn(host, false)
		if errors.Is(err, gaba.ErrCancelled) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		host = edited
		res := validateHost(s, edited)
		if !res.done || s.stopped() {
			return "", nil
		}
		if res.err != nil {
			gaba.GetLogger().Error("server address check failed", "error", res.err)
			showAdvancedMessage(hostCheckMessage(res.err, edited.URL(), res.value.ServerVersion), footerContinue())
			continue
		}
		if res.value.SignInAccepted {
			err = moveHost(s.g, edited)
		} else {
			err = setHost(s.g, edited)
		}
		if err != nil {
			gaba.GetLogger().Error("server address save failed", "error", err)
			showAdvancedMessage(flowErrorMessage(err, edited.URL()), footerContinue())
			continue
		}
		if res.value.SignInAccepted {
			return "", nil
		}
		s.stopBackgroundRefresh()
		return OutcomeSignedOut, nil
	}
}

func (s *screens) signedOutOn(err error) OutcomeKind {
	if grout.CodeOf(err) != grout.CodeUnauthorized {
		return ""
	}
	s.stopBackgroundRefresh()
	return OutcomeSignedOut
}
