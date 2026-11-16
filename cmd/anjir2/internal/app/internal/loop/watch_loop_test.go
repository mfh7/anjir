package loop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// --- shared fakes -----------------------------------------------------------

// loopClock is a Clock the test moves by hand.
type loopClock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *loopClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *loopClock) set(t time.Time) {
	c.mu.Lock()
	c.now = t
	c.mu.Unlock()
}

// loopRow is one ledger row written through loopRecorder.
type loopRow struct {
	task string
	kind string
	line string
}

// loopRecorder is an in-memory EventRecorder and EventSource. It can also
// record the order of writes for the tick-order test.
type loopRecorder struct {
	mu    sync.Mutex
	rows  []loopRow
	order *[]string
}

func (r *loopRecorder) AddEvent(task, kind, line string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.order != nil {
		*r.order = append(*r.order, "row")
	}
	r.rows = append(r.rows, loopRow{task, kind, line})
	return nil
}

func (r *loopRecorder) LastEvent(task, kind string) (string, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := len(r.rows) - 1; i >= 0; i-- {
		if r.rows[i].task == task && r.rows[i].kind == kind {
			return r.rows[i].line, true, nil
		}
	}
	return "", false, nil
}

func (r *loopRecorder) EventLines(kind, prefix string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, row := range r.rows {
		if row.kind == kind && strings.HasPrefix(row.line, prefix) {
			out = append(out, row.line)
		}
	}
	return out, nil
}

// Events lists the rows of one task in write order, so the executor's
// escalate dedupe works against the fake too.
func (r *loopRecorder) Events(task string) ([]ledger.Event, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []ledger.Event
	for i, row := range r.rows {
		if row.task == task {
			out = append(out, ledger.Event{ID: int64(i + 1), Task: row.task, Kind: row.kind, Line: row.line})
		}
	}
	return out, nil
}

func (r *loopRecorder) WatchdogEvents(task string) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, row := range r.rows {
		if row.task == task && row.kind == "watchdog" {
			out = append(out, row.line)
		}
	}
	return out, nil
}

// LastWatchdogAction dates the newest recorded row of the prefix for the pane.
// The loop recorder keeps no row times, so it reports none: a loop test that
// wants a nudge time uses its own source.
func (r *loopRecorder) LastWatchdogAction(string, string, string) (time.Time, bool, error) {
	return time.Time{}, false, nil
}

func (r *loopRecorder) ManagerEventsSince(time.Time) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []string
	for _, row := range r.rows {
		if strings.HasPrefix(row.line, watchdog.EventManagerNudge) {
			out = append(out, row.line)
		}
	}
	return out, nil
}

// lines returns every row line, oldest first.
func (r *loopRecorder) lines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.rows))
	for _, row := range r.rows {
		out = append(out, row.line)
	}
	return out
}

// hasLine reports whether a row line starts with prefix.
func (r *loopRecorder) hasLine(prefix string) bool {
	for _, line := range r.lines() {
		if strings.HasPrefix(line, prefix) {
			return true
		}
	}
	return false
}

// loopHeartbeat is an in-memory HeartbeatStore.
type loopHeartbeat struct {
	mu     sync.Mutex
	value  time.Time
	set    bool
	sets   []time.Time
	getErr error
	setErr error
	order  *[]string
}

func (h *loopHeartbeat) Set(t time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.order != nil {
		*h.order = append(*h.order, "heartbeat")
	}
	if h.setErr != nil {
		return h.setErr
	}
	h.value = t
	h.set = true
	h.sets = append(h.sets, t)
	return nil
}

func (h *loopHeartbeat) Get() (time.Time, bool, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.value, h.set, h.getErr
}

func (h *loopHeartbeat) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.sets)
}

// observerFunc adapts a function to LoopObserver.
type observerFunc func(context.Context) (TickResult, error)

func (f observerFunc) Tick(ctx context.Context) (TickResult, error) { return f(ctx) }

// loopObserver is a scripted LoopObserver. The last step repeats.
type loopObserver struct {
	mu    sync.Mutex
	steps []observerFunc
	calls int
}

