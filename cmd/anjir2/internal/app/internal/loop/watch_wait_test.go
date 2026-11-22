package loop_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/watchdogstate"
)

// waitLedger is the idle settings store plus the open decisions and the task
// statuses the idle-reason row reads.
type waitLedger struct {
	*idleLedger
	open  []int64
	tasks map[string]string
}

func (w *waitLedger) OpenDecisionIDs() ([]int64, error) { return w.open, nil }

func (w *waitLedger) Task(id string) (ledger.Task, error) {
	st, ok := w.tasks[id]
	if !ok {
		return ledger.Task{}, ledger.ErrTaskNotFound
	}
	return ledger.Task{ID: id, Status: st}, nil
}

// newWaitEnv is the all-idle fixture with one open task, T-1, whose writer
// works, and an idle manager.
func newWaitEnv(t *testing.T) (*idleEnv, *waitLedger) {
	t.Helper()
	e := newIdleEnv(t)
	w := &waitLedger{idleLedger: e.set, tasks: map[string]string{"T-1": "working"}}
	e.f.obs.WithAllIdle(w, "architect.pane", "manager", "architect")
	e.f.tasks.n = 1
	e.f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: e.f.clock.now.Add(-time.Hour)}}
	e.f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	return e, w
}

func (e *idleEnv) setManager(status string) {
	e.f.manager.state.Status = status
}

// record stores a wait at the given time.
func (e *idleEnv) record(task string, at time.Time, text string) {
	e.set.vals["seat.manager.wait"] = board.WaitValue(task, at, text)
}

const noReasonNudge = "m1: " + watchdog.UnreasonedNudgeText

func TestUnreasonedIdleNudgesOncePerPeriod(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.tick(t)
	e.wantNudges(t, 0)
	e.tick(t)
	e.wantNudges(t, 1)
	if e.prompter.typed[0] != noReasonNudge {
		t.Errorf("typed %q", e.prompter.typed[0])
	}
	if got := e.set.vals[watchdogstate.ManagerWaitKey]; got != board.NoReasonLine {
		t.Errorf("manager-wait = %q", got)
	}
	e.ticks(t, 5)
	e.wantNudges(t, 1)
}

func TestUnreasonedWorkingTickStartsNewPeriod(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.ticks(t, 3)
	e.wantNudges(t, 1)
	idleAt := e.f.clock.now
	e.setManager("working")
	e.tick(t)
	e.wantNudges(t, 1)
	if got := e.set.vals["seat.manager.turn-start"]; got != strconv.FormatInt(idleAt.Unix(), 10) {
		t.Errorf("turn-start = %q, want the last idle tick %d", got, idleAt.Unix())
	}
	e.setManager("idle")
	e.tick(t)
	e.wantNudges(t, 1)
	e.tick(t)
	e.wantNudges(t, 2)
}

func TestRecordedWaitHolds(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.tick(t)
	e.record("T-1", e.f.clock.now, "review it")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
	got := e.set.vals[watchdogstate.ManagerWaitKey]
	if !strings.HasPrefix(got, "waiting: T-1 (recorded ") || !strings.HasSuffix(got, "): review it") {
		t.Errorf("manager-wait = %q", got)
	}
}

func TestRecordedWaitBeforeTurnStartDoesNotHold(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.tick(t)
	old := e.f.clock.now.Add(-time.Minute)
	e.record("T-1", old, "stale")
	e.setManager("working")
	e.tick(t)
	e.setManager("idle")
	e.ticks(t, 2)
	e.wantNudges(t, 1)
}

// TestRecordedWaitBeforeFirstWorkingTickCounts: the manager records its wait
// after the last idle tick but before the tick that sees the turn working.
func TestRecordedWaitBeforeFirstWorkingTickCounts(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.tick(t)
	e.record("T-1", e.f.clock.now.Add(10*time.Second), "in the same turn")
	e.setManager("working")
	e.tick(t)
	e.setManager("idle")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
}

