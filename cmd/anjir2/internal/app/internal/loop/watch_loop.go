package loop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

const (
	// defaultInterval is how often the loop ticks when Interval is unset.
	defaultInterval = 30 * time.Second
	// paneStatusKind is the herdr event kind the loop subscribes to per pane.
	// herdr requires a pane id for it, passed as kind:pane_id.
	paneStatusKind = herdr.EventAgentStatusChanged
)

// LoopObserver turns the world into one watchdog input per tick.
type LoopObserver interface {
	Tick(ctx context.Context) (TickResult, error)
}

// LoopExecutor applies the actions of one tick.
type LoopExecutor interface {
	Apply(ctx context.Context, actions []watchdog.Action) error
}

// ErrLockLost is the fatal error of a watchdog whose single-instance claim is
// gone: another process may be running, so this one must stop at once instead
// of acting twice.
var ErrLockLost = errors.New("watchdog lock lost: another watchdog may be running")

// ErrWatchdogIdle is the sentinel a tick returns when the watchdog has been
// idle long enough: the process exits 0 and releases its lock, so a watchdog
// never outlives the last task.
var ErrWatchdogIdle = errors.New("watchdog idle: no running run, no open task and no live seat pane")

// LockRenewer renews the watchdog's single-instance claim. Renew returns false
// when the claim is no longer this process's, which stops the loop.
type LockRenewer interface {
	Renew() (bool, error)
}

// SeatLiveness reports whether a seat pane (the manager or the architect) is
// set and alive. The watchdog asks it only when nothing else is running, so a
// live seat keeps the idle exit away.
type SeatLiveness interface {
	SeatLive(ctx context.Context) bool
}

// ApplyTicker starts the apply of a ready task once per tick and reports
// whether a ready task waits for it. *ApplyTrigger satisfies it.
type ApplyTicker interface {
	Tick(ctx context.Context, now time.Time) (bool, error)
}

// EventStream is the herdr event stream the loop subscribes to. *herdr.Client
// satisfies it.
type EventStream interface {
	Subscribe(ctx context.Context, kinds ...string) (<-chan herdr.Event, error)
}

// Loop ties the observer, the checkpoint rule, the table and the executor
// together. It is a library type: the command and the real adapters come in
// the next ticket.
type Loop struct {
	Observer   LoopObserver
	Evaluate   func(watchdog.Input) []watchdog.Action
	Executor   LoopExecutor
	Clock      Clock
	Interval   time.Duration
	StallAfter time.Duration
	Checkpoint time.Duration
	Heartbeat  HeartbeatStore
	Events     EventStream
	Notify     Notifier
	Recorder   EventRecorder
	Manager    string
	Lock       LockRenewer
	// Architect watches the architect pane and feeds it events. It is called
	// after the executor stage and before the heartbeat, in EVERY watchdog mode
	// including dry-run (it informs, it does not act on agents). An error from
	// it becomes a warning and never fails the tick.
	Architect interface{ Tick(context.Context) error }
	// Refresh refreshes the manager and architect sessions at the context
	// gate. It is called right after the architect watcher, in EVERY watchdog
	// mode including dry-run. An error from it becomes a warning and never
	// fails the tick.
	Refresh interface{ Tick(context.Context) error }
	// Sweep discards scratch folders that finished tasks left behind. It is
	// called in every watchdog mode right after the apply trigger, with the
	// tick's now. An error from it becomes a warning and never fails the tick.
	Sweep interface {
		Tick(context.Context, time.Time) error
	}
	// Subscriptions compares the account subscriptions with the stored state
	// and sends the manager the changes. It is called in every watchdog mode
	// right after the sweep, with the tick's now. An error from it becomes a
	// warning and never fails the tick. Nil turns it off.
	Subscriptions interface {
		Tick(context.Context, time.Time) error
	}
	// Apply starts the apply of the oldest ready task. It is called in EVERY
	// watchdog mode, right after the refresh watcher (the trigger keeps its own
	// DryRun). An error from it becomes a warning and never fails the tick. Nil
	// turns it off.
	Apply ApplyTicker
	// SeatLive reports whether the manager or architect pane is live. It is
	// asked only when no run, no open task and no ready task keep the watchdog
	// busy, and only when IdleExit is set. Nil means no seat keeps the watchdog
	// alive.
	SeatLive SeatLiveness
	// IdleExit is how long the watchdog keeps running with no running run, no
	// open task, no ready task waiting for the apply trigger and no live
	// manager or architect pane; zero means it never exits for idleness (and
	// SeatLive is not asked).
	IdleExit time.Duration
	// Disk watches the free space of the worktrees dir and TMPDIR: one notice
	// and one escalate per low episode (see checkDisk). Limit zero turns it off.
	Disk DiskGuard
	// Settings keeps the disk episode in the ledger. Nil turns the disk rows off.
	Settings SettingStore
	// Warn receives one warning text when the loop first reports it: on the
	// tick it enters, and again on a tick after one that did not have it. It is
	// never called while mu is held. Nil discards the line.
	Warn func(string)

	mu          sync.Mutex
	checkpoints map[int64]*checkpointState
	subs        map[string]*subscription
	wake        chan struct{}
	resync      atomic.Bool
	lastRuns    []watchdog.Run
	warnings    []string
	tickWarns   map[string]bool
	prevWarns   map[string]bool
	started     time.Time
	idleSince   time.Time
	lastDone    atomic.Int64 // unix nanos of the last completed tick
	alerted     atomic.Bool
	gapPending  bool
	gapFor      time.Duration
}

