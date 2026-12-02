package flow

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// The main checkout is clean when a squash-mode run starts (flow requires it),
// and it must stay clean while the run lasts: a worker that edits it instead of
// its worktree, or anything else writing there, must stop the run before the
// work lands. An apply-mode run starts on a dirty checkout and guards only the
// paths of its own change. Another run that lands at the same moment briefly
// leaves the checkout dirty (a staged squash merge), so a dirty answer is asked
// again before it counts.
const (
	// checkoutRetries is how often a dirty checkout is asked about again.
	checkoutRetries = 5
	// checkoutBackoff is the wait between two such answers.
	checkoutBackoff = 400 * time.Millisecond
	// checkoutNamedFiles bounds the dirty paths an escalate event names.
	checkoutNamedFiles = 5
	// appliedEventsPage is how many events one page of the applied-task read
	// asks the ledger for.
	appliedEventsPage = 200
)

// checkoutMoved is the error of a run stopped because the main checkout
// changed underneath it. It names the first dirty files and says where the
// work is safe.
type checkoutMoved struct {
	files []string // the first checkoutNamedFiles dirty paths
	dir   string   // the task's worktree
}

// Error is the message the user sees: the escalate line, then where the work
// is safe. The escalate event itself keeps the line short; finalize names the
// worktree path after it.
func (e checkoutMoved) Error() string {
	return fmt.Sprintf("%s; nothing landed, the work is safe in the worktree %s", e.reason(), e.dir)
}

// strayStateHint follows the escalate line when a named file sits under
// .anjir2/ and is not its tracked project.toml. It names a possible cause only:
// a path cannot show who wrote the file.
const strayStateHint = " (a possible cause, not a certainty: an agent may have opened a path in the main checkout's .anjir2/ by hand; check what made the file before removing it)"

// reason is the escalate line of a run stopped by e: the first dirty files,
// and the stray-state hint when one of them sits under .anjir2/.
func (e checkoutMoved) reason() string {
	line := fmt.Sprintf("the main checkout changed during the run: %s", strings.Join(e.files, ", "))
	for _, f := range e.files {
		if strings.HasPrefix(f, ".anjir2/") && f != ".anjir2/project.toml" {
			return line + strayStateHint
		}
	}
	return line
}

// stopReason is the reason a run stopped with err: the checkout guard's line
// when the main checkout changed, else the error's own text.
func stopReason(err error) string {
	var moved checkoutMoved
	if errors.As(err, &moved) {
		return moved.reason()
	}
	return err.Error()
}

// guardCheckout reports an error when the main checkout of repo changed and
// stayed changed. A dirty answer is asked again up to checkoutRetries times,
// checkoutBackoff apart, because a parallel run that lands right now holds the
// checkout dirty for a moment; only a checkout that stays dirty counts. The
// error is a checkoutMoved, which names the files and the worktree at dir. An
// apply-mode run asks a narrower question (see guardApply), which needs the task
// ID to find the state the run started from.
func (d Deps) guardCheckout(ctx context.Context, id, repo, dir string) error {
	if d.landApply {
		return d.guardApply(ctx, id, repo, dir)
	}
	for attempt := 1; ; attempt++ {
		files, err := d.Git.DirtyFiles(repo)
		if err != nil {
			return fmt.Errorf("check the main checkout: %w", err)
		}
		if len(files) == 0 {
			return nil
		}
		if attempt >= checkoutRetries {
			if len(files) > checkoutNamedFiles {
				files = files[:checkoutNamedFiles]
			}
			return checkoutMoved{files: files, dir: dir}
		}
		if err := sleepCtx(ctx, checkoutBackoff); err != nil {
			return fmt.Errorf("check the main checkout: %w", err)
		}
	}
}

// guardApply is the guard of an apply-mode run: the main checkout may be dirty,
// so what counts is a path that was clean when the run started and that belongs
// to this task's own change. The start set also holds the files of every task
// that applied after this one started: an apply writes into the main checkout
// without a commit, so those paths are the user's own from this task's point of
// view, the same as a path that was already dirty at start. It is asked again the
// same way a squash-mode answer is, because a parallel run that lands right now
// holds its paths for a moment.
func (d Deps) guardApply(ctx context.Context, id, repo, dir string) error {
	start, err := readApplyStart(d.ReportDir, id)
	if err != nil {
		return err
	}
	applied, err := d.appliedSince(id)
	if err != nil {
		return err
	}
	start.paths = append(start.paths, applied...)
	for attempt := 1; ; attempt++ {
		files, err := d.applyHit(repo, dir, start)
		if err != nil {
			return fmt.Errorf("check the main checkout: %w", err)
		}
		if len(files) == 0 {
			return nil
		}
		if attempt >= checkoutRetries {
			if len(files) > checkoutNamedFiles {
				files = files[:checkoutNamedFiles]
			}
			return checkoutMoved{files: files, dir: dir}
		}
		if err := sleepCtx(ctx, checkoutBackoff); err != nil {
			return fmt.Errorf("check the main checkout: %w", err)
		}
	}
}

// appliedSince answers the paths that the tasks applied after task id started
// wrote into the main checkout. It starts from the id of the task's first event,
// because the apply-start file is written after that event and before the first
// dispatch, and an apply in between would be in neither set. Event ids are
// global and only grow, so one cursor over the ledger's pages finds them.
func (d Deps) appliedSince(id string) ([]string, error) {
	events, err := d.Ledger.Events(id)
	if err != nil {
		return nil, fmt.Errorf("read the events of %s: %w", id, err)
	}
	var cursor int64
	if len(events) > 0 {
		cursor = events[0].ID
	}
	var paths []string
	for {
		page, err := d.Ledger.EventsSince(cursor, appliedEventsPage)
		if err != nil {
			return nil, fmt.Errorf("read the applied tasks: %w", err)
		}
		for _, event := range page {
			cursor = event.ID
			if event.Kind != "merge" || event.Task == id {
				continue
			}
			// The applied merge event is the one applyWrite records; a ready
			// line and a squash landing read as something else.
			if !strings.HasPrefix(event.Line, "applied "+event.Task+" onto ") {
				continue
			}
			list, err := readAppliedList(d.ReportDir, event.Task)
			if err != nil {
				return nil, err
			}
			paths = append(paths, list...)
		}
		if len(page) < appliedEventsPage {
			return paths, nil
		}
	}
}

// sleepCtx waits for d, or returns early with the context's error.
func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}