func TestRecordedWaitForClosedTaskDoesNotHold(t *testing.T) {
	e, w := newWaitEnv(t)
	e.tick(t)
	w.tasks["T-1"] = "done"
	w.tasks["T-2"] = "working"
	e.record("T-1", e.f.clock.now, "gone")
	e.tick(t)
	e.wantNudges(t, 1)
	e.record("T-9", e.f.clock.now, "unknown")
	e.setManager("working")
	e.tick(t)
	e.setManager("idle")
	e.ticks(t, 2)
	e.wantNudges(t, 2)
}

func TestOpenDecisionAndBackgroundHold(t *testing.T) {
	e, w := newWaitEnv(t)
	w.open = []int64{7}
	e.ticks(t, 4)
	e.wantNudges(t, 0)
	if got := e.set.vals["watchdog.idle-held"]; !strings.HasPrefix(got, "D-7 open") {
		t.Errorf("idle-held = %q", got)
	}
	w.open = nil
	e.set.vals["seat.manager.background-what"] = "go test ./..."
	e.bgAt("manager", 0)
	e.tick(t)
	e.bgAt("manager", 0)
	e.tick(t)
	e.wantNudges(t, 0)
	if got := e.set.vals[watchdogstate.ManagerWaitKey]; got != "waiting: background go test ./..." {
		t.Errorf("manager-wait = %q", got)
	}
	if got := e.set.vals["watchdog.idle-held"]; got != "" {
		t.Errorf("idle-held = %q", got)
	}
}

// unreasoned counts the no-recorded-reason nudges typed so far; row (f) may add
// its own "what next?" after the stall bound, which this test is not about.
func (e *idleEnv) unreasoned() int {
	n := 0
	for _, s := range e.prompter.typed {
		if s == noReasonNudge {
			n++
		}
	}
	return n
}

func TestFocusHoldEndsAfterThirtyMinutes(t *testing.T) {
	e, _ := newWaitEnv(t)
	e.f.runs.infos = nil
	e.f.manager.state.Focused = true
	e.tick(t)
	start := e.f.clock.now
	e.f.clock.now = start.Add(29*time.Minute - 30*time.Second)
	e.tick(t)
	if e.unreasoned() != 0 {
		t.Fatalf("nudged inside the focus hold: %q", e.prompter.typed)
	}
	e.f.clock.now = start.Add(30*time.Minute - 30*time.Second)
	e.tick(t)
	e.tick(t)
	if e.unreasoned() != 1 {
		t.Fatalf("typed %q, want one no-recorded-reason nudge", e.prompter.typed)
	}
}

// failingPrompter refuses the first n sends, like the input guard or a failed
// read of the pane, and records the texts it let through.
type failingPrompter struct {
	idlePrompter
	fail int
}

func (p *failingPrompter) Prompt(ctx context.Context, pane, text string) error {
	if p.fail > 0 {
		p.fail--
		return errors.New("input guard: the line is not empty")
	}
	return p.idlePrompter.Prompt(ctx, pane, text)
}

// TestUnreasonedNudgeRetriedAfterRefusedSend: a send that fails is not marked
// as the period's nudge, so a later tick of the same idle period sends it, once.
func TestUnreasonedNudgeRetriedAfterRefusedSend(t *testing.T) {
	e, _ := newWaitEnv(t)
	p := &failingPrompter{fail: 2}
	e.exec.Prompter = p
	for i := 0; i < 6; i++ {
		e.f.clock.now = e.f.clock.now.Add(30 * time.Second)
		res := e.f.tick(t)
		_ = e.exec.Apply(context.Background(), watchdog.Evaluate(res.Input))
	}
	if len(p.typed) != 1 || p.typed[0] != noReasonNudge {
		t.Fatalf("typed %q, want the one no-recorded-reason nudge after the refused sends", p.typed)
	}
}

// TestRecordedWaitHoldsForAReadyTask: a wait on a task that waits ready to
// apply holds the manager nudge, like a wait on an open task.
func TestRecordedWaitHoldsForAReadyTask(t *testing.T) {
	e, w := newWaitEnv(t)
	w.tasks["T-3"] = "ready"
	e.tick(t)
	e.record("T-3", e.f.clock.now, "apply")
	e.ticks(t, 4)
	e.wantNudges(t, 0)
	got := e.set.vals[watchdogstate.ManagerWaitKey]
	if !strings.HasPrefix(got, "waiting: T-3 (recorded ") {
		t.Errorf("manager-wait = %q", got)
	}
}
