package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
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
	// boardMinRows is the least height of the board at the top of the worker
	// column: the full layout, with its blank rows and its ledger line.
	boardMinRows = 23
)

// ensureBoard opens the board pane before the flow starts, unless the user
// turned it off, the process is not inside herdr, or the flag --no-board was
// given. A board that is already open is left alone, also one started by hand
// that the ledger does not remember (boardOpen). The claim makes two runs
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
	if pane, ok := a.boardOpen(ctx, c, l, manager); ok {
		a.adoptBoard(c, pane)
		return
	}
	won, err := l.Claim(boardClaimKey, manager, boardClaimTTL)
	if err != nil || !won {
		return
	}
	defer func() { _, _ = l.ReleaseClaim(boardClaimKey, manager) }()
	if pane, ok := a.boardOpen(ctx, c, l, manager); ok {
		a.adoptBoard(c, pane)
		return
	}
	pane, err := c.NewBoardPane(ctx, []string{exe, "board", "--repo", repo}, boardMinRows)
	// The board pane exists and runs even when a later step failed, so its id
	// is remembered either way: the next run then finds the board instead of
	// opening a second one.
	if pane != "" {
		if serr := l.SetSetting(boardPaneKey, pane); serr != nil {
			fmt.Fprintf(a.stderr(), "anjir2: board pane: %v\n", serr)
		}
	}
	var other *herdr.OtherRepoError
	switch {
	case errors.As(err, &other):
		fmt.Fprintf(a.stderr(), "anjir2: board: pane %s belongs to %s, so no board opens for %s; start anjir2 board in a pane of this workspace whose directory is in %s and the next run adopts it\n",
			other.Pane, other.Got, other.Want, other.Want)
	case err != nil:
		fmt.Fprintf(a.stderr(), "anjir2: board pane: %v\n", err)
	}
}

// adoptBoard makes an already-open board the client's top pane with its
// floor, so every later split or close in this run keeps the board at least
// boardMinRows rows instead of giving it the equal share.
func (a *App) adoptBoard(c *herdr.Owned, pane string) {
	c.TopPane = pane
	c.TopPaneMinRows = boardMinRows
}

// rememberedBoardPane returns the board pane the ledger remembers, or "" when
// there is none: a missing setting, a missing ledger and a read error all mean
// no board. The read leaves the ledger untouched.
func rememberedBoardPane(repo string) string {
	l, err := ledger.OpenReadOnly(filepath.Join(repo, ledgerPath))
	if err != nil {
		return ""
	}
	defer l.Close()
	pane, ok, err := l.Setting(boardPaneKey)
	if err != nil || !ok {
		return ""
	}
	return pane
}

// boardOpen returns the remembered board pane when it still exists and is
// running the board command. Otherwise it looks in the manager's workspace for
// a pane of this repository that runs the board, such as one started by hand
// (herdr.Owned.FindBoardPane), and remembers that one as the board pane.
func (a *App) boardOpen(ctx context.Context, c *herdr.Owned, l *ledger.Ledger, manager string) (string, bool) {
	pane, ok, err := l.Setting(boardPaneKey)
	if err == nil && ok && pane != "" && c.BoardPaneOpen(ctx, pane) {
		return pane, true
	}
	found, ok := c.FindBoardPane(ctx, manager)
	if !ok {
		return "", false
	}
	if serr := l.SetSetting(boardPaneKey, found); serr != nil {
		fmt.Fprintf(a.stderr(), "anjir2: board pane: %v\n", serr)
	}
	return found, true
}
