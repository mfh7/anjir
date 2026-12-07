package layout

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// Runner executes the herdr binary and returns its standard output. herdr's
// own Runner satisfies it.
type Runner interface {
	Run(ctx context.Context, args ...string) (stdout string, err error)
}

// Config is the layout part of a client: the pane ids and widths the column
// split works with.
type Config struct {
	// WorkerColumn is the anchor pane id whose column receives the worker
	// panes. Empty means the pane that has focus.
	WorkerColumn string
	// TopPane is an optional pane id at the top of the worker column whose
	// height TopPaneMinRows keeps.
	TopPane string
	// TopPaneMinRows is the least height of TopPane when it is the first pane
	// of its column; zero means no floor.
	TopPaneMinRows int
	// RunsBoard reports whether a pane runs a board; nil means none does. A
	// board next to TopPane at the top of the column keeps the same floor
	// (floorCount).
	RunsBoard func(ctx context.Context, pane string) bool
	// MinManagerCols is the minimum width of the manager (anchor) column.
	MinManagerCols int
}

// Rebalance moves the pane heights of the column containing anyPane toward
// their targets. The targets are an equal share of the column, or the floor of
// the config's top pane when that pane opens the column (see paneTargets).
// Rebalance nudges one boundary at a time and rereads layout after each resize
// because herdr's resize amount is not a reliable ratio delta.
func Rebalance(ctx context.Context, r Runner, cfg Config, anyPane string) error {
	if anyPane == "" {
		return fmt.Errorf("pane layout: empty pane")
	}
	unchanged := 0
	amount, lastDir := 0.03, "" // herdr ignores tiny amounts, so start coarse and halve on every reversal
	floored := -1               // the floored panes at the top of the column, counted once
	for step := 0; step < 120; step++ {
		layout, err := Read(ctx, r, anyPane)
		if err != nil {
			return err
		}
		column, err := layout.Column(anyPane)
		if err != nil {
			return err
		}
		if len(column) < 2 {
			return nil
		}
		heights := make([]int, len(column))
		for i, p := range column {
			heights[i] = p.Rect.Height
		}
		if floored < 0 {
			floored = floorCount(ctx, cfg, column)
		}
		targets, topMin := paneTargets(heights, cfg.TopPaneMinRows, floored)
		if heightsSettled(heights, targets, topMin, floored) {
			return nil
		}
		// targetAt is the target height of the column down to each boundary.
		targetAt := make([]int, len(column))
		sum := 0
		for i, t := range targets {
			sum += t
			targetAt[i] = sum
		}
		// Fix the boundary that is furthest from its target first, so the pane it takes from is still large.
		best, bestDev, cumulative := -1, 0, 0
		for i := 0; i < len(column)-1; i++ {
			cumulative += column[i].Rect.Height
			if dev := abs(cumulative - targetAt[i]); dev > bestDev {
				best, bestDev = i, dev
			}
		}
		moved := false
		if best >= 0 {
			cumulative = 0
			for j := 0; j <= best; j++ {
				cumulative += column[j].Rect.Height
			}
			target := targetAt[best]
			pane, direction := column[best].ID, "down"
			if cumulative > target {
				pane, direction = column[best+1].ID, "up"
			}
			if lastDir != "" && direction != lastDir {
				amount = max(amount/2, 0.005)
			}
			lastDir = direction
			out, err := r.Run(ctx, "pane", "resize", "--pane", pane, "--direction", direction, "--amount", strconv.FormatFloat(amount, 'f', -1, 64))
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

// floorCount returns how many panes at the top of column keep the floor: one
// when TopPane opens the column, two when a pane that runs a board sits right
// above or below TopPane at the top (the boards of two repositories, #9), and
// zero otherwise. Two floored panes in a column of two get the equal share, so
// every process splits a column of the two boards alike.
func floorCount(ctx context.Context, cfg Config, column []Pane) int {
	if cfg.TopPane == "" || cfg.TopPaneMinRows <= 0 || len(column) < 2 {
		return 0
	}
	top, other := cfg.TopPane == column[0].ID, column[0].ID
	if top {
		other = column[1].ID
	} else if cfg.TopPane != column[1].ID {
		return 0
	}
	if cfg.RunsBoard != nil && cfg.RunsBoard(ctx, other) {
		return 2
	}
	if top {
		return 1
	}
	return 0
}

// Pane is one pane of a herdr layout as the client reads it.
type Pane struct {
	ID   string `json:"pane_id"`
	Rect struct {
		X      int `json:"x"`
		Width  int `json:"width"`
		Height int `json:"height"`
		Y      int `json:"y"`
	} `json:"rect"`
}

// Layout is the pane layout herdr reports.
type Layout struct {
	Panes []Pane `json:"panes"`
}

// Pane returns the pane with the given id, or a zero Pane when the layout has
// none.
func (l Layout) Pane(id string) Pane {
	for _, p := range l.Panes {
		if p.ID == id {
			return p
		}
	}
	return Pane{}
}

// Column returns the panes in the column of id, top pane first.
func (l Layout) Column(id string) ([]Pane, error) {
	anchor := l.Pane(id)
	if anchor.ID == "" {
		return nil, fmt.Errorf("pane layout has no pane %q", id)
	}
	var out []Pane
	for _, p := range l.Panes {
		if p.Rect.X == anchor.Rect.X && p.Rect.Width == anchor.Rect.Width {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rect.Y < out[j].Rect.Y })
	return out, nil
}

// Read reads the pane layout of pane from herdr.
func Read(ctx context.Context, r Runner, pane string) (Layout, error) {
	out, err := r.Run(ctx, "pane", "layout", "--pane", pane)
	if err != nil {
		return Layout{}, fmt.Errorf("pane layout: %w", err)
	}
	var response struct {
		Result struct {
			Layout Layout `json:"layout"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &response); err != nil {
		return Layout{}, fmt.Errorf("pane layout: cannot parse herdr reply: %w", err)
	}
	return response.Result.Layout, nil
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}
