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
	pane, _ := a.sessionPaneBound(ctx, repo, sessionID)
	return pane
}

// sessionPaneBound is sessionPane that also reports whether herdr named the
// pane as the one carrying sessionID (true), or the answer is the
// HERDR_PANE_ID fallback (false).
func (a *App) sessionPaneBound(ctx context.Context, repo, sessionID string) (string, bool) {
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
				return panes[0], true
			}
			if !sleepCtx(callCtx, sessionPaneRetry) {
				break
			}
		}
	}
	return os.Getenv("HERDR_PANE_ID"), false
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

// hookPaneTimeout bounds the one herdr call of a per-call hook; a pane list
// answers in tens of milliseconds. On a hung herdr the call can take this plus
// the herdr runner's WaitDelay (2 s, internal/herdr/runner.go) before it ends.
const hookPaneTimeout = 500 * time.Millisecond

// hookPane is the pane of the session a per-call hook (pre-tool-use,
// user-prompt) runs in. With HERDR_PANE_ID empty it is "" and herdr is not
// called; otherwise herdr is asked once, with no retry: one pane carrying
// sessionID is the answer, anything else falls back to HERDR_PANE_ID.
func (a *App) hookPane(ctx context.Context, repo, sessionID string) string {
	env := os.Getenv("HERDR_PANE_ID")
	if env == "" {
		return ""
	}
	if sessionID != "" {
		callCtx, cancel := context.WithTimeout(ctx, hookPaneTimeout)
		defer cancel()
		panes, err := a.herdrClient(repo).PanesWithSession(callCtx, sessionID)
		if err == nil && len(panes) == 1 {
			return panes[0]
		}
	}
	return env
}
