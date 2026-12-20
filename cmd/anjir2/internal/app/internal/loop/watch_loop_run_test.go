package loop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
)

// dynamicObserver returns whatever input the test set last.
type dynamicObserver struct {
	mu sync.Mutex
	in watchdog.Input
}

func (o *dynamicObserver) Tick(context.Context) (TickResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return TickResult{Input: o.in}, nil
}

func (o *dynamicObserver) setRuns(runs []watchdog.Run) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.in.Runs = runs
}

// blockObserver can be blocked and released by the test.
type blockObserver struct {
	mu      sync.Mutex
	block   bool
	release chan struct{}
	res     TickResult
	err     error
	calls   int
}

func (b *blockObserver) Tick(ctx context.Context) (TickResult, error) {
	b.mu.Lock()
	b.calls++
	block, release := b.block, b.release
	res, err := b.res, b.err
	b.mu.Unlock()
	if block {
		select {
		case <-ctx.Done():
			return TickResult{}, ctx.Err()
		case <-release:
		}
	}
	return res, err
}

func (b *blockObserver) setBlock(block bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.block = block
	if block {
		b.release = make(chan struct{})
	}
}

func (b *blockObserver) unblock() {
	b.mu.Lock()
	release := b.release
	b.block = false
	b.mu.Unlock()
	if release != nil {
		close(release)
	}
}

// loopRuns is a RunSource.
type loopRuns struct {
	mu    sync.Mutex
	infos []RunInfo
}

func (s *loopRuns) RunningRuns() ([]RunInfo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]RunInfo(nil), s.infos...), nil
}

// loopPanes is a PaneSource.
type loopPanes struct {
	states map[string]PaneState
	tails  map[string]string
}

func (s *loopPanes) State(_ context.Context, pane string) (PaneState, error) {
	return s.states[pane], nil
}

func (s *loopPanes) Tail(_ context.Context, pane string, _ int) (string, error) {
	return s.tails[pane], nil
}

// loopReports is a ReportSource.
type loopReports struct {
	mu    sync.Mutex
	filed map[string]bool
}

func (s *loopReports) Filed(task, role string, _ time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.filed[task+"\x00"+role]
}

// loopTaskCount is a TaskSource.
type loopTaskCount struct{ n int }

func (s *loopTaskCount) OpenTasks() (int, error) { return s.n, nil }

// ActiveTasks mirrors OpenTasks: the loop tests never arm the wake step.
func (s *loopTaskCount) ActiveTasks() (int, error) { return s.n, nil }

// Finished has no finished task: the loop tests do not test row (f).
func (s *loopTaskCount) Finished() (FinishedTasks, error) { return FinishedTasks{}, nil }

// NudgedAfter has no stored nudge.
func (s *loopTaskCount) NudgedAfter() (string, error) { return "", nil }

// loopManagerSource is a ManagerSource.
type loopManagerSource struct {
	configured bool
	state      PaneState
}

func (s *loopManagerSource) State(context.Context) (PaneState, bool, error) {
	return s.state, s.configured, nil
}

// Pane has no manager pane id: the loop tests do not read the manager screen.
func (s *loopManagerSource) Pane() (string, bool, error) { return "", false, nil }

