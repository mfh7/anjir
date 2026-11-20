package layout

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
)

// SplitTarget picks the pane to split and the direction for the next worker
// pane. With no anchor it is today's behaviour: the pane that has focus,
// split right. With an anchor, the anchor's column is read from herdr: when
// it holds no pane besides the anchor, the anchor is split right (this
// opens the worker column); otherwise the last pane of the column is split
// down, so worker panes stack in one column and the manager keeps its width.
// A layout that cannot be read also falls back to today's behaviour.
func SplitTarget(ctx context.Context, r Runner, cfg Config) (pane string, direction string) {
	if cfg.WorkerColumn == "" {
		return "", "right"
	}
	layout, err := Read(ctx, r, cfg.WorkerColumn)
	if err != nil {
		return "", "right"
	}
	if _, err := layout.Column(cfg.WorkerColumn); err != nil {
		return "", "right"
	}
	anchor := layout.Pane(cfg.WorkerColumn)
	var others []Pane
	for _, p := range layout.Panes {
		// The worker column is everything to the right of the anchor in a
		// root vertical split.
		if p.Rect.X == anchor.Rect.X+anchor.Rect.Width && p.ID != cfg.WorkerColumn {
			others = append(others, p)
		}
	}
	sort.Slice(others, func(i, j int) bool { return others[i].Rect.Y < others[j].Rect.Y })
	if len(others) == 0 {
		return cfg.WorkerColumn, "right"
	}
	return others[len(others)-1].ID, "down"
}

// WidenManager grows the manager column when the split left it narrower
// than MinManagerCols. It resizes the anchor pane left or right (whichever
// points into the rest of the window), halves the step when the width moves
// the wrong way, and stops after two resizes that changed nothing, like
// Rebalance.
func WidenManager(ctx context.Context, r Runner, cfg Config) error {
	if cfg.WorkerColumn == "" || cfg.MinManagerCols <= 0 {
		return nil
	}
	layout, err := Read(ctx, r, cfg.WorkerColumn)
	if err != nil {
		return err
	}
	anchor := layout.Pane(cfg.WorkerColumn)
	if anchor.ID == "" || anchor.Rect.Width >= cfg.MinManagerCols {
		return nil
	}
	direction := "right"
	if anchor.Rect.X > 0 {
		direction = "left"
	}
	amount, stuck := 0.03, 0
	prev := 0
	for step := 0; step < 120; step++ {
		out, err := r.Run(ctx, "pane", "resize", "--pane", cfg.WorkerColumn,
			"--direction", direction, "--amount", strconv.FormatFloat(amount, 'f', -1, 64))
		if err != nil {
			return fmt.Errorf("pane resize: %w", err)
		}
		changed, perr := changedFromReply(out)
		if perr != nil {
			return fmt.Errorf("pane resize: %v", perr)
		}
		if !changed {
			stuck++
			if stuck >= 2 {
				return nil
			}
		} else {
			stuck = 0
		}
		layout, err := Read(ctx, r, cfg.WorkerColumn)
		if err != nil {
			return err
		}
		anchor = layout.Pane(cfg.WorkerColumn)
		if anchor.ID == "" || anchor.Rect.Width >= cfg.MinManagerCols {
			return nil
		}
		if prev > 0 && anchor.Rect.Width < prev {
			// herdr moved the split the wrong way: reverse and halve.
			if direction == "right" {
				direction = "left"
			} else {
				direction = "right"
			}
			amount /= 2
		}
		prev = anchor.Rect.Width
	}
	return nil
}

// changedFromReply reads the resize reply's changed flag. A reply without
// the flag counts as changed, so older herdr versions do not stall the loop.
func changedFromReply(out string) (bool, error) {
	var reply struct {
		Result struct {
			Resize struct {
				Changed *bool `json:"changed"`
			} `json:"resize"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return false, fmt.Errorf("cannot parse herdr reply: %v", err)
	}
	if reply.Result.Resize.Changed == nil {
		return true, nil
	}
	return *reply.Result.Resize.Changed, nil
}
