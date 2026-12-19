package loop

import (
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
)

// TestExecuteProviderEscalateOneRowOneNotify pins the stored footprint of the
// gate (GitHub #60): a blocked run repeated on every tick stores exactly one
// escalate row, byte for byte, and notifies the manager once - strictly once.
// An UNMARKED row (the gap line watch_loop_run.go writes for every running
// task after a restart) and a fresh Executor over the same recorder (a
// watchdog restart) add NO row and NO notify; only a row that carries this
// run's own marker (a real progress row of the run) ends the episode, after
// which a repeat is allowed. The restart alone adds nothing because the
// episode lives in the ledger, not in the observer's memory.
func TestExecuteProviderEscalateOneRowOneNotify(t *testing.T) {
	rec := &fakeRecorder{}
	notify := &fakeNotifier{}
	e := &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: notify, Recorder: rec, Manager: "m1"}
	act := watchdog.Action{Kind: "escalate", Task: "T-60", Pane: "p9", RunID: 7, Reason: "provider error: usage_limit_reached"}
	wantLine := "T-60 p9: provider error: usage_limit_reached [run:7]"
	ctx := context.Background()
	for i := 0; i < 5; i++ {
		if err := e.Execute(ctx, act); err != nil {
			t.Fatalf("Execute %d: %v", i, err)
		}
	}
	counts := func() (int, int) {
		esc := 0
		for _, ev := range rec.events {
			if ev.kind == "escalate" {
				if ev.line != wantLine {
					t.Fatalf("stored escalate = %q, want %q", ev.line, wantLine)
				}
				esc++
			}
		}
		return esc, len(notify.notifies)
	}
	if esc, n := counts(); esc != 1 || n != 1 {
		t.Fatalf("escalates, notifies = %d, %d, want 1, 1 after five ticks", esc, n)
	}
	// The gap row of a restart is unmarked: it must NOT reopen the episode.
	if err := rec.AddEvent("T-60", "watchdog", "gap 5m0s"); err != nil {
		t.Fatal(err)
	}
	if err := e.Execute(ctx, act); err != nil {
		t.Fatalf("Execute after the gap row: %v", err)
	}
	// A fresh Executor over the same recorder is the restart case.
	e2 := &Executor{Prompter: &fakePrompter{}, Sender: &fakeSender{}, Notify: notify, Recorder: rec, Manager: "m1"}
	if err := e2.Execute(ctx, act); err != nil {
		t.Fatalf("Execute after the restart: %v", err)
	}
	if esc, n := counts(); esc != 1 || n != 1 {
		t.Fatalf("after the unmarked gap row and a restart: escalates, notifies = %d, %d, want 1, 1 (strictly once)", esc, n)
	}
	// A marked row of THIS run is its progress: it ends the episode, so a
	// later block of the same run escalates again (the once is per block).
	if err := rec.AddEvent("T-60", "watchdog", "resume p9 continue where you left off; when done, file your report [run:7]"); err != nil {
		t.Fatal(err)
	}
	if err := e.Execute(ctx, act); err != nil {
		t.Fatalf("Execute after the run's own row: %v", err)
	}
	if esc, n := counts(); esc != 2 || n != 2 {
		t.Fatalf("after a marked row of this run: escalates, notifies = %d, %d, want 2, 2 (per block)", esc, n)
	}
}
