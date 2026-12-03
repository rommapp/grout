package grout

import (
	"net/url"
	"strconv"
)

func (g *Grout) GamePage(gameID int) (string, error) {
	cfg, _ := g.settings()
	h, err := requireHost(cfg)
	if err != nil {
		return "", err
	}
	page, err := url.JoinPath(h.URL(), "rom", strconv.Itoa(gameID))
	if err != nil {
		return "", newError(CodeInternal, err)
	}
	return page, nil
}
