package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestPendingOutsideStop(t *testing.T) {
	outside := ledger.Event{Kind: "stop", Line: StopOutsidePrefix + "SIGTERM to client pid 1234: user asked"}
	plain := ledger.Event{Kind: "stop", Line: "stop: SIGTERM to client pid 1234: user asked"}
	notSent := ledger.Event{Kind: "stop", Line: "stop: not sent to pid 1234: no such process"}
	cause := ledger.Event{Kind: "cause", Line: causeOutside}

	cases := []struct {
		name   string
		events []ledger.Event
		want   bool
	}{
		{"no events", nil, false},
		{"stop outside last", []ledger.Event{outside}, true},
		{"plain stop last", []ledger.Event{plain}, false},
		{"stop outside then cause", []ledger.Event{outside, cause}, false},
		{"plain stop after stop outside", []ledger.Event{outside, cause, plain}, false},
		{"not sent after stop outside", []ledger.Event{outside, notSent}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := pendingOutsideStop(c.events); got != c.want {
				t.Fatalf("pendingOutsideStop(%v) = %v, want %v", c.events, got, c.want)
			}
		})
	}
}

// cancelAtRun returns an onRun that records a stop event with line and then
// cancels the run's context, the way the client's SIGTERM does.
func cancelAtRun(t *testing.T, e *env, line string, cancel context.CancelFunc) func(string, []string) {
	t.Helper()
	return func(_ string, argv []string) {
		m := reportID.FindStringSubmatch(strings.Join(argv, " "))
		if m == nil {
			t.Errorf("no report id in argv %q", argv)
			return
		}
		if err := e.led.AddEvent(m[1], "stop", line); err != nil {
			t.Errorf("add stop event: %v", err)
		}
		cancel()
	}
}

func TestCancelAfterOutsideStopRecordsOutside(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.herdr.onRun = cancelAtRun(t, &e, StopOutsidePrefix+"SIGTERM to client pid 1234: user asked", cancel)

	id, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)

	events, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	plan := PlanContinue(ContinueInput{
		Task:           ledger.Task{ID: id, Status: "stopped"},
		Request:        Request{Seat: "code-writer", Harness: "fake"},
		HasRequest:     true,
		Worktree:       "/tmp/wt/" + id,
		WorktreeExists: true,
		WorktreeClean:  true,
		TipOnBase:      true,
		Events:         events,
	})
	if plan.Reason != "" || plan.Next == "" {
		t.Fatalf("plan = %+v, want a stage with no refusal on the cause", plan)
	}
}

func TestCancelAfterPlainStopStaysUnset(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.herdr.onRun = cancelAtRun(t, &e, "stop: SIGTERM to client pid 1234: user asked", cancel)

	id, err := Run(ctx, e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v, want it to wrap context.Canceled", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeUnset)
}

// TestOutsideStopDoesNotLeak covers an outside stop that was already
// finalized: a later cancel of the same task, with no new stop event, is unset.
func TestOutsideStopDoesNotLeak(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("Stop", TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(id, "stop", StopOutsidePrefix+"SIGTERM to client pid 1234: user asked"); err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(id, "cause", causeOutside); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = e.deps.finalize(ctx, e.repo, id, nil, "", "", "stopped", "stopped", context.Canceled)

	causes := eventLines(t, e.led, id, "cause")
	if len(causes) != 2 || causes[len(causes)-1] != causeUnset {
		t.Fatalf("cause events = %v, want the newest one %q", causes, causeUnset)
	}
}

// TestVerdictAfterOutsideStopStaysUnset covers a pending outside stop whose
// run was not cancelled by a stop: the flow's own verdict keeps its cause.
func TestVerdictAfterOutsideStopStaysUnset(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("Stop", TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(id, "stop", StopOutsidePrefix+"SIGTERM to client pid 1234: user asked"); err != nil {
		t.Fatal(err)
	}
	_ = e.deps.finalize(context.Background(), e.repo, id, nil, "", "", "waiting for the worker report failed: disk error", "stopped", errors.New("disk error"))
	wantCause(t, e.led, id, causeUnset)
}

// TestCausedVerdictWinsOverOutsideStop covers no-fix-loops: a cause the flow
// set at the failure site is never replaced by a pending outside stop.
func TestCausedVerdictWinsOverOutsideStop(t *testing.T) {
	e := newEnv(t)
	id, err := e.led.NewTask("Stop", TierOneShot, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(id, "stop", StopOutsidePrefix+"SIGTERM to client pid 1234: user asked"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_ = e.deps.finalize(ctx, e.repo, id, nil, "", "", "cancelled while waiting for the worker report", "stopped", withCause("writer", context.Canceled))
	wantCause(t, e.led, id, "writer")
}