func newLoopObserver(in watchdog.Input) *loopObserver {
	return &loopObserver{steps: []observerFunc{func(context.Context) (TickResult, error) {
		return TickResult{Input: in}, nil
	}}}
}

func (o *loopObserver) Tick(ctx context.Context) (TickResult, error) {
	o.mu.Lock()
	i := o.calls
	o.calls++
	steps := o.steps
	o.mu.Unlock()
	if len(steps) == 0 {
		return TickResult{}, nil
	}
	if i >= len(steps) {
		i = len(steps) - 1
	}
	return steps[i](ctx)
}

func (o *loopObserver) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.calls
}

// loopExecutor records the actions of each tick.
type loopExecutor struct {
	mu      sync.Mutex
	actions []watchdog.Action
	err     error
	order   *[]string
}

func (e *loopExecutor) Apply(_ context.Context, actions []watchdog.Action) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.order != nil {
		*e.order = append(*e.order, "apply")
	}
	e.actions = append(e.actions, actions...)
	return e.err
}

func (e *loopExecutor) all() []watchdog.Action {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]watchdog.Action(nil), e.actions...)
}

// safeNotifier is a Notifier safe for the monitor goroutine.
type safeNotifier struct {
	mu       sync.Mutex
	notifies []notifyCall
}

func (n *safeNotifier) Notify(_ context.Context, pane, text string) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.notifies = append(n.notifies, notifyCall{pane, text})
	return nil
}

func (n *safeNotifier) count() int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.notifies)
}

func (n *safeNotifier) lines() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]string, 0, len(n.notifies))
	for _, c := range n.notifies {
		out = append(out, c.text)
	}
	return out
}

// loopEventStream is a fake herdr event stream that counts open and closed
// subscriptions per pane. prefill pre-loads that many events on every
// subscribe, so a burst is already waiting when the pump starts.
type loopEventStream struct {
	mu      sync.Mutex
	chans   map[string]chan herdr.Event
	opens   map[string]int
	totals  map[string]int
	closes  map[string]int
	errs    map[string]error
	errLeft map[string]int
	prefill int
}

func newLoopEventStream() *loopEventStream {
	return &loopEventStream{
		chans:   map[string]chan herdr.Event{},
		opens:   map[string]int{},
		totals:  map[string]int{},
		closes:  map[string]int{},
		errs:    map[string]error{},
		errLeft: map[string]int{},
	}
}

func (s *loopEventStream) Subscribe(ctx context.Context, kinds ...string) (<-chan herdr.Event, error) {
	pane := strings.TrimPrefix(kinds[0], paneStatusKind+":")
	s.mu.Lock()
	if s.errLeft[pane] > 0 {
		s.errLeft[pane]--
		err := s.errs[pane]
		s.mu.Unlock()
		return nil, err
	}
	ch := make(chan herdr.Event, 512)
	for i := 0; i < s.prefill; i++ {
		ch <- herdr.Event{Kind: herdr.EventAgentStatusChanged, PaneID: pane}
	}
	s.chans[pane] = ch
	s.opens[pane]++
	s.totals[pane]++
	s.mu.Unlock()
	go func() {
		<-ctx.Done()
		s.mu.Lock()
		s.opens[pane]--
		s.closes[pane]++
		if s.chans[pane] == ch {
			delete(s.chans, pane)
		}
		s.mu.Unlock()
		close(ch)
	}()
	return ch, nil
}

func (s *loopEventStream) emit(pane string, ev herdr.Event) {
	s.mu.Lock()
	ch := s.chans[pane]
	s.mu.Unlock()
	if ch == nil {
		return
	}
	ch <- ev
}

func (s *loopEventStream) openFor(pane string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opens[pane]
}

func (s *loopEventStream) totalFor(pane string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.totals[pane]
}

func (s *loopEventStream) closedFor(pane string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closes[pane]
}

// waitFor polls cond until it is true or the deadline passes.
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// --- tick order and heartbeat ----------------------------------------------