// TestLoopReviewerEndToEnd proves a silent code-reviewer is judged end to end:
// a resume, then the next step the table gives with the counts read back from
// the rows the executor wrote, then an escalate, and no prompt ever goes to
// the writer.
func TestLoopReviewerEndToEnd(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	clock := &loopClock{now: now}
	rec := &loopRecorder{}
	runs := &loopRuns{infos: []RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "writer", Started: now.Add(-time.Hour)},
		{RunID: 2, Task: "T-1", Role: "code-reviewer", Pane: "rev", Started: now.Add(-time.Hour)},
	}}
	panes := &loopPanes{
		states: map[string]PaneState{
			"writer": {Exists: true, HasAgent: true, Status: "idle"},
			"rev":    {Exists: true, HasAgent: true, Status: "working"},
		},
		tails: map[string]string{"writer": "same", "rev": "same"},
	}
	reports := &loopReports{filed: map[string]bool{"T-1\x00": true}}
	obs := NewObserver(runs, panes, reports, &loopTaskCount{}, rec, &loopManagerSource{}, clock, 10*time.Minute).WithRoles("code-writer", "code-reviewer")
	withRoster := observerFunc(func(ctx context.Context) (TickResult, error) {
		res, err := obs.Tick(ctx)
		if err != nil {
			return res, err
		}
		res.Input.RosterLeft = func(string) bool { return true }
		return res, nil
	})

	prompter := &fakePrompter{}
	sender := &fakeSender{}
	notifier := &fakeNotifier{}
	exec := &Executor{Prompter: prompter, Sender: sender, Notify: notifier, Recorder: rec, Manager: "mgr"}
	l := &Loop{
		Observer:   withRoster,
		Executor:   exec,
		Clock:      clock,
		StallAfter: 10 * time.Minute,
		Checkpoint: time.Hour,
		Heartbeat:  &loopHeartbeat{},
		Recorder:   rec,
	}

	// The first tick is only the first sighting, which starts the reviewer's
	// silence clock; a full StallAfter of observed silence is needed for the
	// resume. Then the counted steps follow: switch-model, then escalate.
	for i := 0; i <= 3; i++ {
		clock.set(now.Add(time.Duration(i) * 10 * time.Minute))
		if err := l.Tick(context.Background()); err != nil {
			t.Fatalf("tick %d: %v", i+1, err)
		}
	}

	if len(prompter.prompts) != 1 {
		t.Fatalf("prompts = %+v, want exactly one resume", prompter.prompts)
	}
	if got := prompter.prompts[0].pane; got != "rev" {
		t.Errorf("prompt pane = %q, want rev", got)
	}
	for _, p := range prompter.prompts {
		if p.pane == "writer" {
			t.Errorf("prompt went to the writer pane: %+v", p)
		}
	}
	if !rec.hasLine("resume rev") {
		t.Errorf("rows = %v, want a resume rev row", rec.lines())
	}
	if !rec.hasLine("switch-model rev") {
		t.Errorf("rows = %v, want a switch-model rev row", rec.lines())
	}
	if !rec.hasLine("T-1 rev:") {
		t.Errorf("rows = %v, want an escalate row for the reviewer", rec.lines())
	}
	// switch-model and escalate each notify the manager once.
	if len(notifier.notifies) != 2 {
		t.Fatalf("notifies = %+v, want 2", notifier.notifies)
	}
	for _, n := range notifier.notifies {
		if n.pane != "mgr" {
			t.Errorf("notify pane = %q, want mgr", n.pane)
		}
	}
}

// TestLoopEventCoalescing proves 100 events cause at most one extra tick.
func TestLoopEventCoalescing(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	in := watchdog.Input{
		Now:  now,
		Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
	}
	// A tick that takes a moment lets the pump read the whole burst while the
	// loop is busy, so coalescing is what keeps the tick count at two.
	var calls atomic.Int32
	obs := observerFunc(func(context.Context) (TickResult, error) {
		calls.Add(1)
		time.Sleep(10 * time.Millisecond)
		return TickResult{Input: in}, nil
	})
	stream := newLoopEventStream()
	stream.prefill = 100
	l := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Interval: time.Hour,
		Events:   stream,
		Recorder: &loopRecorder{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "one extra tick", func() bool { return calls.Load() >= 2 })
	time.Sleep(100 * time.Millisecond)
	if got := calls.Load(); got != 2 {
		t.Errorf("observer calls = %d, want 2 (one initial and one for 100 events)", got)
	}
}

