package app

import (
	"context"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// Resume picks a task up again after the client that ran it died while the
// writer's pane lived on. It loads the project and the ledger, builds the same
// flow wiring Run builds, and hands every decision to flow.Resume: a live
// client, a dead pane, a reviewer stage, a report already filed, several
// running runs, a terminal status and a lost claim are all refused there, and
// nothing is repeated here.
//
// It opens no board and starts no watchdog: the task already exists, and a
// watchdog that is running keeps watching. Like Run it sends the one-line
// result of a task this invocation actually finished to the manager pane,
// unless --no-notify was given: a refusal changes no status, so it prompts
// nobody with the result of an earlier run. It returns the task ID, also on a
// refusal.
//
// The disk guard of Run runs first, before anything is read or changed: a
// resume below the free-space floor is refused with Run's error and nothing
// else happens.
func (a *App) Resume(ctx context.Context, repo, id string) (string, error) {
	p, err := config.Load(repo)
	if err != nil {
		return "", err
	}
	if err := checkFreeDisk(p); err != nil {
		return "", err
	}
	if err := a.checkShell(); err != nil {
		return "", err
	}
	if err := checkGitIdentity(repo); err != nil {
		return "", err
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return "", err
	}
	defer l.Close()
	if err := refuseBriefTask(l, id); err != nil {
		return id, err
	}
	if err := refuseSpecTierTask(l, p, id, "resume refused"); err != nil {
		return id, err
	}

	hc := a.herdrClient(repo)
	d, err := a.flowDeps(l, repo, p, hc)
	if err != nil {
		return "", err
	}
	before, beforeErr := l.Task(id)
	id, err = flow.Resume(ctx, d, repo, p, id)
	if finishedByThisResume(l, id, before, beforeErr) {
		a.notifyResultIn(ctx, hc, l, repo, id)
		a.closeLandedHandPanes(l, repo, id)
		a.closeSuperseded(l, repo, id)
		a.startGoalCheck(l, repo, id)
	}
	return id, err
}

// finishedByThisResume reports whether this invocation moved the task to a
// terminal status or to ready. A refusal changes no status on purpose, so a
// task that was already done, stopped or ready keeps its status: notifying it
// would prompt the manager with the result of an earlier run (for a stopped
// task, with the line this refusal just escalated). A resume that fails after
// it claimed the task does move the status, and its stop, ready end or landing
// is reported like a run's.
func finishedByThisResume(l *ledger.Ledger, id string, before ledger.Task, beforeErr error) bool {
	if beforeErr != nil {
		return false
	}
	after, err := l.Task(id)
	if err != nil {
		return false
	}
	if after.Status == before.Status {
		return false
	}
	return after.Status == "done" || after.Status == "stopped" || after.Status == "ready"
}
