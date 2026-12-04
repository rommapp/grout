package ui

import (
	"context"
	"errors"
	"os"
	"time"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
	buttons "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool/constants"
	"github.com/rommapp/grout"
	"github.com/rommapp/grout/core/config"
	"github.com/rommapp/grout/version"
)

const (
	repositoryURL = "https://github.com/rommapp/grout"
	infoQRSize    = 256
)

func (s *screens) info(any) (any, error) {
	res := process(s.ctx, localize("info_loading", "Loading Grout Info..."), gaba.ProcessMessageOptions{ShowThemeBackground: true},
		func(ctx context.Context) (grout.Status, error) { return s.g.Status(ctx) })
	if s.stopped() {
		return nil, s.ctx.Err()
	}
	rommVersion := infoServerVersion(res.value, res.err)
	var host config.Host
	if hosts := s.g.Settings().Hosts; len(hosts) > 0 {
		host = hosts[0]
	}
	qr, err := stageQR("grout-info-qr-*.png", repositoryURL, infoQRSize)
	if err != nil {
		gaba.GetLogger().Error("unable to stage the repository QR code", "error", err)
		qr = ""
	} else {
		defer os.Remove(qr)
	}
	options := gaba.DefaultInfoScreenOptions()
	options.Sections = infoSections(version.Get(), s.g.Firmware().Def.Name, host, rommVersion, qr)
	options.ShowThemeBackground = false
	options.ShowScrollbar = true
	options.ActionButton = buttons.VirtualButtonX
	options.AllowAction = true
	options.ConfirmButton = buttons.VirtualButtonUnassigned
	result, err := gaba.DetailScreen("", options, infoFooter())
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeBack}, nil
	}
	if err != nil {
		return nil, err
	}
	if result.Action == gaba.DetailActionTriggered {
		return Outcome{Kind: OutcomeSignOut}, nil
	}
	return Outcome{Kind: OutcomeBack}, nil
}

func infoServerVersion(st grout.Status, err error) string {
	if err != nil {
		gaba.GetLogger().Error("unable to read the server version", "error", err)
	}
	return st.ServerVersion
}

func infoFooter() []gaba.FooterHelpItem {
	return []gaba.FooterHelpItem{footerBack(), footerItem("X", "button_sign_out", "Sign out")}
}

func infoSections(build version.BuildInfo, firmware string, host config.Host, rommVersion, qrcode string) []gaba.Section {
	sections := []gaba.Section{
		gaba.NewInfoSection("Grout", []gaba.MetadataItem{
			{Label: localize("info_version", "Version"), Value: build.Version},
			{Label: localize("info_commit", "Commit"), Value: build.GitCommit},
			{Label: localize("info_build_date", "Build Date"), Value: build.BuildDate},
			{Label: localize("info_firmware", "Firmware"), Value: firmware},
		}),
		gaba.NewInfoSection("RomM", serverFacts(host, rommVersion)),
	}
	if qrcode != "" {
		sections = append(sections, gaba.NewImageSection(
			localize("info_repository", "GitHub Repository"),
			qrcode, infoQRSize, infoQRSize, buttons.TextAlignCenter,
		))
	}
	return sections
}

func serverFacts(host config.Host, rommVersion string) []gaba.MetadataItem {
	facts := []gaba.MetadataItem{
		{Label: localize("info_server", "Server"), Value: host.RootURI},
		{Label: localize("info_user", "User"), Value: host.Username},
	}
	if host.TokenName != "" {
		facts = append(facts, gaba.MetadataItem{Label: localize("info_token_name", "Token"), Value: host.TokenName})
	}
	facts = append(facts, gaba.MetadataItem{Label: localize("info_token_expires", "Expires"), Value: tokenExpiry(host.TokenExpiresAt)})
	if rommVersion == "" {
		rommVersion = localize("info_unknown", "Unknown")
	}
	return append(facts, gaba.MetadataItem{Label: localize("info_romm_version", "Version"), Value: rommVersion})
}

func tokenExpiry(expiresAt string) string {
	if expiresAt == "" {
		return localize("info_token_never_expires", "Never")
	}
	if parsed, err := time.Parse(time.RFC3339, expiresAt); err == nil {
		return parsed.Local().Format("2006-01-02 15:04")
	}
	return expiresAt
}
