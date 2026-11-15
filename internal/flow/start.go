package flow

import (
	"context"
	"fmt"
	"time"
)

// defaultStartTimeout bounds the post-launch wait that confirms the agent
// is alive.
const defaultStartTimeout = 90 * time.Second

// runReasonAgentNotStarted is the exit reason recorded on the run when the
// launched agent never showed a sign of life, even after the one relaunch.
const runReasonAgentNotStarted = "agent-not-started"

// startStates are the agent states that prove a launched agent is alive;
// herdr fails the Wait (agent_not_found, or its timeout) when none is
// reached, which means the pane holds no agent.
var startStates = []string{"working", "idle", "blocked", "done"}

// startExit describes why the start confirmation stopped the task: the
// escalate reason, the run exit reason when it differs from it, and the
// cause. Run finalizes with these; confirmStart itself only records the
// relaunch dispatch event.
type startExit struct {
	reason    string
	runReason string // empty means the run exits with reason
	cause     error
}

// confirmStart is the post-launch check: herdr fails the Wait
// (agent_not_found, or its timeout) when the pane never showed an agent, as
// with a pane holding only an empty shell prompt. One relaunch on a fresh
// pane, then the task stops as agent-not-started; no further retries. The
// relaunch dispatch event precedes the actions, as the fix-round dispatch
// does. It returns the pane the task continues on, or the pane finalization
// must close when exit is non-nil; exit is nil when the agent is alive.
func (d Deps) confirmStart(ctx context.Context, wtDir string, argv []string, pane, label string, note func(kind, line string) error) (string, *startExit) {
	if _, err := d.Herdr.Wait(ctx, pane, startStates, d.startTimeout()); err != nil {
		if ctx.Err() != nil {
			return pane, &startExit{reason: "cancelled while waiting for the agent to start", cause: ctx.Err()}
		}
		if err := note("dispatch", "agent did not start, relaunching"); err != nil {
			return pane, &startExit{reason: err.Error(), cause: err}
		}
		if err := d.Herdr.ClosePane(ctx, pane); err != nil {
			return pane, &startExit{reason: fmt.Sprintf("close pane before relaunch: %v", err), cause: outside(err)}
		}
		next, err := d.Herdr.NewPane(ctx, wtDir)
		if err != nil {
			return pane, &startExit{reason: fmt.Sprintf("reopen pane: %v", err), cause: outside(err)}
		}
		if err := d.labelPane(ctx, next, label, note); err != nil {
			return next, &startExit{reason: err.Error(), cause: outside(err)}
		}
		if err := d.Herdr.RunCommand(ctx, next, argv); err != nil {
			return next, &startExit{reason: fmt.Sprintf("restart worker: %v", err), cause: outside(err)}
		}
		if _, err := d.Herdr.Wait(ctx, next, startStates, d.startTimeout()); err != nil {
			if ctx.Err() != nil {
				return next, &startExit{reason: "cancelled while waiting for the agent to start", cause: ctx.Err()}
			}
			cause := outside(fmt.Errorf("agent did not start after relaunch: %v", err))
			return next, &startExit{reason: cause.Error(), runReason: runReasonAgentNotStarted, cause: cause}
		}
		pane = next
	}
	return pane, nil
}

// startTimeout returns the configured bound for the wait that confirms a
// launched agent is alive.
func (d Deps) startTimeout() time.Duration {
	if d.StartTimeout > 0 {
		return d.StartTimeout
	}
	return defaultStartTimeout
}

// paneLabel is the label of a worker pane: the task ID and the seat, as in
// "T-160 code-writer", so the user can tell the panes apart.
func paneLabel(id, seat string) string {
	return id + " " + seat
}

// labelPane names a new pane right after it is created. A failed rename never
// fails the launch: it is recorded as one warning on the task and the pane is
// used as usual. Only a failed record is returned as an error.
func (d Deps) labelPane(ctx context.Context, pane, label string, note func(kind, line string) error) error {
	if err := d.Herdr.Rename(ctx, pane, label); err != nil {
		return note("watchdog", fmt.Sprintf("warning: pane %s not labeled %q: %v", pane, label, err))
	}
	return nil
}
