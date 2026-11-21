package loop_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// TestObserverReportsOddOutput checks that the observer reports a run whose odd
// behaviour counted on the tick, in run order, from the tail it already read,
// and that the rest of the tick result is unchanged.
func TestObserverReportsOddOutput(t *testing.T) {
	started := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	first := started.Add(time.Hour)
	f := newObserverFixture(t, first)
	f.runs.infos = []loop.RunInfo{
		{RunID: 1, Task: "T-1", Role: "code-writer", Pane: "p1", Started: started},
		{RunID: 2, Task: "T-2", Role: "code-writer", Pane: "p2", Started: started},
	}
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.states["p2"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	f.panes.tails["p1"] = strings.Repeat("!!!!!!!!!!\n", 20)
	f.panes.tails["p2"] = "screen alpha"

	// Two ordinary ticks: the O1 hold is still building, and run 2 changes its
	// screen in letters every tick, so neither run counts.
	for i := 1; i <= 2; i++ {
		res := f.tick(t)
		if len(res.Odd) != 0 {
			t.Fatalf("tick %d Odd = %+v, want none", i, res.Odd)
		}
		if got, want := f.panes.tailCalls, 2*i; got != want {
			t.Fatalf("tick %d Tail calls = %d, want %d", i, got, want)
		}
		f.clock.now = first.Add(time.Duration(i) * 30 * time.Second)
		f.panes.tails["p2"] = fmt.Sprintf("screen %d", i)
	}

	res := f.tick(t)
	want := []loop.OddSighting{{RunID: 1, Task: "T-1", Pane: "p1", Kind: "O1"}}
	if !reflect.DeepEqual(res.Odd, want) {
		t.Fatalf("tick 3 Odd = %+v, want %+v", res.Odd, want)
	}
	if got := f.panes.tailCalls; got != 6 {
		t.Fatalf("tick 3 Tail calls = %d, want 6", got)
	}
	// The unchanged tail does not move the silence mark, and the status stays
	// what the pane source said.
	if got := res.Runs[0].Status; got != "working" {
		t.Fatalf("run 1 Status = %q, want working", got)
	}
	if got := res.Runs[0].LastOutput; !got.Equal(first) {
		t.Fatalf("run 1 LastOutput = %v, want the first sighting %v", got, first)
	}

	// A failed events read still gets its sighting: the detector reads the pane,
	// not the ledger.
	f.events.err["T-1"] = errors.New("ledger is locked")
	for i := 3; i <= 5; i++ {
		f.clock.now = first.Add(time.Duration(i) * 30 * time.Second)
		f.panes.tails["p2"] = fmt.Sprintf("screen %d", i)
		res = f.tick(t)
		if i < 5 && len(res.Odd) != 0 {
			t.Fatalf("tick %d Odd = %+v, want none", i+1, res.Odd)
		}
	}
	if !reflect.DeepEqual(res.Odd, want) {
		t.Fatalf("tick 6 Odd = %+v, want %+v", res.Odd, want)
	}
	if !res.Runs[0].HistoryUnavailable {
		t.Fatal("run 1 HistoryUnavailable = false after a failed events read")
	}
}
