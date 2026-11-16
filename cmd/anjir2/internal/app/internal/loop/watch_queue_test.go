package loop

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/architect"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop/internal/seat"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// queuePanes is the fake herdr of the delivery: a free input line and a record
// of each direct delivery.
type queuePanes struct{ delivered []jobSend }

func (p *queuePanes) ReadANSI(context.Context, string, int) (string, error) { return "", nil }

func (p *queuePanes) Deliver(_ context.Context, pane, text string) error {
	p.delivered = append(p.delivered, jobSend{pane: pane, text: text})
	return nil
}

// queueLoop is a real Loop over a temp ledger and fake panes. The manager pane
// is idle and holds two queued messages.
func queueLoop(t *testing.T, dryRun bool, withQueue bool) (*Loop, *ledger.Ledger, *queuePanes) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	if err := l.SetSetting("manager.pane", "p-manager"); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	for _, text := range []string{"first message", "second message"} {
		if err := l.EnqueuePaneMessage("p-manager", "manager", text, now); err != nil {
			t.Fatal(err)
		}
	}
	clock := &jobClock{now: now}
	obs := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	obs.seats = seat.New(seat.Config{
		Panes: &fakeSeatPanes{sessions: map[string]herdr.PaneSession{
			"p-manager": {Exists: true, Agent: "claude", Status: "idle"},
		}, errs: map[string]error{}},
		Settings: l,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     l,
		Manager:  jobManager{pane: "p-manager"},
	})
	qp := &queuePanes{}
	if withQueue {
		obs.WithQueue(qp, LedgerQueue(l), func(string) bool { return true })
	}
	lp := &Loop{
		Observer: obs,
		Evaluate: func(watchdog.Input) []watchdog.Action { return nil },
		Executor: &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Manager: "p-manager", DryRun: dryRun},
		Clock:    clock,
	}
	return lp, l, qp
}

func TestLoopTickDeliversOneQueuedMessage(t *testing.T) {
	lp, l, qp := queueLoop(t, false, true)
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(qp.delivered) != 1 || qp.delivered[0] != (jobSend{pane: "p-manager", text: "first message"}) {
		t.Fatalf("delivered = %+v, want the first message only", qp.delivered)
	}
	if lines, err := l.EventLines("watchdog", ""); err != nil || len(lines) != 0 {
		t.Errorf("watchdog events = %q, %v; a delivery writes none (D-96)", lines, err)
	}
	if n, _ := l.PendingPaneCount("p-manager"); n != 1 {
		t.Errorf("pending = %d, want 1", n)
	}
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick 2: %v", err)
	}
	if len(qp.delivered) != 2 || qp.delivered[1].text != "second message" {
		t.Errorf("second tick delivered = %+v", qp.delivered)
	}
}

// TestLoopTickDeliversInDryRunToo pins the mode rule: the job notices type in
// every mode, and so does the delivery of queued messages.
func TestLoopTickDeliversInDryRunToo(t *testing.T) {
	lp, l, qp := queueLoop(t, true, true)
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(qp.delivered) != 1 {
		t.Fatalf("dry-run delivered = %+v, want 1", qp.delivered)
	}
	if n, _ := l.PendingPaneCount("p-manager"); n != 1 {
		t.Errorf("pending = %d, want 1", n)
	}
}

func TestLoopWithoutQueuePiecesBehavesAsBefore(t *testing.T) {
	lp, l, qp := queueLoop(t, false, false)
	if err := lp.Tick(context.Background()); err != nil {
		t.Fatalf("Tick: %v", err)
	}
	if len(qp.delivered) != 0 {
		t.Errorf("delivered without queue pieces: %+v", qp.delivered)
	}
	if n, _ := l.PendingPaneCount("p-manager"); n != 2 {
		t.Errorf("pending = %d, want 2", n)
	}
}

// archQueueNotifier acts like Owned.Notify for a seat pane: with messages
// pending it queues the text again, else it types it.
type archQueueNotifier struct {
	l     *ledger.Ledger
	typed []string
}

func (n *archQueueNotifier) Notify(_ context.Context, pane, text string) error {
	if c, _ := n.l.PendingPaneCount(pane); c > 0 {
		return n.l.EnqueuePaneMessage(pane, "architect", text, time.Now())
	}
	n.typed = append(n.typed, text)
	return nil
}

type archAlive struct{}

func (archAlive) PaneAlive(context.Context, string) bool { return true }

type archUser struct{}

func (archUser) ShowNotification(context.Context, string, string) error { return nil }

// TestLoopQueueDrainsWithArchitectFeedWired: two architect messages pending, an
// idle pane, the real architect watcher in the loop. Delivery feeds nothing
// back, so the queue is empty after two ticks and nothing was queued again.
func TestLoopQueueDrainsWithArchitectFeedWired(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	l.SetSetting("architect.pane", "p-arch")
	l.SetSetting("architect.cursor", "0")
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	for _, text := range []string{"a1", "a2"} {
		if err := l.EnqueuePaneMessage("p-arch", "architect", text, now); err != nil {
			t.Fatal(err)
		}
	}
	clock := &jobClock{now: now}
	obs := NewObserver(modelRuns{}, nil, nil, jobTasks{}, jobEvents{}, jobManager{pane: "p-manager"}, clock, 10*time.Minute)
	obs.seats = seat.New(seat.Config{
		Panes: &fakeSeatPanes{sessions: map[string]herdr.PaneSession{
			"p-arch": {Exists: true, Agent: "claude", Status: "idle"},
		}, errs: map[string]error{}},
		Settings: l,
		Seats:    seat.DefaultSeats("manager", "manager.pane", "architect", "architect.pane"),
		Rows:     l,
	})
	qp := &queuePanes{}
	obs.WithQueue(qp, LedgerQueue(l), func(string) bool { return true })
	notifier := &archQueueNotifier{l: l}
	lp := &Loop{
		Observer:  obs,
		Evaluate:  func(watchdog.Input) []watchdog.Action { return nil },
		Executor:  &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: &fakeNotifier{}, Recorder: l, Manager: "p-manager"},
		Clock:     clock,
		Architect: architect.NewWatcher(l, archAlive{}, notifier, archUser{}, ""),
	}
	for i := 0; i < 2; i++ {
		if err := lp.Tick(context.Background()); err != nil {
			t.Fatalf("Tick %d: %v", i, err)
		}
	}
	if n, _ := l.PendingPaneCount("p-arch"); n != 0 {
		t.Errorf("pending = %d after two ticks, want 0", n)
	}
	if len(qp.delivered) != 2 || qp.delivered[0].text != "a1" || qp.delivered[1].text != "a2" {
		t.Errorf("delivered = %+v", qp.delivered)
	}
	if len(notifier.typed) != 0 {
		t.Errorf("the architect feed typed %v, want nothing", notifier.typed)
	}
}
