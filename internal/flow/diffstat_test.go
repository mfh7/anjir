package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/report"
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

// TestDiffstatErrorStopsOutside pins that a failing empty-diff read stops the
// task outside with the read named, before any landing, and stores nothing.
func TestDiffstatErrorStopsOutside(t *testing.T) {
	e := newEnv(t)
	e.git.statErr = errors.New("git diff failed")
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil || !strings.Contains(err.Error(), "the empty-diff read failed: git diff failed") {
		t.Fatalf("Run = %v, want the empty-diff read stop", err)
	}
	if e.git.diffstats != 1 {
		t.Fatalf("DiffStat calls = %d, want 1", e.git.diffstats)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want no landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != "" {
		t.Fatalf("stored diffstat = %q, %v; want none", task.Diffstat, err)
	}
}

// TestRecordDiffstatAppendsPackageLines: the stored diffstat holds the
// diffstat and then the package line block.
func TestRecordDiffstatAppendsPackageLines(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxPackageLines = 400
	e.git.stat = fakeStat
	e.git.pkgs = []gitx.PackageLines{{Dir: "internal/app", Before: 5720, After: 5760}}
	e.herdr.onRun = e.workerReports("did the thing")
	var seen []string
	landingSnapshot(e, &seen)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := fakeStat + "\n" + report.PackageLinesBlock(e.git.pkgs)
	if len(seen) != 1 || seen[0] != want {
		t.Fatalf("diffstat at Land = %q, want %q", seen, want)
	}
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != want {
		t.Fatalf("stored diffstat = %q, %v; want %q", task.Diffstat, err, want)
	}
}

// TestPackageLinesErrorStillLands: a failing package count stores the
// diffstat plus one "unavailable" line and does not stop the landing.
func TestPackageLinesErrorStillLands(t *testing.T) {
	e := newEnv(t)
	e.git.stat = fakeStat
	e.git.pkgErr = errors.New("git grep failed")
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	want := fakeStat + "\nPackage lines: unavailable (git grep failed)"
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != want {
		t.Fatalf("stored diffstat = %q, %v; want %q", task.Diffstat, err, want)
	}
	wantStatus(t, e.led, id, "done")
}

// TestReviewDiffstatShowsPackageLines: the reviewer's prompt carries the
// package line block after the diffstat.
func TestReviewDiffstatShowsPackageLines(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxPackageLines = 400
	withOther(&e)
	e.git.stat = fakeStat
	e.git.pkgs = []gitx.PackageLines{{Dir: "internal/app", Before: 5720, After: 5760}}
	var reviewerArgv []string
	route := routeRuns(e, e.workerReports("did it"), okVerdict)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerArgv = argv
		}
		route(dir, argv)
	}

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if reviewerArgv == nil {
		t.Fatal("reviewer was not launched")
	}
	prompt := reviewerArgv[len(reviewerArgv)-1]
	if !strings.Contains(prompt, report.PackageLinesBlock(e.git.pkgs)) {
		t.Fatalf("reviewer prompt lacks the package block:\n%s", prompt)
	}
}

// TestDiffstatUsesProjectPackageLimit: the stored block marks packages at the
// project's own package limit, not at the default signal.
func TestDiffstatUsesProjectPackageLimit(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxPackageLines = 250
	e.git.stat = fakeStat
	e.git.pkgs = []gitx.PackageLines{{Dir: "internal/big", Before: 200, After: 300}}
	e.herdr.onRun = e.workerReports("did the thing")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatalf("Task: %v", err)
	}
	if !strings.Contains(task.Diffstat, "* = over ~250, ask whether it holds more than one job") {
		t.Errorf("stored diffstat lacks the ~250 header:\n%s", task.Diffstat)
	}
	if !strings.Contains(task.Diffstat, "  internal/big 200 -> 300 *\n") {
		t.Errorf("stored diffstat does not mark the package over 250:\n%s", task.Diffstat)
	}
}

// testKinds is a comparable FileKinds value a test can compare by identity.
type testKinds struct{ name string }

func (testKinds) IsSource(string) bool { return true }
func (testKinds) IsTest(string) bool   { return false }

// TestDiffstatPassesProjectKinds: recordDiffstat and reviewDiffstat hand the
// kinds they are given to the Git port.
func TestDiffstatPassesProjectKinds(t *testing.T) {
	e := newEnv(t)
	e.git.stat = fakeStat
	kinds := testKinds{name: "project"}
	if err := e.deps.recordDiffstat("T-1", e.repo, "main", "ticket", kinds); err != nil {
		t.Fatalf("recordDiffstat: %v", err)
	}
	e.deps.reviewDiffstat(e.repo, "main", kinds)
	if len(e.git.pkgKinds) != 2 {
		t.Fatalf("PackageLines calls = %d, want 2", len(e.git.pkgKinds))
	}
	for i, got := range e.git.pkgKinds {
		if got != kinds {
			t.Errorf("call %d kinds = %#v, want %#v", i+1, got, kinds)
		}
	}
}
