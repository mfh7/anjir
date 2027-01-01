package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/proccheck"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

const (
	// stopLockTTLFactor mirrors the watchdog lock's TTL: three stall bounds.
	stopLockTTLFactor = 3
	// stopPoll is how often the stop looks at the lock and the process list.
	stopPoll = 200 * time.Millisecond
	// stopTimeout is the soft bound of the wait after the signal: the watchdog
	// releases its lock only when its current tick ends, and a tick on a busy
	// machine has run past 10 s (D-1738).
	stopTimeout = 60 * time.Second
)

// StopOpts is the injectable part of WatchdogStop. Zero fields mean the real
// thing, except Out, which must be set.
type StopOpts struct {
	// Out receives the one status line of a stop that is not an error.
	Out io.Writer
	// List returns the process list; nil means the real one through loop.ProcessList.
	List func(ctx context.Context) ([]proc.Proc, error)
	// Signal sends sig to pid; nil means the real signal.
	Signal func(pid int, sig os.Signal) error
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Stall is the watchdog's stall bound, which the lock's TTL derives from;
	// zero means the project's stall_after_minutes.
	Stall time.Duration
	// Poll and Timeout bound the wait after the signal; zero means stopPoll
	// and stopTimeout.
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
	expiry, pid, err := proccheck.ParseLockValue(value)
	if err != nil {
		return fmt.Errorf("watchdog: lock value %q is not a lock (%v): nothing signalled", proccheck.Cut(value, proccheck.CommandCut), err)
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
	lockTime := expiry.Add(-stopLockTTLFactor * watchdogstate.StallAfterOr(stall))

	list := o.List
	if list == nil {
		list = loop.ProcessList
	}
	procs, err := list(ctx)
	if err != nil {
		return fmt.Errorf("watchdog stop: process list: %w", err)
	}
	if err := proccheck.CheckWatchdogProc(procs, pid, repo, lockTime, now()); err != nil {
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

	poll, timeout := o.waits()
	deadline := time.Now().Add(timeout)
	for {
		select {
		case <-ctx.Done():
		case <-time.After(poll):
		}
		if err := ctx.Err(); err != nil {
			return fmt.Errorf("watchdog: stop cancelled while waiting for pid %d: %w", pid, err)
		}
		if cur, ok, err := l.Setting(loop.LockKey); err == nil && (!ok || proccheck.LockOwner(cur) != proccheck.LockOwner(value)) {
			break
		}
		if procs, err := list(ctx); err == nil && !proccheck.Listed(procs, pid) {
			break
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("watchdog: sent SIGINT to pid %d but it is still running after %s; it releases its lock when its current tick ends: run anjir2 watchdog stop again, and start a new watchdog only after it prints %q or %q", pid, timeout, "stopped pid", "not running (no lock)")
		}
	}
	fmt.Fprintf(o.Out, "watchdog: stopped pid %d\n", pid)
	return nil
}

// waits returns the poll interval and the bound of the wait after the signal:
// the options' values, or stopPoll and stopTimeout for a zero one.
func (o StopOpts) waits() (poll, timeout time.Duration) {
	poll, timeout = o.Poll, o.Timeout
	if poll <= 0 {
		poll = stopPoll
	}
	if timeout <= 0 {
		timeout = stopTimeout
	}
	return poll, timeout
}
