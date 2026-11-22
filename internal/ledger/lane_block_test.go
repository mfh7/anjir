package ledger

import (
	"testing"
	"time"
)

// laneBlockTask creates a task for the lane block tests.
func laneBlockTask(t *testing.T, l *Ledger) string {
	t.Helper()
	id, err := l.NewTask("lane", "reviewed", "rig/lane")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	return id
}

// laneBlockRun starts a run of a lane on a task and ends it with a status and
// reason, as the flow does.
func laneBlockRun(t *testing.T, l *Ledger, task, role, harness, model, status, reason string) {
	t.Helper()
	id, err := l.StartRun(task, role, harness, model, "pane-1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.EndRun(id, status, reason); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
}

func TestLastLaneBlockNewest(t *testing.T) {
	l := openTestLedger(t)
	first, second := laneBlockTask(t, l), laneBlockTask(t, l)
	laneBlockRun(t, l, first, "code-reviewer", "pi", "m", "stopped", "provider blocked: a")
	before := time.Now()
	laneBlockRun(t, l, second, "code-writer", "pi", "m", "stopped", "provider blocked: b")
	after := time.Now()

	at, label, ok, err := l.LastLaneBlock("pi", "m")
	if err != nil {
		t.Fatalf("LastLaneBlock: %v", err)
	}
	if !ok || label != "b" {
		t.Fatalf("LastLaneBlock = %q, %v; want the newest block, label b", label, ok)
	}
	if at.Location() != time.UTC {
		t.Fatalf("at location = %v, want UTC", at.Location())
	}
	if at.Before(before) || at.After(after) {
		t.Fatalf("at = %v, want within [%v, %v] of the second run", at, before, after)
	}
}

func TestLastLaneBlockClearedByLaterDone(t *testing.T) {
	t.Run("a done run clears the block", func(t *testing.T) {
		l := openTestLedger(t)
		blocked, other := laneBlockTask(t, l), laneBlockTask(t, l)
		laneBlockRun(t, l, blocked, "code-reviewer", "pi", "m", "stopped", "provider blocked: a")
		laneBlockRun(t, l, other, "code-writer", "pi", "m", "done", "")
		if _, _, ok, err := l.LastLaneBlock("pi", "m"); err != nil || ok {
			t.Fatalf("LastLaneBlock = %v, %v; want no block after a done run", ok, err)
		}
	})
	t.Run("a block after a done run still counts", func(t *testing.T) {
		l := openTestLedger(t)
		done, blocked := laneBlockTask(t, l), laneBlockTask(t, l)
		laneBlockRun(t, l, done, "code-writer", "pi", "m", "done", "")
		laneBlockRun(t, l, blocked, "code-reviewer", "pi", "m", "stopped", "provider blocked: a")
		_, label, ok, err := l.LastLaneBlock("pi", "m")
		if err != nil || !ok || label != "a" {
			t.Fatalf("LastLaneBlock = %q, %v, %v; want the block a", label, ok, err)
		}
	})
	t.Run("another stop reason keeps the block", func(t *testing.T) {
		l := openTestLedger(t)
		blocked, other := laneBlockTask(t, l), laneBlockTask(t, l)
		laneBlockRun(t, l, blocked, "code-reviewer", "pi", "m", "stopped", "provider blocked: a")
		laneBlockRun(t, l, other, "code-writer", "pi", "m", "stopped", "worker timeout after 30m0s")
		_, label, ok, err := l.LastLaneBlock("pi", "m")
		if err != nil || !ok || label != "a" {
			t.Fatalf("LastLaneBlock = %q, %v, %v; want the block a", label, ok, err)
		}
	})
}

func TestLastLaneBlockOtherLane(t *testing.T) {
	l := openTestLedger(t)
	if _, _, ok, err := l.LastLaneBlock("pi", "m1"); err != nil || ok {
		t.Fatalf("empty ledger = %v, %v; want no block and no error", ok, err)
	}

	task := laneBlockTask(t, l)
	laneBlockRun(t, l, task, "code-reviewer", "pi", "m1", "stopped", "provider blocked: a")
	running, err := l.StartRun(task, "code-writer", "pi", "m2", "pane-2", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if running == 0 {
		t.Fatal("StartRun returned no id")
	}
	laneBlockRun(t, l, task, "code-writer", "omp", "m1", "stopped", "provider error: x")

	for _, lane := range [][2]string{{"pi", "m2"}, {"omp", "m1"}} {
		if _, _, ok, err := l.LastLaneBlock(lane[0], lane[1]); err != nil || ok {
			t.Fatalf("%s/%s = %v, %v; want no block", lane[0], lane[1], ok, err)
		}
	}
	if _, label, ok, err := l.LastLaneBlock("pi", "m1"); err != nil || !ok || label != "a" {
		t.Fatalf("pi/m1 = %q, %v, %v; want the block a", label, ok, err)
	}
}
