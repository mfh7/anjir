package loop_test

import (
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
)

// recProviderError records every source call and answers with a fixed label.
type recProviderError struct {
	calls   []providerCall
	label   string
	blocked bool
}

type providerCall struct {
	harness, seat, dir string
	since              time.Time
	runID              int64
}

func (r *recProviderError) call(harnessName, seat, dir string, since time.Time, runID int64) (string, bool) {
	r.calls = append(r.calls, providerCall{harness: harnessName, seat: seat, dir: dir, since: since, runID: runID})
	return r.label, r.blocked
}

// TestTickProviderErrorGate (GitHub #60): the observer asks the provider-error
// source only for an idle or done run without a report whose worktree and
// start are known, passes the run's harness, seat, worktree, start and run
// id, and keeps the label it gets back; every other shape stays unread and unmarked, and a
// source that answers false leaves the run as it was.
func TestTickProviderErrorGate(t *testing.T) {
	started := time.Date(2026, 12, 18, 9, 0, 0, 0, time.UTC)
	now := started.Add(3 * time.Hour)
	newF := func() (*observerFixture, *recProviderError) {
		f := newObserverFixture(t, now)
		src := &recProviderError{label: "usage_limit_reached", blocked: true}
		f.obs.WithProviderErrors(src.call)
		f.runs.infos = []loop.RunInfo{{RunID: 1, Task: "T-1", Role: "code-writer", Harness: "pi",
			Pane: "p1", Started: started, Worktree: "/wt/T-1"}}
		f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "idle"}
		f.panes.tails["p1"] = "waiting for input"
		return f, src
	}

	// The gate shape: idle, no report, known worktree and start.
	f, src := newF()
	res := f.tick(t)
	if len(src.calls) != 1 || src.calls[0] != (providerCall{harness: "pi", seat: "code-writer", dir: "/wt/T-1", since: started, runID: 1}) {
		t.Fatalf("calls = %+v, want one with the run's harness, seat, worktree, start and run id", src.calls)
	}
	if got := res.Runs[0].ProviderError; got != "usage_limit_reached" {
		t.Fatalf("ProviderError = %q, want the label", got)
	}

	// A working pane is not read.
	f, src = newF()
	f.panes.states["p1"] = loop.PaneState{Exists: true, HasAgent: true, Status: "working"}
	res = f.tick(t)
	if len(src.calls) != 0 || res.Runs[0].ProviderError != "" {
		t.Fatalf("working run: calls = %+v ProviderError = %q, want none", src.calls, res.Runs[0].ProviderError)
	}

	// A filed report is not read.
	f, src = newF()
	f.reports.filed[reportKey("T-1", "")] = true
	res = f.tick(t)
	if len(src.calls) != 0 || res.Runs[0].ProviderError != "" {
		t.Fatalf("filed report: calls = %+v ProviderError = %q, want none", src.calls, res.Runs[0].ProviderError)
	}

	// An unknown start is not read.
	f, src = newF()
	f.runs.infos[0].Started = time.Time{}
	res = f.tick(t)
	if len(src.calls) != 0 || res.Runs[0].ProviderError != "" {
		t.Fatalf("zero start: calls = %+v ProviderError = %q, want none", src.calls, res.Runs[0].ProviderError)
	}

	// An answer of false (transient error, failed read, unsupported harness)
	// leaves the run unmarked.
	f, src = newF()
	src.blocked = false
	src.label = ""
	res = f.tick(t)
	if len(src.calls) != 1 || res.Runs[0].ProviderError != "" {
		t.Fatalf("false answer: calls = %+v ProviderError = %q, want one call and no mark", src.calls, res.Runs[0].ProviderError)
	}
}
