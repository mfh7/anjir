// Package reap stops an ended task's processes: its pane's tree, the orphans
// whose command line names its scratch folder or worktree, and orphan trees
// standing at or below that folder whose own tree names it. An orphan is a child
// of pid 1 or of a user's systemd on Unix (orphanParents); on Windows its PPID
// is 1 because its parent is gone (proc.List), and working folders stay unknown
// (proc.Cwds empty), so only the command line finds it. It signals them; proc,
// which it reads, stays read-only. It imports proc and the standard library only.
package reap

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// Sig is one of the two signals Stop sends.
type Sig int

const (
	// Term asks a process to end, so its own cleanup runs. On Windows Term
	// ends the process at once (signal_windows.go).
	Term Sig = iota + 1
	// Kill ends a process that is still there after the grace time; on Windows
	// it ends the process at once like Term.
	Kill
)

// Ops are the seams of reap: the list, working folders, signal and clock.
type Ops struct {
	List   func(ctx context.Context) ([]proc.Proc, error)
	Signal func(pid int, s Sig) error
	Sleep  func(ctx context.Context, d time.Duration) error
	// Cwd reads working folders; nil reads none.
	Cwd func(ctx context.Context, pids []int) (map[int]string, error)
	// Now is the clock of the grace deadline; nil means time.Now.
	Now func() time.Time
	// Grace is how long Stop waits after Term; zero means 5 s. Poll is how
	// often it reads the list meanwhile; zero means 100 ms.
	Grace, Poll time.Duration
}

// Report names the processes Stop signalled: Stopped got Term, Killed got
// Kill after the grace time.
type Report struct {
	Stopped, Killed []int
}

// Line is the task event of r, empty when nothing was signalled.
func (r Report) Line() string {
	if len(r.Stopped) == 0 && len(r.Killed) == 0 {
		return ""
	}
	noun := "processes"
	if len(r.Stopped) == 1 {
		noun = "process"
	}
	line := fmt.Sprintf("reap: stopped %d %s (pids %s)", len(r.Stopped), noun, strings.Trim(fmt.Sprint(r.Stopped), "[]"))
	if len(r.Killed) > 0 {
		line += fmt.Sprintf(" (killed: pids %s)", strings.Trim(fmt.Sprint(r.Killed), "[]"))
	}
	return line
}

// LeftAlone names orphans at or below a mark's folder whose tree names
// no mark; Command is cut to 80 runes and Cwd is the folder.
type LeftAlone struct {
	Procs []proc.Proc
}

// Error names each process by pid, cut command and folder.
func (e *LeftAlone) Error() string {
	lines := make([]string, len(e.Procs))
	for i, p := range e.Procs {
		lines[i] = fmt.Sprintf("pid %d left alone: %q in %s names no mark in its tree", p.PID, p.Command, p.Cwd)
	}
	return strings.Join(lines, "\n")
}

// OnlyLeftAlone reports whether err unwraps to a *LeftAlone; a join gives false.
func OnlyLeftAlone(err error) bool {
	for ; err != nil; err = errors.Unwrap(err) {
		if _, ok := err.(*LeftAlone); ok {
			return true
		}
	}
	return false
}

// Plan returns the processes to stop, in pid order: each root, every orphan
// whose command line names a mark or whose folder is at or below one
// with a mark in its tree, and every process below them. Pid 1, self and an
// ancestor of self stay excluded, also inside a folder-rooted tree.
func Plan(all []proc.Proc, roots []int, marks []string, self int) []proc.Proc {
	picked, _ := plan(all, roots, marks, self)
	return picked
}

func plan(all []proc.Proc, roots []int, marks []string, self int) ([]proc.Proc, []proc.Proc) {
	byPID := make(map[int]proc.Proc, len(all))
	children := make(map[int][]int, len(all))
	for _, p := range all {
		byPID[p.PID] = p
		children[p.PPID] = append(children[p.PPID], p.PID)
	}
	skip := map[int]bool{}
	for pid := self; pid > 1 && !skip[pid]; {
		skip[pid] = true
		p, ok := byPID[pid]
		if !ok {
			break
		}
		pid = p.PPID
	}
	parents := orphanParents(all)
	rules := systemRules()
	queue := append([]int(nil), roots...)
	var left []proc.Proc
	for _, p := range all {
		if !parents[p.PPID] || parents[p.PID] {
			continue
		}
		in := p.Cwd != "" && rules.atOrBelowAny(p.Cwd, marks)
		switch {
		case rules.namesAny(p.Command, marks), in && treeNamesAny(p, all, skip, marks, rules):
			queue = append(queue, p.PID)
		case in && p.PID > 1 && !skip[p.PID] && !slices.Contains(roots, p.PID):
			cmd := []rune(p.Command)
			p.Command = string(cmd[:min(len(cmd), 80)])
			left = append(left, p)
		}
	}
	picked := map[int]proc.Proc{}
	for len(queue) > 0 {
		pid := queue[0]
		queue = queue[1:]
		p, ok := byPID[pid]
		if _, seen := picked[pid]; !ok || seen || pid <= 1 || skip[pid] {
			continue
		}
		picked[pid] = p
		queue = append(queue, children[pid]...)
	}
	out := make([]proc.Proc, 0, len(picked))
	for _, p := range picked {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })
	return out, left
}

