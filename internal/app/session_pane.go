package app

import (
	"context"
	"os"
	"time"
)

// sessionPaneTimeout bounds the herdr calls that find a session's pane, so a
// hung herdr cannot hold a hook open.
const sessionPaneTimeout = 2 * time.Second

// sessionPaneRetry is the wait between two `pane list` calls while no pane
// carries the session yet: herdr may not have tied a new session to its pane
// at the moment the hook runs. A package variable so a test runs it fast.
var sessionPaneRetry = 200 * time.Millisecond

// sessionPane returns the pane of the Claude session a hook runs in. HERDR_PANE_ID
// is only a fallback: a pane that moved keeps the id it started with in its
// environment. When sessionID is set and herdr reports exactly one pane that
// carries it, that pane is the answer and the environment is not read. When no
// pane carries it yet, herdr is asked again every sessionPaneRetry until
// sessionPaneTimeout runs out. When sessionID is empty, herdr cannot be called
// or fails, or more than one pane carries the session, the answer is
// HERDR_PANE_ID. A herdr failure is silent: the hooks never print errors into
// the session.
func (a *App) sessionPane(ctx context.Context, repo, sessionID string) string {
	if sessionID != "" {
		callCtx, cancel := context.WithTimeout(ctx, sessionPaneTimeout)
		defer cancel()
		client := a.herdrClient(repo)
		for {
			panes, err := client.PanesWithSession(callCtx, sessionID)
			if err != nil || len(panes) > 1 {
				break
			}
			if len(panes) == 1 {
				return panes[0]
			}
			if !sleepCtx(callCtx, sessionPaneRetry) {
				break
			}
		}
	}
	return os.Getenv("HERDR_PANE_ID")
}

// sleepCtx waits for d and reports whether it did; false means ctx ended first.
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
