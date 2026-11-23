package board

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The watchdog rows below are real rows of T-595: 6554 the mark, 6555 the flow's
// interrupt note, 6556 the progress row of the same run. Run 1328 is "stopped"
// in today's ledger; the tests stage it running, the state it had when the mark
// was written.

// oddRun is the run a mark names, in the state a running task has.
func oddRun(id int64, status string) ledger.Run {
	return ledger.Run{ID: id, Task: "T-595", Role: "code-reviewer", Status: status}
}

// TestOddMarkOfRunningRun: the O3 mark of T-595's run 1328 gives the pane, the
// kind and the what, and the guard's note after it says the agent was
// interrupted.
func TestOddMarkOfRunningRun(t *testing.T) {
	events := []ledger.Event{
		{ID: 6554, Task: "T-595", Time: "2026-11-22T07:42:30Z", Kind: "watchdog", Line: "odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"},
		{ID: 6555, Task: "T-595", Time: "2026-11-22T07:42:31Z", Kind: "watchdog", Line: "odd output (O3): interrupted the agent and asked it to continue"},
	}
	want := OddMark{
		Pane:        "w8:p1D3",
		Kind:        "O3",
		What:        "frozen behind a timer",
		At:          time.Date(2026, time.November, 22, 7, 42, 30, 0, time.UTC),
		Interrupted: true,
	}
	got := item(task("T-595", "working", ""), []ledger.Run{oddRun(1328, "running")}, events).Odd
	if got != want {
		t.Errorf("Odd = %+v, want %+v", got, want)
	}
}

// TestOddMarkNeedsTheRunningRun: a mark counts only for the run that is running
// now, on a task the board watches. The mark's own kind and dry-run marker
// decide too.
func TestOddMarkNeedsTheRunningRun(t *testing.T) {
	mark := func(line string) []ledger.Event {
		return []ledger.Event{ev(6554, "T-595", "watchdog", line)}
	}
	cases := []struct {
		name   string
		status string
		runs   []ledger.Run
		events []ledger.Event
	}{
		{
			name:   "another run's mark",
			status: "working",
			runs:   []ledger.Run{oddRun(1328, "running")},
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer [run:1327]"),
		},
		{
			name:   "no running run",
			status: "working",
			runs:   []ledger.Run{oddRun(1328, "stopped")},
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"),
		},
		{
			name:   "no run at all",
			status: "working",
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"),
		},
		{
			name:   "no run marker",
			status: "working",
			runs:   []ledger.Run{oddRun(1328, "running")},
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer"),
		},
		{
			name:   "a dry-run mark",
			status: "working",
			runs:   []ledger.Run{oddRun(1328, "running")},
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer [run:1328] [dry-run]"),
		},
		{
			name:   "an unknown kind",
			status: "working",
			runs:   []ledger.Run{oddRun(1328, "running")},
			events: mark("odd-output w8:p1D3 O9: a fourth kind [run:1328]"),
		},
		{
			name:   "a task the board does not watch",
			status: "stopped",
			runs:   []ledger.Run{oddRun(1328, "running")},
			events: mark("odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := item(task("T-595", c.status, ""), c.runs, c.events).Odd
			if got != (OddMark{}) {
				t.Errorf("Odd = %+v, want the zero OddMark", got)
			}
		})
	}
}

// TestOddMarkNewestWins: the newest real mark of the running run wins; a newer
// mark of another run and a newer dry-run mark are passed over. An interrupt
// note counts only for the kind it names.
func TestOddMarkNewestWins(t *testing.T) {
	events := []ledger.Event{
		{ID: 6554, Task: "T-595", Time: "2026-11-22T07:42:30Z", Kind: "watchdog", Line: "odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"},
		{ID: 6555, Task: "T-595", Time: "2026-11-22T07:42:31Z", Kind: "watchdog", Line: "odd output (O3): interrupted the agent and asked it to continue"},
		{ID: 6600, Task: "T-595", Time: "2026-11-22T07:50:00Z", Kind: "watchdog", Line: "odd-output w8:p1D3 O2: cycling screen [run:1336]"},
		{ID: 6601, Task: "T-595", Time: "2026-11-22T07:51:00Z", Kind: "watchdog", Line: "odd-output w8:p1D3 O2: cycling screen [run:1328] [dry-run]"},
	}
	runs := []ledger.Run{oddRun(1328, "running")}
	want := OddMark{
		Pane:        "w8:p1D3",
		Kind:        "O3",
		What:        "frozen behind a timer",
		At:          time.Date(2026, time.November, 22, 7, 42, 30, 0, time.UTC),
		Interrupted: true,
	}
	if got := item(task("T-595", "working", ""), runs, events).Odd; got != want {
		t.Errorf("Odd = %+v, want %+v", got, want)
	}

	// A newer real mark of the running run wins, and the O3 note stands before
	// it, so the O1 mark is not interrupted.
	events = append(events, ledger.Event{ID: 6602, Task: "T-595", Time: "2026-11-22T07:52:00Z", Kind: "watchdog", Line: "odd-output w8:p1D3 O1: degenerate output [run:1328]"})
	want = OddMark{
		Pane: "w8:p1D3",
		Kind: "O1",
		What: "degenerate output",
		At:   time.Date(2026, time.November, 22, 7, 52, 0, 0, time.UTC),
	}
	if got := item(task("T-595", "working", ""), runs, events).Odd; got != want {
		t.Errorf("Odd after a newer mark = %+v, want %+v", got, want)
	}
}