// TestLoopTickOrderAndHeartbeat proves the cycle is observe, checkpoint,
// evaluate, execute, heartbeat, and that the heartbeat stamp is the clock's
// Now.
func TestLoopTickOrderAndHeartbeat(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	var order []string
	clock := &loopClock{now: now}
	rec := &loopRecorder{order: &order}
	hb := &loopHeartbeat{order: &order}
	prog := func(ctx context.Context) (TickResult, error) {
		order = append(order, "observe")
		return TickResult{Input: watchdog.Input{
			Now:        now,
			Runs:       []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working", LastOutput: now.Add(-time.Minute)}},
			StallAfter: 10 * time.Minute,
		}}, nil
	}
	l := &Loop{
		Observer:   observerFunc(prog),
		Evaluate:   func(watchdog.Input) []watchdog.Action { order = append(order, "evaluate"); return nil },
		Executor:   &loopExecutor{order: &order},
		Clock:      clock,
		Checkpoint: time.Hour,
		Heartbeat:  hb,
		Recorder:   rec,
	}
	// First tick seeds the checkpoint and records everything.
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if got := hb.count(); got != 1 {
		t.Fatalf("heartbeat sets = %d, want 1", got)
	}
	if got := hb.sets[0]; !got.Equal(now) {
		t.Errorf("heartbeat = %v, want %v", got, now)
	}
	want := []string{"observe", "evaluate", "apply", "heartbeat"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", order, want)
	}

	// A second tick one checkpoint later inserts the checkpoint row between
	// observe and evaluate.
	order = nil
	clock.set(now.Add(time.Hour + time.Minute))
	prog2 := func(ctx context.Context) (TickResult, error) {
		order = append(order, "observe")
		return TickResult{Input: watchdog.Input{
			Now:        now.Add(time.Hour + time.Minute),
			Runs:       []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working", LastOutput: now}},
			StallAfter: 10 * time.Minute,
		}}, nil
	}
	l.Observer = observerFunc(prog2)
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick: %v", err)
	}
	want = []string{"observe", "evaluate", "apply", "row", "heartbeat"}
	if strings.Join(order, ",") != strings.Join(want, ",") {
		t.Errorf("order = %v, want %v", order, want)
	}
	if !rec.hasLine("checkpoint p1: progressed") {
		t.Errorf("rows = %v, want a progressed row", rec.lines())
	}
}

// TestLoopNoHeartbeatOnFailure proves an observer error, an executor error and
// an evaluator panic each return an error and leave the heartbeat unset.
func TestLoopNoHeartbeatOnFailure(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	in := watchdog.Input{Now: now, Runs: []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1"}}}
	tests := []struct {
		name      string
		observer  LoopObserver
		evaluate  func(watchdog.Input) []watchdog.Action
		executor  LoopExecutor
		wantInErr string
	}{
		{
			name: "observer error",
			observer: observerFunc(func(context.Context) (TickResult, error) {
				return TickResult{}, errors.New("source down")
			}),
			wantInErr: "source down",
		},
		{
			name:      "executor error",
			observer:  newLoopObserver(in),
			executor:  &loopExecutor{err: errors.New("prompt failed")},
			wantInErr: "prompt failed",
		},
		{
			name:      "evaluator panic",
			observer:  newLoopObserver(in),
			evaluate:  func(watchdog.Input) []watchdog.Action { panic("boom") },
			wantInErr: "panicked",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hb := &loopHeartbeat{}
			l := &Loop{
				Observer:  tt.observer,
				Evaluate:  tt.evaluate,
				Executor:  tt.executor,
				Clock:     &loopClock{now: now},
				Heartbeat: hb,
				Recorder:  &loopRecorder{},
			}
			if tt.evaluate == nil {
				l.Evaluate = func(watchdog.Input) []watchdog.Action { return nil }
			}
			err := l.Tick(context.Background())
			if err == nil {
				t.Fatal("Tick = nil, want an error")
			}
			if !strings.Contains(err.Error(), tt.wantInErr) {
				t.Errorf("Tick = %v, want it to contain %q", err, tt.wantInErr)
			}
			if got := hb.count(); got != 0 {
				t.Errorf("heartbeat sets = %d, want 0", got)
			}
		})
	}
}

