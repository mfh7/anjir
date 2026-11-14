package flow

import (
	"context"
	"errors"
	"testing"
)

// landingSnapshot records the task's stored diffstat at the moment Land is
// called, through the fake's onLand hook.
func landingSnapshot(e env, seen *[]string) {
	e.git.onLand = func() {
		tasks, err := e.led.Tasks()
		if err != nil || len(tasks) != 1 {
			*seen = append(*seen, "ledger read failed")
			return
		}
		*seen = append(*seen, tasks[0].Diffstat)
	}
}

const fakeStat = " marker.txt | 1 +\n 1 file changed, 1 insertion(+)"

// TestDiffstatStoredBeforeLanding pins that flow records the branch's diffstat
// before Land, so the ledger holds it even when the branch is gone later.
func TestDiffstatStoredBeforeLanding(t *testing.T) {
	e := newEnv(t)
	e.git.stat = fakeStat
	e.herdr.onRun = e.workerReports("did the thing")
	var seen []string
	landingSnapshot(e, &seen)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(seen) != 1 || seen[0] != fakeStat {
		t.Fatalf("diffstat at Land = %q, want the stored diffstat", seen)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != fakeStat {
		t.Fatalf("stored diffstat = %q, %v", task.Diffstat, err)
	}
}

// TestDiffstatStoredBeforeLandingReviewed pins the same order in the reviewed
// tier, where the review runs between the tests and the landing.
func TestDiffstatStoredBeforeLandingReviewed(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.git.stat = fakeStat
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	var seen []string
	landingSnapshot(e, &seen)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(seen) != 1 || seen[0] != fakeStat {
		t.Fatalf("diffstat at Land = %q, want the stored diffstat", seen)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict", "merge")
}

// TestDiffstatErrorStillLands pins that a failing diffstat records nothing
// and does not stop the landing.
func TestDiffstatErrorStillLands(t *testing.T) {
	e := newEnv(t)
	e.git.statErr = errors.New("git diff failed")
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if e.git.diffstats != 1 {
		t.Fatalf("DiffStat calls = %d, want 1", e.git.diffstats)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != "" {
		t.Fatalf("stored diffstat = %q, %v; want none", task.Diffstat, err)
	}
}
