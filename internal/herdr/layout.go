package herdr

import (
	"context"

	"github.com/mfh7/anjir/v2/internal/herdr/internal/layout"
)

// layoutConfig returns the layout settings of the client as the layout
// package's config, read at call time.
func (c *Client) layoutConfig() layout.Config {
	return layout.Config{
		WorkerColumn:   c.WorkerColumn,
		TopPane:        c.TopPane,
		TopPaneMinRows: c.TopPaneMinRows,
		MinManagerCols: c.MinManagerCols,
		RunsBoard:      c.runsBoard,
	}
}

// Rebalance moves the pane heights of the column containing anyPane toward
// their targets. The targets are an equal share of the column, or the floor of
// the client's top pane when that pane opens the column. Rebalance nudges one
// boundary at a time and rereads layout after each resize because herdr's
// resize amount is not a reliable ratio delta.
func (c *Client) Rebalance(ctx context.Context, anyPane string) error {
	return layout.Rebalance(ctx, c.r, c.layoutConfig(), anyPane)
}

// readLayout reads the pane layout of pane from herdr.
func (c *Client) readLayout(ctx context.Context, pane string) (layout.Layout, error) {
	return layout.Read(ctx, c.r, pane)
}

// splitTarget picks the pane to split and the direction for the next worker
// pane; see layout.SplitTarget.
func (c *Client) splitTarget(ctx context.Context) (pane string, direction string) {
	return layout.SplitTarget(ctx, c.r, c.layoutConfig())
}

// widenManager grows the manager column; see layout.WidenManager.
func (c *Client) widenManager(ctx context.Context) error {
	return layout.WidenManager(ctx, c.r, c.layoutConfig())
}
