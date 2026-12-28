package loop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// Run ticks every Interval and also immediately when an event arrives, keeps
// the per-pane subscriptions in step with the live panes, and returns
// ctx.Err() when ctx is done.
func (l *Loop) Run(ctx context.Context) error {
	l.init()
	l.started = l.Clock.Now()
	l.gapNotice(ctx)

	monitorDone := make(chan struct{})
	monitorCtx, stopMonitor := context.WithCancel(ctx)
	go func() {
		defer close(monitorDone)
		l.monitor(monitorCtx)
	}()

	ticker := time.NewTicker(l.interval())
	defer ticker.Stop()

	if err := l.tickOnce(ctx); err != nil {
		return l.stop(monitorDone, stopMonitor, err)
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
			if err := l.tickOnce(ctx); err != nil {
				return l.stop(monitorDone, stopMonitor, err)
			}
		case <-l.wake:
			if l.resync.Swap(false) {
				l.closeSubs()
			}
			if err := l.tickOnce(ctx); err != nil {
				return l.stop(monitorDone, stopMonitor, err)
			}
		}
	}

	return l.stop(monitorDone, stopMonitor, ctx.Err())
}

// stop shuts the monitor and the subscriptions down and returns err, so every
// exit path of Run leaves no goroutine running.
func (l *Loop) stop(monitorDone chan struct{}, stopMonitor context.CancelFunc, err error) error {
	stopMonitor()
	<-monitorDone
	l.closeSubs()
	return err
}

// tickOnce runs one tick and records its completion, which clears the stuck
// alert so a later stall is reported again.
// tickOnce returns a fatal error (a lost lock) and records every other failure
// as a warning, so one bad source does not stop the watchdog.
func (l *Loop) tickOnce(ctx context.Context) error {
	if err := l.tick(ctx); err != nil {
		if errors.Is(err, ErrLockLost) || errors.Is(err, ErrWatchdogIdle) {
			return err
		}
		l.addWarning(err.Error())
		return nil
	}
	l.lastDone.Store(l.Clock.Now().UnixNano())
	l.alerted.Store(false)
	return nil
}

// monitor checks that a tick completed within the last StallAfter and, when
// none did, tells the manager once and escalates every running task.
func (l *Loop) monitor(ctx context.Context) {
	ticker := time.NewTicker(l.interval())
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.checkStuck(ctx)
		}
	}
}

// checkStuck reports a watchdog that is alive but has not completed a tick for
// longer than StallAfter. It reports once and stays quiet until a tick
// completes.
func (l *Loop) checkStuck(ctx context.Context) {
	last := l.lastCompleted()
	if last.IsZero() {
		last = l.started
	}
	if last.IsZero() {
		return
	}
	d := l.Clock.Now().Sub(last)
	if d <= l.stallAfter() {
		return
	}
	if l.alerted.Swap(true) {
		return
	}
	if l.Notify != nil && l.Manager != "" {
		_ = l.Notify.Notify(ctx, l.Manager, fmt.Sprintf("anjir2: the watchdog is not processing (no completed tick for %s)", formatDuration(d)))
	}
	for _, run := range l.runs() {
		_ = l.record(run.Task, "escalate", fmt.Sprintf("%s %s: watchdog not processing (no completed tick for %s)", run.Task, run.Pane, formatDuration(d)))
	}
}

// gapNotice reads the heartbeat at the start of Run and, when the previous
// watchdog died, tells the manager once. The per-task gap rows are written on
// the first tick, which is the first time the running tasks are known.
func (l *Loop) gapNotice(ctx context.Context) {
	if l.Heartbeat == nil {
		return
	}
	last, ok, err := l.Heartbeat.Get()
	if err != nil {
		l.addWarning(fmt.Sprintf("heartbeat: %v", err))
		return
	}
	if !ok {
		return
	}
	now := l.Clock.Now()
	if !HeartbeatStale(now, last, l.StallAfter) {
		return
	}
	l.gapPending = true
	l.gapFor = now.Sub(last)
	if l.Notify != nil && l.Manager != "" {
		if err := l.Notify.Notify(ctx, l.Manager, fmt.Sprintf("anjir2: the watchdog was not running for %s; runs were not watched", formatDuration(l.gapFor))); err != nil {
			l.addWarning(fmt.Sprintf("gap notice: %v", err))
		}
	}
}

// writeGapRows writes one gap row for every running task.
func (l *Loop) writeGapRows(runs []watchdog.Run) error {
	line := "gap " + formatDuration(l.gapFor)
	for _, run := range runs {
		if err := l.record(run.Task, "watchdog", line); err != nil {
			return err
		}
	}
	return nil
}

