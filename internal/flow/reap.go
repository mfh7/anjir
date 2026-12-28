package flow

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/reap"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// ReapBound bounds one plan or one stop: its lists, grace time and signals.
const ReapBound = 30 * time.Second

// CloseBound bounds one pane close in finalize: a hung close must not starve
// the stop of the targets planned before it.
const CloseBound = 10 * time.Second

// closeReapBound returns the close and reap bounds; tests set it, so a hung
// close or list is a short wait, not a real one.
var closeReapBound = func() (close, reap time.Duration) { return CloseBound, ReapBound }

// Reaper stops what an ended task leaves running (*reap.Reaper): Plan reads
// the targets before the pane closes or the good end removes the worktree,
// Stop signals them after, and Left looks once more after the stop.
type Reaper interface {
	Plan(ctx context.Context, pane string, marks []string) ([]proc.Proc, error)
	Stop(ctx context.Context, targets []proc.Proc) (reap.Report, error)
	Left(ctx context.Context, targets []proc.Proc) ([]proc.Proc, error)
}

// ReapMarks are the paths an orphan of task id names in its command line: the
// task's scratch folder, the review round's folder and the worktree (when
// known), each as given and, when that differs, symlink-resolved, since ps
// shows the path the process used. A
// resolution is kept only when it names the same entry under the mark's own
// root (the scratch root, or the folder that holds the worktree); one that
// points at another folder is dropped with one warning, so a link out of the
// task's roots can never name an unrelated process. The warning is the
// caller's to surface; nil when every resolution stayed home.
func ReapMarks(repo, id, worktree string) ([]string, error) {
	var marks []string
	var warn error
	add := func(m, root string) {
		if m == "" {
			return
		}
		marks = append(marks, m)
		r := resolved(m)
		if r == m {
			return
		}
		if filepath.Base(r) != filepath.Base(m) {
			warn = errors.Join(warn, fmt.Errorf("reap: mark %s resolves to %s, another folder: dropped", m, r))
			return
		}
		if !below(root, r) {
			warn = errors.Join(warn, fmt.Errorf("reap: mark %s resolves to %s, outside %s: dropped", m, r, root))
			return
		}
		marks = append(marks, r)
	}
	add(scratch.Dir(repo, id), resolved(scratch.Root(repo)))
	add(scratch.RoundDir(repo, id), resolved(scratch.Root(repo)))
	add(worktree, resolved(filepath.Dir(worktree)))
	return marks, warn
}

