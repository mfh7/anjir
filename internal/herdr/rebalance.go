package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// Rebalance equalizes the heights of panes in the column containing anyPane.
// It nudges one boundary at a time and rereads layout after each resize because
// herdr's resize amount is not a reliable ratio delta.
func (c *Client) Rebalance(ctx context.Context, anyPane string) error {
	if anyPane == "" {
		return fmt.Errorf("pane layout: empty pane")
	}
	unchanged := 0
	amount, lastDir := 0.03, "" // herdr ignores tiny amounts, so start coarse and halve on every reversal
	for step := 0; step < 120; step++ {
		layout, err := c.readLayout(ctx, anyPane)
		if err != nil {
			return err
		}
		column, err := layout.column(anyPane)
		if err != nil {
			return err
		}
		if len(column) < 2 {
			return nil
		}
		total, lo, hi := 0, column[0].Rect.Height, column[0].Rect.Height
		for _, p := range column {
			total += p.Rect.Height
			lo, hi = min(lo, p.Rect.Height), max(hi, p.Rect.Height)
		}
		if hi-lo <= 1 {
			return nil
		}
		// Fix the boundary that is furthest from its target first, so the pane it takes from is still large.
		best, bestDev, cumulative := -1, 0, 0
		for i := 0; i < len(column)-1; i++ {
			cumulative += column[i].Rect.Height
			target := (total*(i+1) + len(column)/2) / len(column)
			if dev := abs(cumulative - target); dev > bestDev {
				best, bestDev = i, dev
			}
		}
		moved := false
		if best >= 0 {
			cumulative = 0
			for j := 0; j <= best; j++ {
				cumulative += column[j].Rect.Height
			}
			target := (total*(best+1) + len(column)/2) / len(column)
			pane, direction := column[best].ID, "down"
			if cumulative > target {
				pane, direction = column[best+1].ID, "up"
			}
			if lastDir != "" && direction != lastDir {
				amount = max(amount/2, 0.005)
			}
			lastDir = direction
			out, err := c.r.Run(ctx, "pane", "resize", "--pane", pane, "--direction", direction, "--amount", strconv.FormatFloat(amount, 'f', -1, 64))
			if err != nil {
				return fmt.Errorf("pane resize: %w", err)
			}
			var reply struct {
				Result struct {
					Resize struct {
						Changed *bool `json:"changed"`
					} `json:"resize"`
				} `json:"result"`
			}
			_ = json.Unmarshal([]byte(out), &reply)
			if reply.Result.Resize.Changed != nil && !*reply.Result.Resize.Changed {
				unchanged++
				if unchanged >= 2 {
					return nil
				}
			} else {
				unchanged = 0
			}
			moved = true
		}
		if !moved {
			return nil
		}
	}
	return nil
}

type layoutPane struct {
	ID   string `json:"pane_id"`
	Rect struct {
		X      int `json:"x"`
		Width  int `json:"width"`
		Height int `json:"height"`
		Y      int `json:"y"`
	} `json:"rect"`
}
type paneLayout struct {
	Panes []layoutPane `json:"panes"`
}

func (l paneLayout) pane(id string) layoutPane {
	for _, p := range l.Panes {
		if p.ID == id {
			return p
		}
	}
	return layoutPane{}
}
func (l paneLayout) column(id string) ([]layoutPane, error) {
	anchor := l.pane(id)
	if anchor.ID == "" {
		return nil, fmt.Errorf("pane layout has no pane %q", id)
	}
	var out []layoutPane
	for _, p := range l.Panes {
		if p.Rect.X == anchor.Rect.X && p.Rect.Width == anchor.Rect.Width {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rect.Y < out[j].Rect.Y })
	return out, nil
}
func (c *Client) readLayout(ctx context.Context, pane string) (paneLayout, error) {
	out, err := c.r.Run(ctx, "pane", "layout", "--pane", pane)
	if err != nil {
		return paneLayout{}, fmt.Errorf("pane layout: %w", err)
	}
	var response struct {
		Result struct {
			Layout paneLayout `json:"layout"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		return paneLayout{}, fmt.Errorf("pane layout: cannot parse herdr reply: %w", err)
	}
	return response.Result.Layout, nil
}
func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