// subscription is one live per-pane event subscription.
type subscription struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// init fills the defaults and the maps, so a Loop may be built by hand.
func (l *Loop) init() {
	if l.Clock == nil {
		l.Clock = SystemClock{}
	}
	if l.Evaluate == nil {
		l.Evaluate = watchdog.Evaluate
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.checkpoints == nil {
		l.checkpoints = map[int64]*checkpointState{}
	}
	if l.subs == nil {
		l.subs = map[string]*subscription{}
	}
	if l.wake == nil {
		l.wake = make(chan struct{}, 1)
	}
}

// interval returns the effective tick interval.
func (l *Loop) interval() time.Duration {
	if l.Interval > 0 {
		return l.Interval
	}
	return defaultInterval
}

// stallAfter returns the effective stall bound.
func (l *Loop) stallAfter() time.Duration {
	return stallAfterOr(l.StallAfter)
}

// Tick runs one full cycle: observe, checkpoint, evaluate, execute, and only
// then record the heartbeat. Any failure returns an error and leaves the
// heartbeat untouched, so a loop that keeps failing looks dead.
func (l *Loop) Tick(ctx context.Context) error {
	l.init()
	return l.tick(ctx)
}

// tick is the body of one cycle.
func (l *Loop) tick(ctx context.Context) error {
	l.startWarnings()
	if err := l.renewLock(); err != nil {
		return err
	}
	now := l.Clock.Now()
	res, err := l.Observer.Tick(ctx)
	if err != nil {
		return fmt.Errorf("observe: %w", err)
	}
	l.setWarnings(res.Warnings)
	l.setRuns(res.Runs)

	if l.gapPending {
		if err := l.writeGapRows(res.Runs); err != nil {
			return err
		}
		l.gapPending = false
	}

	cpActions, updates, err := l.checkpoint(now, res.Runs)
	if err != nil {
		return err
	}
	evalActions, err := l.evaluate(res.Input)
	if err != nil {
		return err
	}
	actions := append(cpActions, evalActions...)

	if l.Executor != nil {
		if err := l.Executor.Apply(ctx, actions); err != nil {
			return fmt.Errorf("execute: %w", err)
		}
	}
	// The dialog of the manager pane (D-98): answered only when it is safe, and
	// otherwise left to the user. An executor without the step skips it.
	if md, ok := l.Executor.(ManagerDialogApplier); ok && l.Executor != nil {
		if err := md.ApplyManagerDialog(ctx, now, res.ManagerDialog); err != nil {
			return fmt.Errorf("execute manager dialog: %w", err)
		}
	}
	// The odd mark (DEGEN1b1): one row per sighting of this tick, so the flow
	// guard can read it later. A failure is a warning, never a failed tick. An
	// executor without the step skips it. Known miss: a tick that fails before
	// this step writes no mark, and the detector has already reset that run's
	// memory, so the sighting is lost and the next one needs a fresh build-up;
	// a miss, not a false action.
	if oa, ok := l.Executor.(OddApplier); ok && l.Executor != nil && len(res.Odd) > 0 {
		if err := oa.ApplyOdd(ctx, res.Odd); err != nil {
			l.addWarning(fmt.Sprintf("odd mark: %v", err))
		}
	}
	// The disk rows inform the manager and escalate a long episode. A failure is
	// a warning: it never fails the tick, and the marks are retried next tick.
	if err := l.checkDisk(ctx, now, res.Runs); err != nil {
		l.addWarning(err.Error())
	}
	// Call the architect watcher after the executor and before the heartbeat.
	if l.Architect != nil {
		if err := l.Architect.Tick(ctx); err != nil {
			l.addWarning(fmt.Sprintf("architect watcher: %v", err))
		}
	}
	if l.Refresh != nil {
		if err := l.Refresh.Tick(ctx); err != nil {
			l.addWarning(fmt.Sprintf("refresh watcher: %v", err))
		}
	}
	// The apply trigger (D-564 A2) starts the apply of the oldest ready task
	// when no apply holds the lock and the main checkout is clean. A ready task
	// also keeps the watchdog from its idle exit, so the trigger outlives the
	// wait it serves. A failure is a warning: it never fails the tick.
	var ready bool
	if l.Apply != nil {
		waiting, err := l.Apply.Tick(ctx, now)
		ready = waiting
		if err != nil {
			l.addWarning(fmt.Sprintf("apply trigger: %v", err))
		}
	}
	if l.Sweep != nil {
		if err := l.Sweep.Tick(ctx, now); err != nil {
			l.addWarning(fmt.Sprintf("scratch sweep: %v", err))
		}
	}
	if l.Subscriptions != nil {
		if err := l.Subscriptions.Tick(ctx, now); err != nil {
			l.addWarning(fmt.Sprintf("subscription notice: %v", err))
		}
	}
	// Commit the checkpoint verdicts only after the executor succeeded, so a
	// failed tick keeps the pending escalation for the next tick.
	if err := l.commitCheckpoint(updates); err != nil {
		return err
	}
	if l.Heartbeat != nil {
		if err := l.Heartbeat.Set(now); err != nil {
			return fmt.Errorf("heartbeat: %w", err)
		}
	}
	if err := l.checkIdle(ctx, now, res, ready); err != nil {
		return err
	}
	l.syncSubscriptions(ctx, panesOf(res.Runs))
	return nil
}

// checkIdle tracks how long nothing has been watched and returns
// ErrWatchdogIdle once that is IdleExit. A running run, an open task, a ready
// task waiting for the apply trigger or a live manager or architect pane
// resets the clock; the seat pane is asked only when the run, the task and the
// ready checks leave the tick idle. IdleExit 0 never exits and never asks
// SeatLive. A zero now cannot date the start of an idle stretch, so it leaves
// the clock alone and the watchdog keeps running.
func (l *Loop) checkIdle(ctx context.Context, now time.Time, res TickResult, ready bool) error {
	if l.IdleExit <= 0 {
		return nil
	}
	busy := len(res.Runs) > 0 || res.OpenTasks > 0 || ready
	if !busy && l.SeatLive != nil {
		busy = l.SeatLive.SeatLive(ctx)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if busy {
		l.idleSince = time.Time{}
		return nil
	}
	if l.idleSince.IsZero() {
		l.idleSince = now
		return nil
	}
	if now.Sub(l.idleSince) >= l.IdleExit {
		return ErrWatchdogIdle
	}
	return nil
}

// renewLock extends the single-instance claim with this tick. A claim that is
// gone (another process owns it, or it expired) stops the loop: acting without
// the lock is what the lock exists to prevent.
func (l *Loop) renewLock() error {
	if l.Lock == nil {
		return nil
	}
	ok, err := l.Lock.Renew()
	if err != nil {
		return fmt.Errorf("renew watchdog lock: %w", err)
	}
	if !ok {
		return ErrLockLost
	}
	return nil
}

// evaluate runs the table and turns a panic into an error, so a broken rule
// cannot take the loop down or record a heartbeat.
func (l *Loop) evaluate(in watchdog.Input) (actions []watchdog.Action, err error) {
	defer func() {
		if r := recover(); r != nil {
			actions = nil
			err = fmt.Errorf("evaluator panicked: %v", r)
		}
	}()
	return l.Evaluate(in), nil
}

// panesOf returns the non-empty pane ids of the runs.
func panesOf(runs []watchdog.Run) []string {
	out := make([]string, 0, len(runs))
	for _, run := range runs {
		if run.Pane != "" {
			out = append(out, run.Pane)
		}
	}
	return out
}