// below reports whether p lies strictly under root.
func below(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// resolved is p with its symlinks resolved; a path that is gone is resolved
// through its nearest folder that is there, and keeps its last path element.
func resolved(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	if d := filepath.Dir(p); d != p {
		return filepath.Join(resolved(d), filepath.Base(p))
	}
	return p
}

// PlanReap reads the targets of pane and marks within the reap bound; a
// failure is returned as reap: ..., with the targets the plan still found.
func PlanReap(ctx context.Context, rp Reaper, pane string, marks []string) ([]proc.Proc, error) {
	if rp == nil {
		return nil, nil
	}
	_, bound := closeReapBound()
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	targets, err := rp.Plan(ctx, pane, marks)
	if err != nil {
		err = fmt.Errorf("reap: %w", err)
	}
	return targets, err
}

// StopReap signals targets within the reap bound and returns what it did as
// one warning, nil when it signalled nothing and nothing failed: the report's
// line (reap: stopped ...) and the failure (reap: ...).
func StopReap(ctx context.Context, rp Reaper, targets []proc.Proc) error {
	if rp == nil || len(targets) == 0 {
		return nil
	}
	_, bound := closeReapBound()
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	r, err := rp.Stop(ctx, targets)
	var errs []error
	if line := r.Line(); line != "" {
		errs = append(errs, errors.New(line))
	}
	if err != nil {
		errs = append(errs, fmt.Errorf("reap: %w", err))
	}
	return errors.Join(errs...)
}

// LookAgain looks once more after a stop and returns the watchdog line of the
// reap: the text of what StopReap did (did), then the first result that holds:
// not checked, still running after the stop, what the second plan leaves alone,
// or checked. prior is what went wrong before the stop. Every line break inside
// a part becomes "; ", and did loses its own "reap: " prefix.
func LookAgain(ctx context.Context, rp Reaper, targets []proc.Proc, marks []string, prior, did error) string {
	if rp == nil {
		return ""
	}
	_, bound := closeReapBound()
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	left, leftErr := rp.Left(ctx, targets)
	second, planErr := rp.Plan(ctx, "", marks)
	var parts []string
	if did != nil {
		parts = append(parts, didText(did))
	}
	fails := priorFailures(prior)
	if leftErr != nil {
		fails = append(fails, leftErr)
	}
	if planErr != nil && !reap.OnlyLeftAlone(planErr) {
		fails = append(fails, planErr)
	}
	switch {
	case len(fails) > 0:
		texts := make([]string, len(fails))
		for i, e := range fails {
			texts[i] = oneLine(e)
		}
		parts = append(parts, "not checked: "+strings.Join(texts, "; "))
	case len(left) > 0 || len(second) > 0:
		parts = append(parts, "still running after the stop: "+leftRunning(left, second))
	case planErr != nil && reap.OnlyLeftAlone(planErr):
		parts = append(parts, oneLine(planErr))
	default:
		parts = append(parts, "checked, no process of this task is left")
	}
	return "reap: " + strings.Join(parts, "; ")
}

// priorFailures returns the parts of prior that count as errors: a
// *reap.LeftAlone part does not, every other part does.
func priorFailures(prior error) []error {
	if prior == nil {
		return nil
	}
	parts := []error{prior}
	if j, ok := prior.(interface{ Unwrap() []error }); ok {
		parts = j.Unwrap()
	}
	var out []error
	for _, p := range parts {
		if p != nil && !reap.OnlyLeftAlone(p) {
			out = append(out, p)
		}
	}
	return out
}

// didText returns did's text without its own "reap: " prefix on each line,
// every line break becoming "; ".
func didText(err error) string {
	lines := strings.Split(strings.ReplaceAll(err.Error(), "\r\n", "\n"), "\n")
	for i, s := range lines {
		lines[i] = strings.TrimPrefix(s, "reap: ")
	}
	return strings.Join(lines, "; ")
}

// oneLine returns err's text with every line break becoming "; ".
func oneLine(err error) string {
	return strings.Join(strings.Split(strings.ReplaceAll(err.Error(), "\r\n", "\n"), "\n"), "; ")
}

// leftRunning names the union of left and second by pid, in pid order, each
// command cut to 80 runes, joined with ", ".
func leftRunning(left, second []proc.Proc) string {
	seen := map[int]bool{}
	var all []proc.Proc
	for _, list := range [][]proc.Proc{left, second} {
		for _, p := range list {
			if !seen[p.PID] {
				seen[p.PID] = true
				all = append(all, p)
			}
		}
	}
	slices.SortFunc(all, func(a, b proc.Proc) int { return cmp.Compare(a.PID, b.PID) })
	items := make([]string, len(all))
	for i, p := range all {
		cmd := []rune(p.Command)
		if len(cmd) > 80 {
			cmd = cmd[:80]
		}
		items[i] = fmt.Sprintf("%d %s", p.PID, string(cmd))
	}
	return strings.Join(items, ", ")
}

// endPlan is the first look of a task's end: the marks, the targets to stop
// and the two errors of the marks read and the plan.
type endPlan struct {
	marks   []string
	targets []proc.Proc
	warn    error
	planErr error
}

// planEnd reads the marks and plans the targets of an end, detached from ctx's
// cancellation as finalize's own steps are. With d.Reap nil it returns the zero
// value.
func (d Deps) planEnd(ctx context.Context, repo, id, dir, pane string) endPlan {
	if d.Reap == nil {
		return endPlan{}
	}
	ctx = context.WithoutCancel(ctx)
	marks, warn := ReapMarks(repo, id, dir)
	targets, planErr := PlanReap(ctx, d.Reap, pane, marks)
	return endPlan{marks: marks, targets: targets, warn: warn, planErr: planErr}
}

// reapEnd stops the planned targets, looks again and records the result as a
// watchdog event; it returns what StopReap returned. With d.Reap nil it does
// nothing and writes no event.
func (d Deps) reapEnd(ctx context.Context, id string, p endPlan) error {
	if d.Reap == nil {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	did := StopReap(ctx, d.Reap, p.targets)
	line := LookAgain(ctx, d.Reap, p.targets, p.marks, errors.Join(p.warn, p.planErr), did)
	_ = d.Ledger.AddEvent(id, "watchdog", line)
	return did
}