// syncSubscriptions opens a subscription for each new live pane and cancels
// the subscription of a pane that is no longer live. A failed subscribe is a
// warning; the next tick tries it again.
func (l *Loop) syncSubscriptions(ctx context.Context, panes []string) {
	if l.Events == nil {
		return
	}
	live := make(map[string]bool, len(panes))
	for _, pane := range panes {
		if pane == "" {
			continue
		}
		live[pane] = true
		l.mu.Lock()
		_, ok := l.subs[pane]
		l.mu.Unlock()
		if ok {
			continue
		}
		l.subscribe(ctx, pane)
	}
	l.mu.Lock()
	stale := make([]*subscription, 0, len(l.subs))
	for pane, s := range l.subs {
		if live[pane] {
			continue
		}
		delete(l.subs, pane)
		stale = append(stale, s)
	}
	l.mu.Unlock()
	for _, s := range stale {
		s.cancel()
		<-s.done
	}
}

// subscribe opens one pane's event subscription on its own cancelable context.
func (l *Loop) subscribe(ctx context.Context, pane string) {
	subCtx, cancel := context.WithCancel(ctx)
	ch, err := l.Events.Subscribe(subCtx, paneStatusKind+":"+pane)
	if err != nil {
		cancel()
		l.addWarning(fmt.Sprintf("subscribe %s: %v", pane, err))
		return
	}
	s := &subscription{cancel: cancel, done: make(chan struct{})}
	l.mu.Lock()
	l.subs[pane] = s
	l.mu.Unlock()
	go l.pump(subCtx, ch, s.done)
}

// pump forwards one subscription's events to the loop as a wake signal,
// coalescing a burst of events into one signal.
func (l *Loop) pump(ctx context.Context, ch <-chan herdr.Event, done chan struct{}) {
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			resumed := ev.Kind == herdr.EventStreamResumed
		drain:
			for {
				select {
				case ev2, ok := <-ch:
					if !ok {
						return
					}
					if ev2.Kind == herdr.EventStreamResumed {
						resumed = true
					}
				default:
					break drain
				}
			}
			if resumed {
				l.resync.Store(true)
			}
			l.signal()
		}
	}
}

// signal wakes the loop without ever blocking the pump.
func (l *Loop) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// closeSubs cancels every subscription and waits for its pump to exit, so no
// goroutine is leaked and no closed channel is read after Run returns.
func (l *Loop) closeSubs() {
	l.mu.Lock()
	subs := l.subs
	l.subs = map[string]*subscription{}
	l.mu.Unlock()
	for _, s := range subs {
		s.cancel()
		<-s.done
	}
}

// lastCompleted returns the time of the last completed tick, or the zero time.
func (l *Loop) lastCompleted() time.Time {
	n := l.lastDone.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}

// setRuns remembers the runs of the last tick for the stuck monitor.
func (l *Loop) setRuns(runs []watchdog.Run) {
	l.mu.Lock()
	l.lastRuns = append([]watchdog.Run(nil), runs...)
	l.mu.Unlock()
}

// runs returns a copy of the runs of the last tick.
func (l *Loop) runs() []watchdog.Run {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]watchdog.Run(nil), l.lastRuns...)
}

// startWarnings starts a new tick's warning set, so warnings added since the
// previous start count as the ended tick's.
func (l *Loop) startWarnings() {
	l.mu.Lock()
	l.prevWarns = l.tickWarns
	l.tickWarns = map[string]bool{}
	l.mu.Unlock()
}

// noteWarningLocked records s in the tick's warning set and reports whether it
// is new: not yet in this tick and absent from the previous tick. The caller
// holds l.mu.
func (l *Loop) noteWarningLocked(s string) bool {
	if l.tickWarns == nil {
		l.tickWarns = map[string]bool{}
	}
	if l.tickWarns[s] {
		return false
	}
	l.tickWarns[s] = true
	return !l.prevWarns[s]
}

// setWarnings replaces the warnings of the last tick.
func (l *Loop) setWarnings(w []string) {
	l.mu.Lock()
	l.warnings = append([]string(nil), w...)
	var emit []string
	for _, s := range w {
		if l.noteWarningLocked(s) {
			emit = append(emit, s)
		}
	}
	warn := l.Warn
	l.mu.Unlock()
	if warn != nil {
		for _, s := range emit {
			warn(s)
		}
	}
}

// addWarning appends one warning to the last tick's warnings.
func (l *Loop) addWarning(s string) {
	l.mu.Lock()
	l.warnings = append(l.warnings, s)
	emit := l.noteWarningLocked(s)
	warn := l.Warn
	l.mu.Unlock()
	if emit && warn != nil {
		warn(s)
	}
}

// Warnings returns the warnings of the last tick.
func (l *Loop) Warnings() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.warnings...)
}
