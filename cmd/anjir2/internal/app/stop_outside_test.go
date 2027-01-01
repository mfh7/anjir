package app

import (
	"context"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// stopEventAtSignal returns the stop event the ledger held when the signal was
// sent.
func stopEventAtSignal(t *testing.T, e *taskStopEnv) ledger.Event {
	t.Helper()
	for i := len(e.eventsAtSignal) - 1; i >= 0; i-- {
		if e.eventsAtSignal[i].Kind == "stop" {
			return e.eventsAtSignal[i]
		}
	}
	t.Fatal("no stop event was written before the signal")
	return ledger.Event{}
}

func TestStopTaskOutsideMarksStopLine(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	o := e.opts()
	o.Outside = true
	if err := New(Opts{}).StopTask(context.Background(), e.repo, e.id, "user asked", o); err != nil {
		t.Fatal(err)
	}
	line := stopEventAtSignal(t, e).Line
	want := flow.StopOutsidePrefix + "SIGTERM to client pid 1234: user asked"
	if runtime.GOOS == "windows" {
		want = flow.StopOutsidePrefix + "stop request to client pid 1234: user asked"
	}
	if line != want {
		t.Fatalf("stop event = %q, want %q", line, want)
	}
	if len(e.signals) != 1 || !strings.Contains(e.signals[0], "1234") {
		t.Fatalf("signals = %v, want one SIGTERM to 1234", e.signals)
	}
}

func TestStopTaskPlainLineUnchanged(t *testing.T) {
	e := newTaskStopEnv(t)
	e.workingClient(t)
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	want := "stop: SIGTERM to client pid 1234: user asked"
	if runtime.GOOS == "windows" {
		want = "stop: stop request to client pid 1234: user asked"
	}
	if got := stopEventAtSignal(t, e).Line; got != want {
		t.Fatalf("stop event = %q, want %q", got, want)
	}
	if len(e.signals) != 1 {
		t.Fatalf("signals = %v, want one SIGTERM", e.signals)
	}
}
