package ui

import (
	"errors"
	"strings"

	gaba "github.com/BrandonKowalski/gabagool/v2/pkg/gabagool"
)

func (s *screens) search(input any) (any, error) {
	in := outcomeOf(input)
	res, err := gaba.Keyboard(in.Query.Search, localize("help_exit_text", "Press any button to close help"))
	if errors.Is(err, gaba.ErrCancelled) {
		return Outcome{Kind: OutcomeCancelled, Query: in.Query, Title: in.Title, GameID: in.GameID, Unified: in.Unified}, nil
	}
	if err != nil {
		return nil, err
	}
	q := in.Query
	q.Search = strings.TrimSpace(res.Text)
	return Outcome{Kind: OutcomeApplied, Query: q, Title: in.Title, Unified: in.Unified}, nil
}
