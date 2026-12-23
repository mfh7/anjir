package flow

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// readyStage ends a task at the ready stage instead of landing: an apply-mode
// task waits for a clean checkout, a held squash task for continue. The
// worktree, the branch and the scratch folder are kept. When it closes the
// pane, it plans and stops what the task left running and records the result
// as one watchdog line before the ready event; under KeepPanes it does none of
// that.
func (t *taskState) readyStage(ctx context.Context, d Deps, held bool) error {
	// A held task always takes the squash checkout guard.
	gd := d
	if held {
		gd.landApply = false
	}
	if err := gd.guardCheckout(ctx, t.id, t.repo, t.dir); err != nil {
		return t.fail(ctx, d, stopReason(err), outside(err))
	}
	verifiedSHA, err := t.verifiedSHA(ctx, d)
	if err != nil {
		return err
	}
	line := fmt.Sprintf("ready: verified %s, waits for a clean checkout", verifiedSHA)
	if held {
		line = fmt.Sprintf("ready: held %s, continue lands it as a squash commit", verifiedSHA)
	}
	// A ready event from an earlier attempt (a crash before the status
	// change) skips the diffstat, the pane close and the event: the pane close
	// cannot repeat.
	recorded, err := readyRecorded(d.Ledger, t.id, line)
	if err != nil {
		return t.fail(ctx, d, fmt.Sprintf("read the events of %s: %v", t.id, err), outside(err))
	}
	if !recorded {
		if err := d.recordDiffstat(t.id, t.repo, t.base, t.branch, t.p); err != nil {
			return t.fail(ctx, d, fmt.Sprintf("record diffstat: %v", err), outside(err))
		}
		if t.pane != "" && !d.KeepPanes {
			p := d.planEnd(ctx, t.repo, t.id, t.dir, t.pane)
			if err := d.Herdr.ClosePane(ctx, t.pane); err != nil {
				return t.fail(ctx, d, fmt.Sprintf("cleanup after ready failed: %v", err), outside(err))
			}
			t.pane = ""
			_ = d.reapEnd(ctx, t.id, p)
		}
		if err := t.noter(d)("merge", line); err != nil {
			return err
		}
	}
	if err := d.Ledger.SetStatus(t.id, "ready"); err != nil {
		return t.fail(ctx, d, fmt.Sprintf("set status ready: %v", err), outside(err))
	}
	return nil
}

// verifiedSHA is the sha the task's last check passed on: the checkpoint's
// sha when the task has one, else the branch tip. A stored sha that is not the
// branch tip means the branch moved after the check, so nothing is verified.
func (t *taskState) verifiedSHA(ctx context.Context, d Deps) (string, error) {
	verified, ok, err := lastCheckpoint(d.Ledger, t.id)
	if err != nil {
		return "", t.fail(ctx, d, fmt.Sprintf("read the verified sha: %v", err), outside(err))
	}
	verifiedSHA := verified.SHA
	if !ok || verifiedSHA == "" {
		verifiedSHA, err = d.Git.Head(t.repo, t.branch)
		if err != nil {
			return "", t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
		}
		return verifiedSHA, nil
	}
	tip, err := d.Git.Head(t.repo, t.branch)
	if err != nil {
		return "", t.fail(ctx, d, fmt.Sprintf("read the branch tip: %v", err), outside(err))
	}
	if tip != verifiedSHA {
		err := fmt.Errorf("apply refused: branch tip %s differs from the verified sha %s", tip, verifiedSHA)
		return "", t.fail(ctx, d, err.Error(), outside(err))
	}
	return verifiedSHA, nil
}

// readyRecorded reports whether the task already carries exactly this ready
// merge event line as its newest merge event.
func readyRecorded(l *ledger.Ledger, id, line string) (bool, error) {
	events, err := l.Events(id)
	if err != nil {
		return false, err
	}
	for i := len(events) - 1; i >= 0; i-- {
		if events[i].Kind == "merge" {
			return events[i].Line == line, nil
		}
	}
	return false, nil
}
