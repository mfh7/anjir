package loop

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// steppingClock is a Clock the test moves by hand.
type steppingClock struct{ at time.Time }

func (c *steppingClock) Now() time.Time { return c.at }

// filedWorld is the fixture of the report-file tests: a real ledger, a real
// inbox directory, one running run and one pane state the test fixes.
type filedWorld struct {
	t      *testing.T
	l      *ledger.Ledger
	dir    string
	panes  stubPanes
	clock  *steppingClock
	obs    *Observer
	run    int64
	task   string
	start  time.Time
	stall  time.Duration
	folder string
}

// newFiledWorld starts one run of role in a temp ledger and an inbox folder
// for the task, and builds the observer over them.
func newFiledWorld(t *testing.T, role string) *filedWorld {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	task, err := l.NewTask("watch", "one-shot", "")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	runID, err := l.StartRun(task, role, "pi", "m", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	runs, err := l.RunningRuns()
	if err != nil || len(runs) != 1 {
		t.Fatalf("RunningRuns = %+v, %v, want one", runs, err)
	}
	dir := t.TempDir()
	folder := filepath.Join(dir, task)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// The agent finished (done): row c is the "done without report" row of the
	// dry-run bug, and row e (an idle writer with a report) does not apply.
	panes := stubPanes{state: PaneState{Exists: true, HasAgent: true, Status: "done"}}
	clock := &steppingClock{at: runs[0].Started.Add(time.Minute)}
	w := &filedWorld{
		t: t, l: l, dir: dir, panes: panes, clock: clock, run: runID, task: task,
		start: runs[0].Started, stall: time.Minute, folder: folder,
	}
	w.obs = NewObserver(
		ledgerRuns{l: l}, panes, inboxReports{dir: dir}, ledgerTasks{l: l}, ledgerEvents{l: l},
		managerPane{l: l, panes: panes, key: testManagerKey}, clock, w.stall,
	).WithRoles("code-writer", "code-reviewer")
	return w
}

// write puts one file in the task's inbox folder.
func (w *filedWorld) write(name string) {
	w.t.Helper()
	if err := os.WriteFile(filepath.Join(w.folder, name), []byte("done"), 0o644); err != nil {
		w.t.Fatalf("WriteFile: %v", err)
	}
}

// consume renames a report to the name the flow leaves after it reads it.
func (w *filedWorld) consume(from, to string) {
	w.t.Helper()
	if err := os.Rename(filepath.Join(w.folder, from), filepath.Join(w.folder, to)); err != nil {
		w.t.Fatalf("Rename: %v", err)
	}
}

// stallTicks runs one tick that sees the run, then one tick after the pane has
// been idle for longer than StallAfter, and returns the evaluated actions of
// the second tick. The first tick only starts the observer's silence clock.
func (w *filedWorld) stallTicks() []watchdog.Action {
	w.t.Helper()
	if _, err := w.obs.Tick(context.Background()); err != nil {
		w.t.Fatalf("first Tick: %v", err)
	}
	w.clock.at = w.clock.at.Add(w.stall + 30*time.Second)
	res, err := w.obs.Tick(context.Background())
	if err != nil {
		w.t.Fatalf("second Tick: %v", err)
	}
	if len(res.Runs) != 1 {
		w.t.Fatalf("runs = %+v, want one", res.Runs)
	}
	return watchdog.Evaluate(res.Input)
}

// wantNoAction fails unless the actions are empty.
func wantNoAction(t *testing.T, actions []watchdog.Action) {
	t.Helper()
	if len(actions) != 0 {
		t.Fatalf("actions = %+v, want none", actions)
	}
}

// wantNudge fails unless the actions are exactly one nudge of the run.
func wantNudge(t *testing.T, actions []watchdog.Action) {
	t.Helper()
	if len(actions) != 1 || actions[0].Kind != "nudge" {
		t.Fatalf("actions = %+v, want one nudge", actions)
	}
}

// TestConsumedReportQuietsTheIdleWriter is the bug of the first dry run: the
// flow consumed the writer's report (.read) and the watchdog escalated the
// run as "done without report". A consumed report of this run counts, so an
// idle pane longer than StallAfter gives no nudge and no escalate.
func TestConsumedReportQuietsTheIdleWriter(t *testing.T) {
	w := newFiledWorld(t, "code-writer")
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	w.write(stamp + ".txt")
	w.consume(stamp+".txt", stamp+".read")
	wantNoAction(t, w.stallTicks())
}

// TestUnconsumedReportCountsToo: a report the flow has not read yet counts as
// well.
func TestUnconsumedReportCountsToo(t *testing.T) {
	w := newFiledWorld(t, "code-writer")
	w.write(strconv.FormatInt(time.Now().UnixNano(), 10) + ".txt")
	wantNoAction(t, w.stallTicks())
}

// TestOldConsumedReportDoesNotCount: a consumed report of an earlier attempt
// has a stamp before this run started, so it says nothing about this run and
// the idle pane without a report is nudged.
func TestOldConsumedReportDoesNotCount(t *testing.T) {
	w := newFiledWorld(t, "code-writer")
	w.write(strconv.FormatInt(w.start.Add(-time.Minute).UnixNano(), 10) + ".read")
	wantNudge(t, w.stallTicks())
}

// TestUnparsableReportNameIsIgnored: a name without a stamp is not a report.
func TestUnparsableReportNameIsIgnored(t *testing.T) {
	w := newFiledWorld(t, "code-writer")
	w.write("report.txt")
	w.write("abc.read")
	wantNudge(t, w.stallTicks())
}

// TestConsumedReviewerReportQuietsTheIdleReviewer: the same rule for the
// reviewer role, whose report is tagged "reviewer".
func TestConsumedReviewerReportQuietsTheIdleReviewer(t *testing.T) {
	w := newFiledWorld(t, "code-reviewer")
	stamp := strconv.FormatInt(time.Now().UnixNano(), 10)
	w.write(stamp + ".reviewer.txt")
	w.consume(stamp+".reviewer.txt", stamp+".reviewer.read")
	wantNoAction(t, w.stallTicks())
}

// TestWriterReportDoesNotCountForTheReviewer: the roles never mix, so a
// consumed worker report leaves the idle reviewer without a report.
func TestWriterReportDoesNotCountForTheReviewer(t *testing.T) {
	w := newFiledWorld(t, "code-reviewer")
	w.write(strconv.FormatInt(time.Now().UnixNano(), 10) + ".read")
	wantNudge(t, w.stallTicks())
}

// TestBriefWriterRunUsesWorkerReport pins the watchdog's mapping of a
// brief-writer run to the worker report: a brief-writer run is no reviewer
// seat, so only the worker report counts for it. A report tagged with its own
// role leaves the idle pane without a report, and the worker report quiets it.
func TestBriefWriterRunUsesWorkerReport(t *testing.T) {
	w := newFiledWorld(t, "brief-writer")
	w.write(strconv.FormatInt(w.start.UnixNano(), 10) + ".brief-writer.txt")
	wantNudge(t, w.stallTicks())

	w = newFiledWorld(t, "brief-writer")
	w.write(strconv.FormatInt(w.start.UnixNano(), 10) + ".txt")
	wantNoAction(t, w.stallTicks())
}