// treeNamesAny reports whether a pickable descendant of p names a mark.
func treeNamesAny(p proc.Proc, all []proc.Proc, skip map[int]bool, marks []string, rules pathRules) bool {
	return slices.ContainsFunc(proc.Descendants(all, p.PID), func(d proc.Proc) bool {
		return d.PID > 1 && !skip[d.PID] && rules.namesAny(d.Command, marks)
	})
}

// Stop sends Term to each target that is still the same process, polls while
// any of them stays until the grace deadline, then sends Kill to each that is
// still the same process. Each target is checked in a fresh list right before
// its own signal, so a pid reused after an earlier signal of the batch is never
// signalled. A pid whose command line changed is reused and is skipped.
//
// A target whose Term fails stays under watch and is polled with the others
// until the grace deadline. If it is gone, or its pid has another command, at
// the last look, its error is dropped and it is not counted as stopped. If it
// is still the same process at the deadline, its error is returned as
// "signal <pid>: <cause>" and it gets no Kill. Errors keep the order of the
// targets. A failed Kill is in the returned error and the batch goes on. A
// failed list or sleep returns at once with the refused Term errors not
// dropped yet, and signals nothing more.
func Stop(ctx context.Context, targets []proc.Proc, o Ops) (Report, error) {
	var r Report
	if len(targets) == 0 {
		return r, nil
	}
	grace, poll := o.Grace, o.Poll
	if grace <= 0 {
		grace = 5 * time.Second
	}
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	refused := map[int]error{}
	var left []proc.Proc
	for _, p := range targets {
		live, err := same(ctx, o, []proc.Proc{p})
		if err != nil {
			return r, errors.Join(append(heldErrs(left, refused), err)...)
		}
		if len(live) == 0 {
			continue
		}
		if err := o.Signal(p.PID, Term); err != nil {
			refused[p.PID] = fmt.Errorf("signal %d: %w", p.PID, err)
			left = append(left, p)
			continue
		}
		r.Stopped = append(r.Stopped, p.PID)
		left = append(left, p)
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(grace)
	for len(left) > 0 {
		rest := deadline.Sub(now())
		if rest <= 0 {
			break
		}
		if err := o.Sleep(ctx, min(poll, rest)); err != nil {
			return r, errors.Join(append(heldErrs(left, refused), err)...)
		}
		live, err := same(ctx, o, left)
		if err != nil {
			return r, errors.Join(append(heldErrs(left, refused), err)...)
		}
		left = live
	}
	var errs []error
	for i, p := range left {
		if err := refused[p.PID]; err != nil {
			errs = append(errs, err)
			continue
		}
		live, err := same(ctx, o, []proc.Proc{p})
		if err != nil {
			return r, errors.Join(append(append(errs, heldErrs(left[i:], refused)...), err)...)
		}
		if len(live) == 0 {
			continue
		}
		if err := o.Signal(p.PID, Kill); err != nil {
			errs = append(errs, fmt.Errorf("kill %d: %w", p.PID, err))
			continue
		}
		r.Killed = append(r.Killed, p.PID)
	}
	return r, errors.Join(errs...)
}

// heldErrs returns the refused Term errors of the targets still in left, in
// their order.
func heldErrs(left []proc.Proc, refused map[int]error) []error {
	var errs []error
	for _, p := range left {
		if err := refused[p.PID]; err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}

// same returns the targets that one fresh list shows with the same pid and
// command line.
func same(ctx context.Context, o Ops, targets []proc.Proc) ([]proc.Proc, error) {
	all, err := o.List(ctx)
	if err != nil {
		return nil, fmt.Errorf("list processes: %w", err)
	}
	now := make(map[int]string, len(all))
	for _, p := range all {
		now[p.PID] = p.Command
	}
	var out []proc.Proc
	for _, p := range targets {
		if cmd, ok := now[p.PID]; ok && cmd == p.Command {
			out = append(out, p)
		}
	}
	return out, nil
}

// Reaper plans and stops the processes of one pane and its marks. PanePID
// returns the pane's root process (0 when herdr does not know the pane); nil
// plans no pane tree. Self is anjir2's own pid, never planned.
type Reaper struct {
	PanePID func(ctx context.Context, pane string) (int, error)
	Ops     Ops
	Self    int
}

// PaneBound bounds the pane pid read inside a Plan, so a hung herdr call
// leaves the process list the rest of the caller's bound; a timed-out pane
// read is one warning, and the marks still reap. It is a var so the timeout
// test sets it and waits a fraction of a second, not a real 5 s.
var PaneBound = 5 * time.Second

// Plan lists once, reads the orphans' working folders when marks are given, and
// returns Plan's targets for the pane's root and marks. Failed reads and
// LeftAlone entries are warnings; the command-line plan stands.
func (rp *Reaper) Plan(ctx context.Context, pane string, marks []string) ([]proc.Proc, error) {
	var roots []int
	var paneErr error
	if pane != "" && rp.PanePID != nil {
		pctx, cancel := context.WithTimeout(ctx, PaneBound)
		pid, err := rp.PanePID(pctx, pane)
		cancel()
		if err != nil {
			paneErr = fmt.Errorf("pane %s: %w", pane, err)
		} else if pid > 0 {
			roots = append(roots, pid)
		}
	}
	all, err := rp.Ops.List(ctx)
	if err != nil {
		return nil, errors.Join(paneErr, fmt.Errorf("list processes: %w", err))
	}
	parents := orphanParents(all)
	cwds := map[int]string{}
	var cwdErr error
	if len(marks) > 0 && rp.Ops.Cwd != nil {
		var pids []int
		for _, p := range all {
			if parents[p.PPID] {
				pids = append(pids, p.PID)
			}
		}
		if cwds, cwdErr = rp.Ops.Cwd(ctx, pids); cwdErr != nil {
			cwds, cwdErr = nil, fmt.Errorf("cwd: %w", cwdErr)
		}
	}
	all = slices.Clone(all)
	for i := range all {
		all[i].Cwd = ""
		if parents[all[i].PPID] {
			all[i].Cwd = cwds[all[i].PID]
		}
	}
	targets, left := plan(all, roots, marks, rp.Self)
	errs := slices.DeleteFunc([]error{paneErr, cwdErr}, func(e error) bool { return e == nil })
	if len(left) > 0 {
		errs = append(errs, &LeftAlone{Procs: left})
	}
	if len(errs) == 1 {
		return targets, errs[0]
	}
	return targets, errors.Join(errs...)
}

// Left returns the targets one fresh list still shows with the same pid and
// command line. A killed process needs a moment to leave the list, so it asks
// again every Poll (100 ms when zero) for at most 1 second and returns at once
// when none is left. No targets: no list, nil.
func (rp *Reaper) Left(ctx context.Context, targets []proc.Proc) ([]proc.Proc, error) {
	if len(targets) == 0 {
		return nil, nil
	}
	o := rp.Ops
	poll := o.Poll
	if poll <= 0 {
		poll = 100 * time.Millisecond
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	deadline := now().Add(time.Second)
	for {
		left, err := same(ctx, o, targets)
		if err != nil {
			return nil, err
		}
		if len(left) == 0 {
			return nil, nil
		}
		rest := deadline.Sub(now())
		if rest <= 0 {
			return left, nil
		}
		if err := o.Sleep(ctx, min(poll, rest)); err != nil {
			return nil, err
		}
	}
}

// Stop runs Stop with the reaper's Ops.
func (rp *Reaper) Stop(ctx context.Context, targets []proc.Proc) (Report, error) {
	return Stop(ctx, targets, rp.Ops)
}

// Real returns the Ops of the machine: proc.List for the process list (one ps
// call on macOS and Linux, a snapshot on Windows), proc.Cwds for working
// folders, the platform's signal (signal_unix.go or signal_windows.go) and a
// ctx-bound sleep.
func Real() Ops {
	return Ops{
		List: func(ctx context.Context) ([]proc.Proc, error) { return proc.List(ctx, proc.ExecRunner) },
		Cwd: func(ctx context.Context, pids []int) (map[int]string, error) {
			return proc.Cwds(ctx, proc.ExecRunner, pids)
		},
		Signal: signal,
		Sleep: func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		},
	}
}
