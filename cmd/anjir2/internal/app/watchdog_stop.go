package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
)

const (
	// stopStartTolerance is how much later than the lock time a process may
	// have started and still be taken for the lock's owner (ps reports whole
	// seconds).
	stopStartTolerance = 5 * time.Second
	// stopCommandCut is how much of a foreign command line the refusal prints.
	stopCommandCut = 100
	// stopLockTTLFactor mirrors the watchdog lock's TTL: three stall bounds.
	stopLockTTLFactor = 3
)

// StopOpts is the injectable part of WatchdogStop. Zero fields mean the real
// thing, except Out, which must be set.
type StopOpts struct {
	// Out receives the one status line of a stop that is not an error.
	Out io.Writer
	// List returns the process list; nil means one real ps call.
	List func(ctx context.Context) ([]proc.Proc, error)
	// Signal sends sig to pid; nil means the real signal.
	Signal func(pid int, sig os.Signal) error
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Stall is the watchdog's stall bound, which the lock's TTL derives from;
	// zero means the project's stall_after_minutes.
	Stall time.Duration
	// Poll and Timeout bound the wait after the signal; zero means 200ms and 10s.
	Poll, Timeout time.Duration
}

// WatchdogStop stops the watchdog of repo from its ledger lock. The pid comes
// from the lock value only and is checked against one process list: it must be
// listed, run the anjir2 binary with the watchdog command as its first argument and
// name this repository in its one --repo, and have started no later
// than the lock was taken. Any failed check signals nothing and returns an
// error. On success it sends SIGINT, which the watchdog handles by releasing its
// lock, and waits a bounded time for the lock to go. It never searches the
// process list for a pid and never sends any other signal.
func (a *App) WatchdogStop(ctx context.Context, repo string, o StopOpts) error {
	if err := guardRepo(repo); err != nil {
		return err
	}
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(o.Out, "watchdog: not running (no lock)")
			return nil
		}
		return fmt.Errorf("watchdog stop: %w", err)
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return fmt.Errorf("watchdog stop: open ledger: %w", err)
	}
	defer l.Close()

	value, ok, err := l.Setting(loop.LockKey)
	if err != nil {
		return fmt.Errorf("watchdog stop: read lock: %w", err)
	}
	if !ok {
		fmt.Fprintln(o.Out, "watchdog: not running (no lock)")
		return nil
	}
	expiry, pid, err := parseLockValue(value)
	if err != nil {
		return fmt.Errorf("watchdog: lock value %q is not a lock (%v): nothing signalled", cut(value, stopCommandCut), err)
	}

	now := time.Now
	if o.Now != nil {
		now = o.Now
	}
	stall := o.Stall
	if stall <= 0 {
		p, err := config.Load(repo)
		if err != nil {
			return fmt.Errorf("watchdog stop: %w", err)
		}
		stall = time.Duration(p.StallAfterMinutes) * time.Minute
	}
	// The lock record holds its expiry, renewed on every tick, and no start
	// time: the last renewal is expiry - TTL, which is never earlier than the
	// moment the owner started, so a process that started later is not it.
	lockTime := expiry.Add(-stopLockTTLFactor * board.StallAfterOr(stall))

	list := o.List
	if list == nil {
		list = loop.ProcessList
	}
	procs, err := list(ctx)
	if err != nil {
		return fmt.Errorf("watchdog stop: process list: %w", err)
	}
	if err := checkWatchdogProc(procs, pid, repo, lockTime, now()); err != nil {
		return err
	}

	signal := o.Signal
	if signal == nil {
		signal = func(pid int, sig os.Signal) error {
			p, err := os.FindProcess(pid)
			if err != nil {
				return err
			}
			return p.Signal(sig)
		}
	}
	if err := signal(pid, os.Interrupt); err != nil {
		return fmt.Errorf("watchdog: signal pid %d: %w", pid, err)
	}

	poll, timeout := o.Poll, o.Timeout
	if poll <= 0 {
		poll = 200 * time.Millisecond
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-ctx.Done():
		case <-time.After(poll):
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("watchdog: stop cancelled while waiting for pid %d: %w", pid, err)
		}
		if cur, ok, err := l.Setting(loop.LockKey); err == nil && (!ok || lockOwner(cur) != lockOwner(value)) {
			break
		}
		if procs, err := list(ctx); err == nil && !listed(procs, pid) {
			break
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("watchdog: sent SIGINT to pid %d but it is still running after %s", pid, timeout)
		}
	}
	fmt.Fprintf(o.Out, "watchdog: stopped pid %d\n", pid)
	return nil
}

