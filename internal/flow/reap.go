package flow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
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

// Reaper stops what a stopped task leaves running (*reap.Reaper): Plan reads
// the targets before the pane closes, Stop signals them after.
type Reaper interface {
	Plan(ctx context.Context, pane string, marks []string) ([]proc.Proc, error)
	Stop(ctx context.Context, targets []proc.Proc) (reap.Report, error)
}

// ReapMarks are the paths an orphan of task id names in its command line: the
// scratch folder and the worktree (when known), each as given and, when that
// differs, symlink-resolved, since ps shows the path the process used. A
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
