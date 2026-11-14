package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// orderOf returns the index of the first entry of the call log equal to want,
// or -1 when the call was never made.
func orderOf(log []string, want string) int {
	for i, entry := range log {
		if entry == want {
			return i
		}
	}
	return -1
}

// wantLabelBeforeRun fails unless the pane was created, then labeled, then
// given its command, in that order.
func wantLabelBeforeRun(t *testing.T, f *fakeHerdr, pane, label string) {
	t.Helper()
	created := orderOf(f.order, "new "+pane)
	labeled := orderOf(f.order, "rename "+pane+" "+label)
	ran := orderOf(f.order, "run "+pane)
	if created < 0 || labeled < 0 || ran < 0 {
		t.Fatalf("order = %v, want new, rename and run for %s", f.order, pane)
	}
	if !(created < labeled && labeled < ran) {
		t.Fatalf("order = %v, want new %s before rename %q before run", f.order, pane, label)
	}
}

// wantRenames fails unless the fake recorded exactly the given renames.
func wantRenames(t *testing.T, f *fakeHerdr, want ...renameCall) {
	t.Helper()
	if len(f.renames) != len(want) {
		t.Fatalf("renames = %v, want %v", f.renames, want)
	}
	for i := range want {
		if f.renames[i] != want[i] {
			t.Fatalf("rename %d = %v, want %v", i, f.renames[i], want[i])
		}
	}
}

// warningsOf returns the warning lines recorded for a task.
func warningsOf(t *testing.T, e env, id string) []string {
	t.Helper()
	var out []string
	for _, line := range eventLines(t, e.led, id, "watchdog") {
		if strings.HasPrefix(line, "warning:") {
			out = append(out, line)
		}
	}
	return out
}

// TestWriterPaneLabeledBeforeItsCommand: the worker pane is named "T-n
// code-writer" right after it is created and before the agent command is
// typed into it.
func TestWriterPaneLabeledBeforeItsCommand(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantRenames(t, e.herdr, renameCall{pane: "pane-1", label: id + " code-writer"})
	wantLabelBeforeRun(t, e.herdr, "pane-1", id+" code-writer")
	if warnings := warningsOf(t, e, id); len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none on a good rename", warnings)
	}
}

// TestReviewerPaneLabeledBeforeItsCommand: the reviewer pane is named "T-n
// code-reviewer" before its command runs, and the writer keeps its own label.
func TestReviewerPaneLabeledBeforeItsCommand(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantRenames(t, e.herdr,
		renameCall{pane: "pane-1", label: id + " code-writer"},
		renameCall{pane: "pane-2", label: id + " code-reviewer"},
	)
	wantLabelBeforeRun(t, e.herdr, "pane-2", id+" code-reviewer")
}

// TestRelaunchedPaneKeepsTheLabel: when the first worker pane never shows an
// agent, the new pane gets the label of the one it replaces.
func TestRelaunchedPaneKeepsTheLabel(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("herdr: agent_not_found")
		}
		return nil
	}
	e.herdr.onRun = e.workerReports("did it after the relaunch")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantRenames(t, e.herdr,
		renameCall{pane: "pane-1", label: id + " code-writer"},
		renameCall{pane: "pane-2", label: id + " code-writer"},
	)
	wantLabelBeforeRun(t, e.herdr, "pane-2", id+" code-writer")
}

// TestFailingRenameWarnsOnceAndTheTaskRuns: herdr refuses the label. The task
// still starts and its worker command still runs, exactly one warning is
// recorded, and the task is not failed.
func TestFailingRenameWarnsOnceAndTheTaskRuns(t *testing.T) {
	e := newEnv(t)
	e.herdr.renameErr = errors.New("herdr: pane not found")
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.runs != 1 {
		t.Fatalf("worker commands run = %d, want 1", e.herdr.runs)
	}
	wantEvents(t, e.led, id, "tier", "watchdog", "dispatch", "report", "test", "merge")
	warnings := warningsOf(t, e, id)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "herdr: pane not found") {
		t.Fatalf("warnings = %v, want exactly one naming the rename error", warnings)
	}
	if got := eventLines(t, e.led, id, "escalate"); len(got) != 0 {
		t.Fatalf("escalate events = %v, want none", got)
	}
}

// TestFailingRenameOnRelaunchWarnsOnce: the first pane is labeled, the
// relaunched pane's rename fails. The relaunch still starts the agent and the
// task still finishes, with one warning for that pane.
func TestFailingRenameOnRelaunchWarnsOnce(t *testing.T) {
	e := newEnv(t)
	e.deps.WorkerTimeout = 50 * time.Millisecond
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return errors.New("herdr: agent_not_found")
		}
		return nil
	}
	e.herdr.onRun = e.workerReports("did it after the relaunch")
	// Only the second rename (the relaunched pane) fails.
	e.herdr.renameFails = func(n int) error {
		if n == 2 {
			return errors.New("herdr: pane gone")
		}
		return nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if warnings := warningsOf(t, e, id); len(warnings) != 1 {
		t.Fatalf("warnings = %v, want exactly one", warnings)
	}
}

// TestSpecSeatPanesAreLabeled: each spec-tier agent pane takes its seat name
// as its label: "T-n spec-writer", then "T-n plan-writer".
func TestSpecSeatPanesAreLabeled(t *testing.T) {
	f := newSpecFixture(t)
	f.agents(t, map[int]string{1: "# Spec\n\nmake it work\n", 2: twoTickets}, map[int]bool{1: true, 2: true})

	if _, err := f.e.deps.specPhase(context.Background(), f.st); err != nil {
		t.Fatalf("specPhase: %v", err)
	}
	wantRenames(t, f.e.herdr,
		renameCall{pane: "pane-1", label: f.st.id + " spec-writer"},
		renameCall{pane: "pane-2", label: f.st.id + " plan-writer"},
	)
	wantLabelBeforeRun(t, f.e.herdr, "pane-1", f.st.id+" spec-writer")
	wantLabelBeforeRun(t, f.e.herdr, "pane-2", f.st.id+" plan-writer")
}