// TestLoopSubscriptionsFollowLivePanes proves a pane that appears gets a
// subscription, a pane that disappears loses one, and stream.resumed re-syncs.
func TestLoopSubscriptionsFollowLivePanes(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	obs := &dynamicObserver{in: watchdog.Input{
		Now:  now,
		Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
	}}
	stream := newLoopEventStream()
	l := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Interval: 10 * time.Millisecond,
		Events:   stream,
		Recorder: &loopRecorder{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "p1 subscription", func() bool { return stream.openFor("p1") == 1 })

	obs.setRuns([]watchdog.Run{
		{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"},
		{RunID: 2, Task: "T-2", Pane: "p2", Status: "working"},
	})
	waitFor(t, "p2 subscription", func() bool { return stream.openFor("p2") == 1 })

	obs.setRuns([]watchdog.Run{{RunID: 2, Task: "T-2", Pane: "p2", Status: "working"}})
	waitFor(t, "p1 cancellation", func() bool {
		return stream.openFor("p1") == 0 && stream.closedFor("p1") >= 1
	})

	opens := stream.totalFor("p2")
	closes := stream.closedFor("p2")
	stream.emit("p2", herdr.Event{Kind: herdr.EventStreamResumed})
	waitFor(t, "resume re-sync", func() bool {
		return stream.totalFor("p2") > opens && stream.closedFor("p2") > closes
	})
}

// TestLoopSubscribeErrorRetried proves a failed subscribe is a warning and is
// retried at the next tick instead of stopping the loop.
func TestLoopSubscribeErrorRetried(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	obs := &dynamicObserver{in: watchdog.Input{
		Now:  now,
		Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
	}}
	stream := newLoopEventStream()
	stream.errs["p1"] = errors.New("boom")
	stream.errLeft["p1"] = 1
	l := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Interval: 200 * time.Millisecond,
		Events:   stream,
		Recorder: &loopRecorder{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "subscribe warning", func() bool {
		return strings.Contains(strings.Join(l.Warnings(), "\n"), "subscribe p1")
	})
	waitFor(t, "retried subscription", func() bool { return stream.openFor("p1") == 1 })
}

// TestLoopGapNoticeAtStart proves a stale heartbeat makes the loop tell the
// manager once and write a gap row for every running task.
func TestLoopGapNoticeAtStart(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	hb := &loopHeartbeat{value: now.Add(-time.Hour), set: true}
	rec := &loopRecorder{}
	notifier := &safeNotifier{}
	obs := newLoopObserver(watchdog.Input{
		Now: now,
		Runs: []watchdog.Run{
			{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"},
			{RunID: 2, Task: "T-2", Pane: "p2", Status: "working"},
		},
	})
	l := &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Clock:      &loopClock{now: now},
		Interval:   time.Hour,
		StallAfter: 10 * time.Minute,
		Heartbeat:  hb,
		Notify:     notifier,
		Manager:    "mgr",
		Recorder:   rec,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "gap notice", func() bool { return notifier.count() == 1 })
	if lines := notifier.lines(); !strings.Contains(lines[0], "was not running for 1h0m0s; runs were not watched") {
		t.Errorf("notify = %q, want the gap notice", lines[0])
	}
	waitFor(t, "gap rows", func() bool {
		return rec.hasLine("gap 1h0m0s")
	})
	count := 0
	for _, line := range rec.lines() {
		if line == "gap 1h0m0s" {
			count++
		}
	}
	if count != 2 {
		t.Errorf("gap rows = %d, want one per running task (2): %v", count, rec.lines())
	}
}

// TestLoopNoGapNoticeAfterACleanStop is the other half of the gap notice: a
// clean stop deletes the heartbeat, so the next watchdog finds none and says
// nothing. Only a crash (a heartbeat left behind) produces the gap notice and
// the per-task gap rows.
func TestLoopNoGapNoticeAfterACleanStop(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	hb := &loopHeartbeat{} // no heartbeat: the previous watchdog stopped cleanly
	rec := &loopRecorder{}
	notifier := &safeNotifier{}
	obs := newLoopObserver(watchdog.Input{
		Now:  now,
		Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
	})
	l := &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Clock:      &loopClock{now: now},
		Interval:   time.Hour,
		StallAfter: 10 * time.Minute,
		Heartbeat:  hb,
		Notify:     notifier,
		Manager:    "mgr",
		Recorder:   rec,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	// The first tick's heartbeat proves the loop ran its start path.
	waitFor(t, "first heartbeat", func() bool { return hb.count() == 1 })
	if n := notifier.count(); n != 0 {
		t.Fatalf("notify count = %d (%v), want no gap notice after a clean stop", n, notifier.lines())
	}
	for _, line := range rec.lines() {
		if strings.HasPrefix(line, "gap ") {
			t.Errorf("gap row %q after a clean stop, want none", line)
		}
	}
}

// TestLoopMonitorStuck proves a watchdog that has completed no tick for
// StallAfter tells the manager once, escalates each running task, and reports
// again only after a tick completes.
func TestLoopMonitorStuck(t *testing.T) {
	rec := &loopRecorder{}
	notifier := &safeNotifier{}
	obs := &blockObserver{res: TickResult{Input: watchdog.Input{
		Now:  time.Now(),
		Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
	}}}
	hb := &loopHeartbeat{}
	l := &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Interval:   10 * time.Millisecond,
		StallAfter: 50 * time.Millisecond,
		Heartbeat:  hb,
		Notify:     notifier,
		Manager:    "mgr",
		Recorder:   rec,
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "first completed tick", func() bool { return !l.lastCompleted().IsZero() })
	obs.setBlock(true)
	waitFor(t, "stuck notice", func() bool { return notifier.count() == 1 })
	if lines := notifier.lines(); !strings.Contains(lines[0], "the watchdog is not processing (no completed tick for ") {
		t.Errorf("notify = %q, want the stuck notice", lines[0])
	}
	waitFor(t, "stuck escalate row", func() bool { return rec.hasLine("T-1 p1: watchdog not processing") })

	time.Sleep(120 * time.Millisecond)
	if got := notifier.count(); got != 1 {
		t.Errorf("notifies while still stuck = %d, want 1", got)
	}

	prev := l.lastCompleted()
	obs.unblock()
	waitFor(t, "tick after release", func() bool { return l.lastCompleted().After(prev) })

	obs.setBlock(true)
	waitFor(t, "second stuck notice", func() bool { return notifier.count() == 2 })
}

