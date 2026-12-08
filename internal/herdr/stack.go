package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// DefaultStackBound is how long one stack of the architect pane under the
// manager may take. It is the bound of the seat label too: a stack that hangs
// changes nothing, so it gives up and the caller goes on.
const DefaultStackBound = 10 * time.Second

// StackBound is how long one stack may take: the client's own bound, or
// DefaultStackBound when it sets none. Tests shorten it.
func (c *Client) StackBound() time.Duration {
	if c.StackTimeout > 0 {
		return c.StackTimeout
	}
	return DefaultStackBound
}

// StackBelow moves lower under upper, in upper's tab, and returns the pane id
// lower has afterwards.
// It moves nothing when lower already sits under upper in the same tab.
//
// herdr 0.9.5 does not move a pane inside its own tab: `pane move <pane> --tab
// <the tab it is in> --split down --target-pane <upper>` answers changed false
// with reason same_tab and moves nothing, exit 0. So the same-tab case takes
// two steps: out to a new tab, then back into upper's tab with a down split on
// upper. herdr removes the emptied tab itself. A pane in another tab moves in
// one step; a pane in another workspace moves in one step too and herdr gives
// it a new id, which the reply carries.
//
// Every step's reply must say the pane moved. A step herdr did not make is an
// error naming herdr's reason, and no further step runs: a same-tab step (b)
// would otherwise rest on a pane that is still beside its target.
func (c *Client) StackBelow(ctx context.Context, upper, lower string) (string, error) {
	if upper == "" || lower == "" {
		return "", errors.New("stack below: empty pane")
	}
	if upper == lower {
		return "", errors.New("the architect pane is the manager pane")
	}
	upperTab, err := c.paneTabID(ctx, upper)
	if err != nil {
		return "", fmt.Errorf("stack below: %w", err)
	}
	lowerTab, err := c.paneTabID(ctx, lower)
	if err != nil {
		return "", fmt.Errorf("stack below: %w", err)
	}
	sameTab := upperTab == lowerTab
	if sameTab && c.stacked(ctx, upper, lower) {
		return lower, nil
	}
	if sameTab {
		if _, err := c.movePane(ctx, lower, "--new-tab", "--no-focus"); err != nil {
			return "", err
		}
	}
	id, err := c.movePane(ctx, lower, "--tab", upperTab, "--split", "down",
		"--target-pane", upper, "--ratio", "0.5", "--no-focus")
	if err != nil {
		if !sameTab {
			return "", err
		}
		// The first step moved the pane out of its tab, so it now waits in a
		// tab of its own. The caller keeps the pane id, so name that tab.
		if tab, terr := c.paneTabID(ctx, lower); terr == nil && tab != "" {
			return "", fmt.Errorf("%w; it is in tab %s", err, tab)
		}
		return "", err
	}
	return id, nil
}

// moveReply is the part of a pane move reply the client reads.
type moveReply struct {
	Result struct {
		MoveResult struct {
			Changed *bool   `json:"changed"`
			Reason  string  `json:"reason"`
			Pane    paneRef `json:"pane"`
		} `json:"move_result"`
	} `json:"result"`
}

// movePane runs one pane move of pane and returns the pane id herdr reports.
// A move herdr did not make ("changed" false or missing) or a reply without a
// pane id is an error.
func (c *Client) movePane(ctx context.Context, pane string, extra ...string) (string, error) {
	args := append([]string{"pane", "move", pane}, extra...)
	out, err := c.r.Run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("pane move %s: %w", pane, err)
	}
	var reply moveReply
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return "", fmt.Errorf("pane move %s: cannot parse herdr reply: %v", pane, err)
	}
	moved := reply.Result.MoveResult
	if moved.Changed == nil || !*moved.Changed {
		if moved.Reason != "" {
			return "", fmt.Errorf("pane move %s: herdr did not move the pane: %s", pane, moved.Reason)
		}
		return "", fmt.Errorf("pane move %s: herdr did not move the pane", pane)
	}
	if moved.Pane.PaneID == "" {
		return "", fmt.Errorf("pane move %s: herdr reply has no pane_id", pane)
	}
	return moved.Pane.PaneID, nil
}

// stacked reports whether lower already sits under upper in the same column,
// which is what a stack would produce: the same x and width as upper, with its
// top edge on the bottom edge of upper. An unreadable layout is not stacked.
func (c *Client) stacked(ctx context.Context, upper, lower string) bool {
	lay, err := c.readLayout(ctx, upper)
	if err != nil {
		return false
	}
	u, l := lay.Pane(upper), lay.Pane(lower)
	if u.ID == "" || l.ID == "" {
		return false
	}
	return l.Rect.X == u.Rect.X && l.Rect.Width == u.Rect.Width && l.Rect.Y == u.Rect.Y+u.Rect.Height
}

// stackColumnIfColumnOpened stacks StackPane under the anchor when the split
// just made is the one that opened the worker column: a right split of the
// anchor itself. Any other split has nothing to restack.
func (c *Client) stackColumnIfColumnOpened(ctx context.Context, target, direction string) {
	if direction != "right" || target != c.WorkerColumn {
		return
	}
	c.stackColumn(ctx)
}

// stackColumn pulls StackPane under the anchor, so the architect sits under the
// manager instead of in the worker column the workers and the board split.
// An architect stacked before the column exists sits in a root down split; the
// right split of the manager then nests the column in the top half, and this
// move after it gives [manager over architect | column].
//
// It is best effort, like Rebalance: the split happened, so a refused check, a
// failed or expired stack changes nothing and its error is dropped. A moved
// pane that came back with a new id is kept on the client first, then told to
// StackMoved, which stores it.
func (c *Client) stackColumn(ctx context.Context) {
	if c.StackPane == "" || c.WorkerColumn == "" || c.StackCheck == nil {
		return
	}
	sctx, cancel := context.WithTimeout(ctx, c.StackBound())
	defer cancel()
	// Neither the moved pane nor the anchor may be another repository's, such
	// as a manager pane that repository shares with this one.
	if c.StackCheck(sctx, c.WorkerColumn) != nil || c.StackCheck(sctx, c.StackPane) != nil {
		return
	}
	moved := c.StackPane
	id, err := c.StackBelow(sctx, c.WorkerColumn, moved)
	if err != nil || id == "" || id == moved {
		return
	}
	c.StackPane = id
	if c.StackMoved != nil {
		c.StackMoved(moved, id)
	}
}
