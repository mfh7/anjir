package app

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// boardSettingKey turns the automatic board off with "anjir2 set board off".
	boardSettingKey = "board"
	// boardPaneKey is the ledger setting that remembers the board pane.
	boardPaneKey = "board.pane"
	// boardClaimKey is the short-lived claim that keeps two runs from opening
	// two boards at the same time.
	boardClaimKey = "board.opening"
	// boardClaimTTL is how long a claim survives a crashed opener.
	boardClaimTTL = 30 * time.Second
	// boardPaneRows is the most rows the board may take at the top of the
	// worker column.
	boardPaneRows = 14
)

// ensureBoard opens the board pane before the flow starts, unless the user
// turned it off, the process is not inside herdr, or the flag --no-board was
// given. A board that is already open is left alone. The claim makes two runs
// starting together open one board: the winner opens it, the loser skips. A
// failure to open the board never fails the run.
func (a *App) ensureBoard(ctx context.Context, c *herdr.Owned, l *ledger.Ledger, repo, exe string) {
	manager := os.Getenv("HERDR_PANE_ID")
	if a.opts.NoBoard || manager == "" {
		return
	}
	if value, ok, err := l.Setting(boardSettingKey); err == nil && ok && value == "off" {
		return
	}
	if pane, ok := a.boardOpen(ctx, c, l); ok {
		a.adoptBoard(c, pane)
		return
	}
	won, err := l.Claim(boardClaimKey, manager, boardClaimTTL)
	if err != nil || !won {
		return
	}
	defer func() { _, _ = l.ReleaseClaim(boardClaimKey, manager) }()
	if pane, ok := a.boardOpen(ctx, c, l); ok {
		a.adoptBoard(c, pane)
		return
	}
	pane, err := c.NewBoardPane(ctx, []string{exe, "board", "--repo", repo}, boardPaneRows)
	// The board pane exists and runs even when a later step failed, so its id
	// is remembered either way: the next run then finds the board instead of
	// opening a second one.
	if pane != "" {
		if serr := l.SetSetting(boardPaneKey, pane); serr != nil {
			fmt.Fprintf(a.stderr(), "anjir2: board pane: %v\n", serr)
		}
	}
	if err != nil {
		fmt.Fprintf(a.stderr(), "anjir2: board pane: %v\n", err)
	}
}

// adoptBoard makes an already-open board the client's top pane, so every
// later split in this run keeps it capped at boardPaneRows rows instead of
// rebalancing it back to an equal share.
func (a *App) adoptBoard(c *herdr.Owned, pane string) {
	c.TopPane = pane
	c.TopPaneRows = boardPaneRows
}

// boardOpen returns the remembered board pane when it still exists and is
// running the board command.
func (a *App) boardOpen(ctx context.Context, c *herdr.Owned, l *ledger.Ledger) (string, bool) {
	pane, ok, err := l.Setting(boardPaneKey)
	if err != nil || !ok || pane == "" {
		return "", false
	}
	if !c.BoardPaneOpen(ctx, pane) {
		return "", false
	}
	return pane, true
}