// TestLoopMonitorPersistentErrors proves a loop whose every tick fails reports
// itself as not processing.
func TestLoopMonitorPersistentErrors(t *testing.T) {
	notifier := &safeNotifier{}
	obs := observerFunc(func(context.Context) (TickResult, error) {
		return TickResult{}, errors.New("source down")
	})
	l := &Loop{
		Observer:   obs,
		Evaluate:   func(watchdog.Input) []watchdog.Action { return nil },
		Interval:   10 * time.Millisecond,
		StallAfter: 50 * time.Millisecond,
		Heartbeat:  &loopHeartbeat{},
		Notify:     notifier,
		Manager:    "mgr",
		Recorder:   &loopRecorder{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()
	defer func() { cancel(); <-done }()

	waitFor(t, "not processing notice", func() bool { return notifier.count() == 1 })
	if !l.lastCompleted().IsZero() {
		t.Error("a failing tick was counted as completed")
	}
	if lines := notifier.lines(); !strings.Contains(lines[0], "the watchdog is not processing") {
		t.Errorf("notify = %q, want the not-processing notice", lines[0])
	}
}

// TestLoopShutdown proves ctx cancel stops Run promptly with ctx.Err, cancels
// the subscriptions, and leaves no pump behind.
func TestLoopShutdown(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	var calls atomic.Int32
	obs := observerFunc(func(ctx context.Context) (TickResult, error) {
		if calls.Add(1) >= 2 {
			<-ctx.Done()
			return TickResult{}, ctx.Err()
		}
		return TickResult{Input: watchdog.Input{
			Now:  now,
			Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working"}},
		}}, nil
	})
	stream := newLoopEventStream()
	l := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Clock:    &loopClock{now: now},
		Interval: 10 * time.Millisecond,
		Events:   stream,
		Recorder: &loopRecorder{},
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- l.Run(ctx) }()

	waitFor(t, "p1 subscription", func() bool { return stream.openFor("p1") == 1 })
	waitFor(t, "blocked tick", func() bool { return calls.Load() >= 2 })

	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("Run = %v, want context.Canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return after cancel")
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("Run took %v to stop, want under a second", elapsed)
	}
	waitFor(t, "p1 cancellation", func() bool { return stream.openFor("p1") == 0 })
	l.mu.Lock()
	left := len(l.subs)
	l.mu.Unlock()
	if left != 0 {
		t.Errorf("subscriptions left after Run = %d, want 0", left)
	}
}