// TestLoopHeartbeatStoreError proves a heartbeat write failure fails the tick
// and is not retried as a success.
func TestLoopHeartbeatStoreError(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	hb := &loopHeartbeat{setErr: errors.New("ledger down")}
	l := &Loop{
		Observer:  newLoopObserver(watchdog.Input{Now: now}),
		Evaluate:  func(watchdog.Input) []watchdog.Action { return nil },
		Clock:     &loopClock{now: now},
		Heartbeat: hb,
	}
	if err := l.Tick(context.Background()); err == nil {
		t.Fatal("Tick = nil, want the heartbeat error")
	}
	if got := hb.count(); got != 0 {
		t.Errorf("heartbeat sets = %d, want 0", got)
	}
}

// TestLoopCheckpointEscalateReachesExecutor proves the checkpoint escalate is
// part of the tick's actions and its row is written.
func TestLoopCheckpointEscalateReachesExecutor(t *testing.T) {
	now := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	clock := &loopClock{now: now}
	rec := &loopRecorder{}
	exec := &loopExecutor{}
	in := watchdog.Input{
		Now:        now,
		StallAfter: 10 * time.Minute,
		Runs:       []watchdog.Run{{RunID: 1, Task: "T-1", Pane: "p1", Status: "working", LastOutput: now.Add(-time.Hour)}},
	}
	obs := newLoopObserver(in)
	l := &Loop{Observer: obs, Evaluate: func(watchdog.Input) []watchdog.Action { return nil }, Executor: exec, Clock: clock, Checkpoint: 30 * time.Minute, Recorder: rec}
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(exec.all()) != 0 {
		t.Fatalf("actions on first sight = %+v, want none", exec.all())
	}

	clock.set(now.Add(31 * time.Minute))
	if err := l.Tick(context.Background()); err != nil {
		t.Fatalf("second Tick: %v", err)
	}
	got := exec.all()
	if len(got) != 1 || got[0].Kind != "escalate" || got[0].Reason != "no progress for 30 minutes (checkpoint)" {
		t.Fatalf("actions = %+v, want the checkpoint escalate", got)
	}
	if !rec.hasLine("checkpoint p1: no progress for ") {
		t.Errorf("rows = %v, want a no-progress row", rec.lines())
	}
}

// orderTicker is a fake architect or refresh stage: it records its name in
// order, and returns err.
type orderTicker struct {
	name  string
	order *[]string
	err   error
}

func (f *orderTicker) Tick(context.Context) error {
	*f.order = append(*f.order, f.name)
	return f.err
}

// TestLoopRefreshAfterArchitectAsWarning proves the refresh stage runs right
// after the architect watcher, with and without an executor (the watchdog's
// modes differ only there), and that its error becomes a warning and never
// fails the tick.
func TestLoopRefreshAfterArchitectAsWarning(t *testing.T) {
	now := time.Date(2026, 11, 12, 12, 0, 0, 0, time.UTC)
	for _, withExecutor := range []bool{true, false} {
		name := "without executor"
		if withExecutor {
			name = "with executor"
		}
		t.Run(name, func(t *testing.T) {
			var order []string
			l := &Loop{
				Observer: observerFunc(func(context.Context) (TickResult, error) {
					return TickResult{Input: watchdog.Input{Now: now}}, nil
				}),
				Evaluate:  func(watchdog.Input) []watchdog.Action { return nil },
				Clock:     &loopClock{now: now},
				Architect: &orderTicker{name: "architect", order: &order},
				Refresh:   &orderTicker{name: "refresh", order: &order, err: errors.New("boom")},
			}
			if withExecutor {
				l.Executor = &loopExecutor{order: &order}
			}
			if err := l.Tick(context.Background()); err != nil {
				t.Fatalf("Tick: %v; a refresh error must not fail the tick", err)
			}
			want := "architect,refresh"
			if withExecutor {
				want = "apply,architect,refresh"
			}
			if got := strings.Join(order, ","); got != want {
				t.Fatalf("order = %q, want %q", got, want)
			}
			found := false
			for _, w := range l.warnings {
				if w == "refresh watcher: boom" {
					found = true
				}
			}
			if !found {
				t.Fatalf("warnings = %q, want the refresh warning", l.warnings)
			}
		})
	}
}
