package ledger

import (
	"path/filepath"
	"testing"
)

// eventKinds returns the events of one kind for a task.
func eventKinds(t *testing.T, l *Ledger, id, kind string) []Event {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	var out []Event
	for _, e := range events {
		if e.Kind == kind {
			out = append(out, e)
		}
	}
	return out
}

func TestCloseStoppedWithCauseOneTransaction(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("stopped task", "one-shot", "t/x")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.CloseStoppedWithCause(id, "scope", "out of scope after the fix"); err != nil {
		t.Fatalf("CloseStoppedWithCause: %v", err)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "closed" {
		t.Fatalf("status = %q, want closed", task.Status)
	}
	causes := eventKinds(t, l, id, "cause")
	if len(causes) != 1 || causes[0].Line != "scope" {
		t.Fatalf("cause events = %+v, want one scope event", causes)
	}
	closes := eventKinds(t, l, id, "close")
	if len(closes) != 1 || closes[0].Line != "out of scope after the fix" {
		t.Fatalf("close events = %+v, want one close event", closes)
	}
	if causes[0].ID >= closes[0].ID {
		t.Fatalf("cause id %d, close id %d; want the cause before the close", causes[0].ID, closes[0].ID)
	}
	if causes[0].Time != closes[0].Time {
		t.Fatalf("times %q and %q, want the same time", causes[0].Time, closes[0].Time)
	}
}

func TestCloseStoppedWithCauseSecondCallRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	id, err := l.NewTask("stopped task", "one-shot", "t/x")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.CloseStoppedWithCause(id, "scope", "first close"); err != nil {
		t.Fatalf("first close: %v", err)
	}

	l2, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l2.Close() })
	if err := l2.CloseStoppedWithCause(id, "brief", "second close"); err == nil {
		t.Fatal("second close: want an error")
	}
	if got := eventKinds(t, l, id, "cause"); len(got) != 1 {
		t.Fatalf("cause events = %+v, want one after the refused second call", got)
	}
	if got := eventKinds(t, l, id, "close"); len(got) != 1 {
		t.Fatalf("close events = %+v, want one after the refused second call", got)
	}
}

func TestCloseStoppedWithCauseRefusesOpenAndEmpty(t *testing.T) {
	l := openTestLedger(t)
	openID, err := l.NewTask("open task", "one-shot", "t/x")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.CloseStoppedWithCause(openID, "scope", "reason"); err == nil {
		t.Fatal("open task: want an error")
	}
	assertNoEvents(t, l, openID, "open")

	stoppedID, err := l.NewTask("stopped task", "one-shot", "t/y")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(stoppedID, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.CloseStoppedWithCause(stoppedID, "scope", ""); err == nil {
		t.Fatal("empty reason: want an error")
	}
	if err := l.CloseStoppedWithCause(stoppedID, "", "reason"); err == nil {
		t.Fatal("empty cause: want an error")
	}
	assertNoEvents(t, l, stoppedID, "stopped")
}

// assertNoEvents checks that the task has no events and still has want status.
func assertNoEvents(t *testing.T, l *Ledger, id, wantStatus string) {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Fatalf("events = %+v, want none", events)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != wantStatus {
		t.Fatalf("status = %q, want %q", task.Status, wantStatus)
	}
}
