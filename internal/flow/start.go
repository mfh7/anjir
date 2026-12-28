package flow

import (
	"context"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/internal/harness"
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
// must close when exit is non-nil; exit is nil when the agent is alive. An
// agent that is alive ends the provider block of the task's earlier agent.
func (d Deps) confirmStart(ctx context.Context, id, wtDir string, argv []string, pane, label string, note func(kind, line string) error) (string, *startExit) {
	return d.confirmLaunch(ctx, id, wtDir, func(string) ([]string, error) { return argv, nil }, pane, label, note)
}

// confirmLaunch is confirmStart with the command of the relaunch built by again,
// which takes the pane the relaunch will run in.
func (d Deps) confirmLaunch(ctx context.Context, id, wtDir string, again func(pane string) ([]string, error), pane, label string, note func(kind, line string) error) (string, *startExit) {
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
		argv, err := again(next)
		if err != nil {
			return next, &startExit{reason: err.Error(), cause: err}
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
	if err := d.clearOldBlock(id, note); err != nil {
		return pane, &startExit{reason: err.Error(), cause: err}
	}
	return pane, nil
}

// clearOldBlock writes one api-clear event when the task's newest api-block has
// none after it. The agent of that block is gone, so its own wait never writes
// one, and the board would go on showing the task as waiting for the user.
func (d Deps) clearOldBlock(id string, note func(kind, line string) error) error {
	events, err := d.Ledger.Events(id)
	if err != nil {
		return fmt.Errorf("read the events of %s: %w", id, err)
	}
	for i := len(events) - 1; i >= 0; i-- {
		switch events[i].Kind {
		case "api-clear":
			return nil
		case "api-block":
			return note("api-clear", "api error over: a new agent started")
		}
	}
	return nil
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

// workerSession is one writer launch: the prompt, the task scratch folder and
// the word a start failure names ("worker", "fix").
type workerSession struct {
	prompt     string
	scratchDir string
	label      string
}

// writerStart is the result of starting a writer session: the pane it runs on,
// the run it opened, and the start failure when the agent never showed up.
type writerStart struct {
	pane string
	run  int64
	exit *startExit
}

// mergeState verifies the git state a writer start of a merge task needs: the
// worktree holds the requested merge, either open on that sha or already
// committed. A stored sha is not enough, because a crash before or after the
// replay leaves the same ledger and a different worktree. A merge that was
// never replayed is named as such, never replayed here; every other read
// failure is a stop as well.
func (d Deps) mergeState(dir string, m mergeIdentity) error {
	head, present, err := d.Git.MergeHead(dir)
	if err != nil {
		return fmt.Errorf("read MERGE_HEAD of %s: %w", dir, err)
	}
	if present {
		if head != m.sha {
			return fmt.Errorf("merge: MERGE_HEAD of %s holds %q, not the requested merge %s; the worktree is not the merge this task recorded", dir, head, m.sha)
		}
		return nil
	}
	if _, err := d.Git.ResolutionPaths(dir, m.base, m.sha); err != nil {
		if noMergeFound(err) {
			return fmt.Errorf("merge %s was never replayed; start a fresh run", m.sha)
		}
		return fmt.Errorf("read the merge of %s in %s: %w", m.sha, dir, err)
	}
	return nil
}

// startWriter starts a writer session in the task's worktree: pane, agent,
// dispatch line, run and start confirmation. An early failure finalizes. A
// merge task's worktree state is read before every start, so a later writer
// start after a stopped one or in a fix session is checked the same way.
func (t *taskState) startWriter(ctx context.Context, d Deps, s workerSession) (writerStart, error) {
	if t.req.MergeSHA != "" {
		if err := d.mergeState(t.dir, t.req.mergeIdentity()); err != nil {
			return writerStart{}, t.fail(ctx, d, err.Error(), outside(err))
		}
	}
	// Resolve the pane's Claude home once: the command and the run record take
	// the same value, and the review fix carries it (WATCHHOME).
	home := runClaudeHome(t.req.Harness, t.req.WriterClaudeHome)
	t.writerHome = home
	launch := func() ([]string, error) {
		h := d.Harnesses[t.req.Harness]
		if t.session = ""; len(h.SessionArgs) > 0 {
			t.session = newSessionID()
		}
		argv, err := harness.Build(h, harness.Opts{Model: t.req.Model, Effort: t.req.Effort, Session: t.session, Prompt: s.prompt})
		return withWriterScratch(argv, s.scratchDir, t.req.Harness, home), err
	}
	argv, err := launch()
	if err != nil {
		return writerStart{}, t.fail(ctx, d, err.Error(), err)
	}
	pn, err := d.Herdr.NewPane(ctx, t.dir)
	if err != nil {
		return writerStart{}, t.fail(ctx, d, fmt.Sprintf("open pane: %v", err), outside(err))
	}
	t.pane = pn
	if err := d.labelPane(ctx, pn, paneLabel(t.id, d.writerSeat(t.req)), t.noter(d)); err != nil {
		return writerStart{}, t.fail(ctx, d, err.Error(), outside(err))
	}
	if err := d.Herdr.RunCommand(ctx, pn, argv); err != nil {
		return writerStart{}, t.fail(ctx, d, fmt.Sprintf("start %s: %v", s.label, err), outside(err))
	}
	t.run, err = t.runs.startHome(t.id, d.writerSeat(t.req), t.req.Harness, t.req.Model, pn, t.req.WriterActor, home)
	if err != nil {
		return writerStart{}, t.fail(ctx, d, fmt.Sprintf("start run: %v", err), outside(err))
	}
	t.recordSession(d, t.run)
	if err := t.noter(d)("dispatch", dispatchLine(t.req, pn)); err != nil {
		return writerStart{}, t.fail(ctx, d, err.Error(), err)
	}
	// Confirm the agent really started before waiting for its report: one
	// relaunch on a fresh pane when herdr never saw an agent.
	// The relaunch gets a session id of its own: claude refuses one that the
	// first launch may have used.
	again := func(pane string) ([]string, error) {
		argv, err := launch()
		if err != nil {
			return nil, err
		}
		if err := d.Ledger.SetRunPane(t.run, pane); err != nil {
			return nil, outside(err)
		}
		t.recordSession(d, t.run)
		return argv, nil
	}
	pn, exit := d.confirmLaunch(ctx, t.id, t.dir, again, pn, paneLabel(t.id, d.writerSeat(t.req)), t.noter(d))
	t.pane = pn // the check may have relaunched; finalization claims this pane
	return writerStart{pane: pn, run: t.run, exit: exit}, nil
}