// parseLockValue reads "<unix expiry>:<pid>:<token>".
func parseLockValue(value string) (expiry time.Time, pid int, err error) {
	expText, owner, found := strings.Cut(value, ":")
	if !found {
		return time.Time{}, 0, errors.New("no owner")
	}
	secs, err := strconv.ParseInt(expText, 10, 64)
	if err != nil {
		return time.Time{}, 0, errors.New("no expiry")
	}
	pidText, _, _ := strings.Cut(owner, ":")
	pid, err = strconv.Atoi(pidText)
	if err != nil || pid <= 1 {
		return time.Time{}, 0, errors.New("no pid")
	}
	return time.Unix(secs, 0), pid, nil
}

// lockOwner is the owner part ("<pid>:<token>") of a lock value. A renewal
// changes the expiry but not the owner, so only the owner tells a release (or a
// takeover) from a renewal by the process that is still running.
func lockOwner(value string) string {
	_, owner, _ := strings.Cut(value, ":")
	return owner
}

// listed reports whether pid is in procs.
func listed(procs []proc.Proc, pid int) bool {
	for _, p := range procs {
		if p.PID == pid {
			return true
		}
	}
	return false
}

// checkWatchdogProc is the identity check of the lock's pid. The pid is looked
// up by number only.
func checkWatchdogProc(procs []proc.Proc, pid int, repo string, lockTime, now time.Time) error {
	var p *proc.Proc
	for i := range procs {
		if procs[i].PID == pid {
			p = &procs[i]
			break
		}
	}
	if p == nil {
		return fmt.Errorf("watchdog: lock names pid %d but it is not in the process list: not signalled", pid)
	}
	refuse := func(why string) error {
		return fmt.Errorf("watchdog: lock names pid %d but %s: not signalled", pid, why)
	}
	fields := strings.Fields(p.Command)
	if len(fields) < 2 || filepath.Base(fields[0]) != "anjir2" || fields[1] != "watchdog" {
		return refuse(fmt.Sprintf("its command line is %q", cut(p.Command, stopCommandCut)))
	}
	repos := repoArgs(p.Command)
	if len(repos) > 1 {
		return refuse("its command line names --repo more than once")
	}
	if len(repos) == 0 {
		return refuse("its command line has no --repo (a watchdog started by hand: stop that one by hand)")
	}
	if len(repos) == 1 {
		// A relative path would be resolved against the target's working
		// directory, which is not known here, so it is refused.
		if !filepath.IsAbs(repos[0]) {
			return refuse(fmt.Sprintf("its --repo %q is relative", cut(repos[0], stopCommandCut)))
		}
		if !sameDir(repos[0], repo) {
			return refuse(fmt.Sprintf("its --repo is %q, not this repository", cut(repos[0], stopCommandCut)))
		}
	}
	if started := now.Add(-p.Elapsed); started.After(lockTime.Add(stopStartTolerance)) {
		return refuse("it started after the lock was taken (a reused pid)")
	}
	return nil
}

// repoArgs returns the value of every --repo argument of a command line. A
// value runs to the next " --" so a directory with spaces stays whole.
func repoArgs(command string) []string {
	var out []string
	for _, sep := range []string{" --repo ", " --repo="} {
		rest := command
		for {
			i := strings.Index(rest, sep)
			if i < 0 {
				break
			}
			rest = rest[i+len(sep):]
			v := rest
			if j := strings.Index(v, " --"); j >= 0 {
				v = v[:j]
			}
			out = append(out, strings.TrimSpace(v))
		}
	}
	return out
}

// sameDir reports whether two paths are one directory after EvalSymlinks; a
// path that cannot be resolved is compared as given.
func sameDir(a, b string) bool {
	resolve := func(p string) string {
		if abs, err := filepath.Abs(p); err == nil {
			p = abs
		}
		if r, err := filepath.EvalSymlinks(p); err == nil {
			return r
		}
		return filepath.Clean(p)
	}
	return resolve(a) == resolve(b)
}

// cut shortens s to n bytes.
func cut(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
