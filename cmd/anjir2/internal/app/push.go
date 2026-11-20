package app

import (
	"path/filepath"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/push"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// PushResult is what a successful Push did.
type PushResult = push.Result

// Push pushes the base branch to the project's remote on the authority of the
// decision approval, once. The decision must be answered by the user and name
// the exact head of the base branch; the repository must be the main worktree,
// on the base branch, clean. The push is a plain fast-forward `git push`. The
// approval is claimed in the ledger before the push runs and finished after;
// only a push the remote took keeps it used, and a failed one frees it.
func (a *App) Push(repo string, approval int64) (PushResult, error) {
	return a.push(repo, approval)
}

// PushNoApproval is Push without the approval (D-40): a fast-forward push of
// the base branch needs none. Every other check, the guards and the push
// itself are the same; the ledger row is stored with no approval.
func (a *App) PushNoApproval(repo string) (PushResult, error) {
	return a.push(repo, 0)
}

// push is the one push path, guarded by the app and then handed to the push
// package with the app's own edges.
func (a *App) push(repo string, approval int64) (PushResult, error) {
	if err := guardRepo(repo); err != nil {
		return PushResult{}, err
	}
	return push.Run(repo, approval, push.Deps{OpenLedger: ledgerFor, GateStatus: a.gateStatus, Stderr: a.stderr()})
}

// Pushes returns the repository's recorded pushes, oldest first. It reads the
// ledger read-only: a repository with no ledger file is an error and nothing is
// created. It does not touch git or the network.
func (a *App) Pushes(repo string) ([]ledger.Push, error) {
	return push.List(filepath.Join(repo, ledgerPath))
}
