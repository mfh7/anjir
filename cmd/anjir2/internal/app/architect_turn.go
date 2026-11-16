package app

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// architectPaneKey is the ledger setting that names the architect pane. The
// architect package owns the name; app reads the same setting.
const architectPaneKey = architect.PaneKey

// managerPaneKey is the ledger setting that remembers the manager pane id,
// stored by Run from HERDR_PANE_ID. The watchdog loop reads the same setting;
// app passes the name in, so there is one definition.
const managerPaneKey = "manager.pane"

// ForwardManagerTurn is what `anjir2 event manager-turn` runs. It sends
// nothing and returns nil: the architect gets questions and one summary per
// ticket, not every manager turn (D-145). The command stays so a Stop hook
// installed earlier keeps exiting 0.
func (a *App) ForwardManagerTurn(context.Context, string, io.Reader) error {
	return nil
}

// openTurnLedger opens the repository's ledger read-only. It returns a nil
// ledger and a nil error when there is no ledger (or no .anjir2 folder) to
// read: the hook does nothing then, and it must never create one.
func openTurnLedger(repo string) (*ledger.Ledger, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	return ledger.OpenReadOnly(path)
}
