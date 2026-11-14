package main

import (
	"context"

	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// herdrPaneProbe adapts a herdr.Client to board.PaneProbe.
type herdrPaneProbe struct {
	client *herdr.Client
}

// State implements board.PaneProbe by calling herdr.Client.PaneState.
func (p *herdrPaneProbe) State(ctx context.Context, pane string) (board.PaneStatus, error) {
	st, err := p.client.PaneState(ctx, pane)
	if err != nil {
		return board.PaneStatus{}, err
	}
	return board.PaneStatus{
		Exists:   st.Exists,
		HasAgent: st.HasAgent,
		Status:   st.Status,
	}, nil
}

// makeBoardProbe adapts a herdr client to a board.PaneProbe.
func makeBoardProbe(client *herdr.Client) board.PaneProbe {
	return &herdrPaneProbe{client: client}
}
