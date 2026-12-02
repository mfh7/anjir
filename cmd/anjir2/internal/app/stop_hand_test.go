package app

import (
	"fmt"
	"reflect"
	"testing"
)

// GitHub #10: a dead hand run of a stopped task must not block continue.
func TestStopTaskEndsHandRunOfStoppedTask(t *testing.T) {
	e := newTaskStopEnv(t)
	if err := e.ledger.SetStatus(e.id, "stopped"); err != nil {
		t.Fatal(err)
	}
	run, err := e.ledger.StartHandRun(e.id, "writer", "pi", "m", "wJ:p3", "")
	if err != nil {
		t.Fatal(err)
	}
	before := e.events(t)
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("anjir2: %s is stopped: ended 1 hand run(s) as stopped (panes: wJ:p3); the task stays stopped\n", e.id)
	if got := e.out.String(); got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals = %v, want none", e.signals)
	}
	if after := e.events(t); !reflect.DeepEqual(after, before) {
		t.Errorf("events = %+v, want unchanged %+v", after, before)
	}
	runs, err := e.ledger.Runs(e.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != run || runs[0].Status != "stopped" || runs[0].Pane != "wJ:p3" {
		t.Errorf("runs = %+v, want run %d stopped in pane wJ:p3", runs, run)
	}
	task, err := e.ledger.Task(e.id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "stopped" {
		t.Errorf("task status = %q, want stopped", task.Status)
	}
}

func TestStopTaskLeavesOtherRuns(t *testing.T) {
	e := newTaskStopEnv(t)
	flowRun, err := e.ledger.StartRun(e.id, "writer", "pi", "m", "wJ:p1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.ledger.EndRun(flowRun, "failed", "model error"); err != nil {
		t.Fatal(err)
	}
	if err := e.ledger.SetStatus(e.id, "stopped"); err != nil {
		t.Fatal(err)
	}
	done, err := e.ledger.StartHandRun(e.id, "reviewer", "pi", "m", "wJ:p2", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.ledger.EndRun(done, "done", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := e.ledger.StartHandRun(e.id, "writer", "pi", "m", "", ""); err != nil {
		t.Fatal(err)
	}
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("anjir2: %s is stopped: ended 1 hand run(s) as stopped (panes: none); the task stays stopped\n", e.id)
	if got := e.out.String(); got != want {
		t.Errorf("first stop out = %q, want %q", got, want)
	}
	runs, err := e.ledger.Runs(e.id)
	if err != nil {
		t.Fatal(err)
	}
	status := map[int64]string{}
	for _, r := range runs {
		status[r.ID] = r.Status
	}
	if status[flowRun] != "failed" || status[done] != "done" {
		t.Errorf("run statuses = %v, want the flow run failed and run %d done", status, done)
	}
	e.out.Reset()
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if got, want := e.out.String(), fmt.Sprintf("anjir2: %s is stopped: nothing to stop\n", e.id); got != want {
		t.Errorf("second stop out = %q, want %q", got, want)
	}
}

// A done task keeps today's answer: close, not stop, ends its hand run.
func TestStopTaskDoneKeepsLiveHandRun(t *testing.T) {
	e := newTaskStopEnv(t)
	if err := e.ledger.SetStatus(e.id, "done"); err != nil {
		t.Fatal(err)
	}
	run, err := e.ledger.StartHandRun(e.id, "writer", "pi", "m", "wJ:p4", "")
	if err != nil {
		t.Fatal(err)
	}
	before := e.events(t)
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if got, want := e.out.String(), fmt.Sprintf("anjir2: %s is done: nothing to stop\n", e.id); got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	if after := e.events(t); !reflect.DeepEqual(after, before) {
		t.Errorf("events = %+v, want unchanged %+v", after, before)
	}
	runs, err := e.ledger.Runs(e.id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].ID != run || runs[0].Status != "running" {
		t.Errorf("runs = %+v, want run %d still running", runs, run)
	}
}
