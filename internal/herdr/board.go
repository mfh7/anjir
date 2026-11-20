package herdr

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mfh7/anjir/v2/internal/herdr/internal/layout"
)

// boardCommandWord is what a board pane's command line contains: the word
// "board" as its own argument, after the executable name.
const boardCommandWord = " board"

// NewBoardPane creates the board pane at the top of the worker column and
// runs argv in it. When the column already holds worker panes it splits the
// topmost one downward and then moves that pane below the board, since herdr
// only splits right or down; otherwise it splits the anchor (the manager
// pane) to the right, as NewPane does for the first worker pane. The new pane
// becomes the client's TopPane, with minRows as its least height, and the
// column is rebalanced. The pane is labeled "board"; a failed label is
// returned with the pane id after the board is set up, so the pane is still
// usable and the caller treats the error as a warning.
func (c *Client) NewBoardPane(ctx context.Context, argv []string, minRows int) (string, error) {
	return c.newBoardPane(ctx, argv, minRows, nil)
}

// newBoardPane is NewBoardPane with an optional gate: when gate is set it runs
// on the pane the board is split from, before anything is split, and on the new
// pane, before the board command is typed into it. A gate error stops the step;
// when the gate refuses the new pane, that pane is closed and no id is returned.
// Owned passes its owner check, so the board is never split or typed into a
// pane of another repository.
func (c *Client) newBoardPane(ctx context.Context, argv []string, minRows int, gate func(ctx context.Context, pane string) error) (string, error) {
	if c.WorkerColumn == "" {
		return "", fmt.Errorf("board pane: no worker column")
	}
	target, direction := c.boardSplitTarget(ctx)
	if gate != nil {
		if err := gate(ctx, target); err != nil {
			return "", err
		}
	}
	args := []string{"pane", "split", "--pane", target, "--direction", direction, "--ratio", "0.5", "--no-focus"}
	out, err := c.r.Run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("board pane split: %w", err)
	}
	id, err := paneIDFromReply(out)
	if err != nil {
		return "", fmt.Errorf("board pane split: %v", err)
	}
	// The label is cosmetic. A failed rename is returned last, after the board
	// is set up, so the caller reports it and the pane is used as usual.
	labelErr := c.Rename(ctx, id, "board")
	if labelErr != nil {
		labelErr = fmt.Errorf("board pane label: %w", labelErr)
	}
	if gate != nil {
		if err := gate(ctx, id); err != nil {
			// The new pane was created by this call and is not the board: close
			// it so no empty pane stays behind. The pane is gone, so no id is
			// returned.
			if cerr := c.ClosePane(ctx, id); cerr != nil {
				return "", fmt.Errorf("%w; closing the new pane: %v", err, cerr)
			}
			return "", err
		}
	}
	if err := c.RunCommand(ctx, id, argv); err != nil {
		return id, fmt.Errorf("board pane run: %w", err)
	}
	if direction == "down" {
		// The board was split below the topmost worker pane; move that pane
		// below the board so the board ends up on top. herdr's pane move needs
		// the tab the pane lives in, which only pane get reports.
		tab, err := c.paneTabID(ctx, target)
		if err != nil {
			return id, fmt.Errorf("board pane move: %v", err)
		}
		args := []string{"pane", "move", target, "--tab", tab, "--split", "down", "--target-pane", id, "--no-focus"}
		if _, err := c.r.Run(ctx, args...); err != nil {
			return id, fmt.Errorf("board pane move: %w", err)
		}
	}
	c.TopPane = id
	c.TopPaneMinRows = minRows
	if err := c.Rebalance(ctx, id); err != nil {
		return id, fmt.Errorf("board pane rebalance: %w", err)
	}
	if err := c.widenManager(ctx); err != nil {
		return id, fmt.Errorf("board pane widen manager: %w", err)
	}
	c.stackColumnIfColumnOpened(ctx, target, direction)
	return id, labelErr
}

// paneTabID reads the tab a pane lives in, which pane move requires. A pane
// get that fails or carries no tab_id is an error, since the move cannot be
// built without it.
func (c *Client) paneTabID(ctx context.Context, pane string) (string, error) {
	out, err := c.r.Run(ctx, "pane", "get", pane)
	if err != nil {
		return "", fmt.Errorf("pane get %s: %w", pane, err)
	}
	var got struct {
		Result struct {
			Pane paneRef `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		return "", fmt.Errorf("pane get %s: cannot parse herdr reply: %v", pane, err)
	}
	if got.Result.Pane.TabID == "" {
		return "", fmt.Errorf("pane get %s: herdr reply has no tab_id", pane)
	}
	return got.Result.Pane.TabID, nil
}

// boardSplitTarget picks the pane and direction for the board: the topmost
// pane of the worker column (split down, then moved below the board), or the
// anchor (split right) when the column holds no pane yet. An unreadable
// layout falls back to the anchor.
func (c *Client) boardSplitTarget(ctx context.Context) (string, string) {
	l, err := c.readLayout(ctx, c.WorkerColumn)
	if err != nil {
		return c.WorkerColumn, "right"
	}
	anchor := l.Pane(c.WorkerColumn)
	if anchor.ID == "" {
		return c.WorkerColumn, "right"
	}
	var column []layout.Pane
	for _, p := range l.Panes {
		// The worker column lies to the right of the anchor, in a root
		// vertical split, as splitTarget finds it.
		if p.ID != c.WorkerColumn && p.Rect.X == anchor.Rect.X+anchor.Rect.Width {
			column = append(column, p)
		}
	}
	if len(column) == 0 {
		return c.WorkerColumn, "right"
	}
	sort.Slice(column, func(i, j int) bool { return column[i].Rect.Y < column[j].Rect.Y })
	return column[0].ID, "down"
}

// BoardPaneOpen reports whether the pane exists in herdr and one of its
// foreground processes runs a command line containing " board". Anything
// else, including a herdr error, counts as not open.
func (c *Client) BoardPaneOpen(ctx context.Context, pane string) bool {
	if pane == "" {
		return false
	}
	out, err := c.r.Run(ctx, "pane", "get", pane)
	if err != nil {
		return false
	}
	var got struct {
		Result struct {
			Pane paneRef `json:"pane"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &got); err != nil || got.Result.Pane.PaneID == "" {
		return false
	}
	out, err = c.r.Run(ctx, "pane", "process-info", "--pane", pane)
	if err != nil {
		return false
	}
	return processInfoHasWord(out, boardCommandWord)
}

// processInfoHasWord reports whether a foreground process's command line
// contains word, which includes the executable and its arguments.
func processInfoHasWord(out, word string) bool {
	var reply struct {
		Result struct {
			ProcessInfo struct {
				Foreground []processRef `json:"foreground_processes"`
			} `json:"process_info"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &reply); err != nil {
		return false
	}
	for _, p := range reply.Result.ProcessInfo.Foreground {
		for _, line := range p.commandLines() {
			if strings.Contains(" "+line, word) {
				return true
			}
		}
	}
	return false
}

// processRef is the part of herdr's pane process JSON the client reads.
type processRef struct {
	Cmdline string   `json:"cmdline"`
	Argv    []string `json:"argv"`
	Argv0   string   `json:"argv0"`
	Name    string   `json:"name"`
}

// commandLines returns the process's command lines, best first.
func (p processRef) commandLines() []string {
	var lines []string
	if p.Cmdline != "" {
		lines = append(lines, p.Cmdline)
	}
	if len(p.Argv) > 0 {
		lines = append(lines, strings.Join(p.Argv, " "))
	}
	if p.Argv0 != "" {
		lines = append(lines, p.Argv0)
	}
	if p.Name != "" {
		lines = append(lines, p.Name)
	}
	return lines
}

// Notify sends one line of text to the agent in the pane through herdr agent
// prompt. It returns the error; the caller decides whether it matters.
func (c *Client) Notify(ctx context.Context, pane, text string) error {
	return c.Prompt(ctx, pane, text)
}
