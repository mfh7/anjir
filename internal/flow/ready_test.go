package flow

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/report"
)

// readyLine is the merge event line of a task verified on sha.
func readyLine(sha string) string {
	return "ready: verified " + sha + ", waits for a clean checkout"
}

// mergeLines returns the task's merge event lines.
func mergeLines(t *testing.T, e env, id string) []string {
	t.Helper()
	return eventLines(t, e.led, id, "merge")
}

// TestReadyHasTheSquashEventKinds pins that an apply-mode run to ready records
// the same event kind sequence as the squash run of the same request.
func TestReadyHasTheSquashEventKinds(t *testing.T) {
	squash := newEnv(t)
	squash.herdr.onRun = squash.workerReports("did the thing")
	squashID, err := Run(context.Background(), squash.deps, squash.repo, squash.project, applyReq())
	if err != nil {
		t.Fatalf("squash Run: %v", err)
	}
	e, _ := applyEnv(t, "keep.txt")
	applyID, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("apply Run: %v", err)
	}
	if got, want := kinds(t, e.led, applyID), kinds(t, squash.led, squashID); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("apply kinds = %v, want the squash kinds %v", got, want)
	}
	wantStatus(t, e.led, applyID, "ready")
}

// TestReviewedRunGoesReady: a reviewed task whose verification passed ends
// ready with the verified sha of its checkpoint.
func TestReviewedRunGoesReady(t *testing.T) {
	e, _ := applyEnv(t, "keep.txt")
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	lines := mergeLines(t, e, id)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "ready: verified ") {
		t.Fatalf("merge events = %q, want one ready line", lines)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want no landing", e.git.landed)
	}
}

// TestReadyKeepsThePaneUnderKeepPanes: --keep-panes leaves the writer's pane
// open at the ready stage too.
func TestReadyKeepsThePaneUnderKeepPanes(t *testing.T) {
	e, _ := applyEnv(t, "keep.txt")
	e.deps.KeepPanes = true
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	if len(e.herdr.closed) != 0 {
		t.Fatalf("closed panes = %v, want none", e.herdr.closed)
	}
}

// TestReadyStoresTheDiffstat: the diffstat of the branch against the base is
// stored, as on a squash land.
func TestReadyStoresTheDiffstat(t *testing.T) {
	e, _ := applyEnv(t, "keep.txt")
	e.git.stat = "1 file changed"
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	task, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Diffstat != "1 file changed" {
		t.Fatalf("diffstat = %q, want the stored stat", task.Diffstat)
	}
}

// TestReadyStopsOnAFailedDiffstat: a git diffstat failure stops the task
// outside with the read named, before the task goes ready, and stores nothing.
func TestReadyStopsOnAFailedDiffstat(t *testing.T) {
	e, _ := applyEnv(t, "keep.txt")
	e.git.statErr = errors.New("git diff exploded")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil || !strings.Contains(err.Error(), "the empty-diff read failed: git diff exploded") {
		t.Fatalf("Run = %v, want the empty-diff read stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	wantCause(t, e.led, id, causeOutside)
	if lines := mergeLines(t, e, id); len(lines) != 0 {
		t.Fatalf("merge events = %q, want no ready line", lines)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want none", e.git.landed)
	}
	task, err := e.led.Task(id)
	if err != nil || task.Diffstat != "" {
		t.Fatalf("diffstat = %q, %v; want none", task.Diffstat, err)
	}
}

// movedTipGit flips the task branch's tip after the checks recorded it, as a
// force-push between the test and the land would.
type movedTipGit struct {
	*applyGit
	headCalls int
}

func (g *movedTipGit) Head(_, branch string) (string, error) {
	g.headCalls++
	if branch == "main" {
		return g.baseSHA, nil
	}
	if g.headCalls >= 4 {
		return applySHA("z"), nil
	}
	return g.headSHA, nil
}

// TestReadyStopsWhenTheVerifiedShaMoved: a checkpoint sha that is not the
// branch tip stops the task instead of going ready.
func TestReadyStopsWhenTheVerifiedShaMoved(t *testing.T) {
	e, g := applyEnv(t)
	e.deps.Git = &movedTipGit{applyGit: g}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil {
		t.Fatal("Run succeeded, want the verified-sha refusal")
	}
	want := "apply refused: branch tip " + applySHA("z") + " differs from the verified sha " + applySHA("a")
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if lines := mergeLines(t, e, id); len(lines) != 0 {
		t.Fatalf("merge events = %q, want none", lines)
	}
}

// The same shape over a continue is refused at plan time, before the ready
// stage: the plan compares the last checkpoint with the tip.
func TestReadyContinueRefusesAMovedCheckpoint(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedTestedApplyTask(t, e)
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: applySHA("c"), Harness: "fake"})
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil {
		t.Fatal("Continue succeeded, want the verified-sha refusal")
	}
	want := "continue refused: the branch tip sha-1 differs from the last checkpoint's sha " + applySHA("c")
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if lines := mergeLines(t, e, id); len(lines) != 0 {
		t.Fatalf("merge events = %q, want none", lines)
	}
}

// TestReadyStopsOnAStolenPath: a path that was clean at start, belongs to the
// task's own change and is dirty in the main checkout stops the task at the
// ready stage, named as the checkout guard names it.
func TestReadyStopsOnAStolenPath(t *testing.T) {
	e, g := applyEnv(t)
	g.mainDirty = dirtySeq(nil, []string{"stolen.txt"}, []string{"stolen.txt"})
	id, err := Run(context.Background(), e.deps, e.repo, e.project, applyReq())
	if err == nil {
		t.Fatal("Run succeeded, want the stolen-path stop")
	}
	want := "the main checkout changed during the run: stolen.txt"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if lines := mergeLines(t, e, id); len(lines) != 0 {
		t.Fatalf("merge events = %q, want none", lines)
	}
}

// eventRecords returns every event of the task as "kind line", so a test can
// compare the whole event history across a call.
func eventRecords(t *testing.T, e env, id string) []string {
	t.Helper()
	events, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]string, 0, len(events))
	for _, ev := range events {
		out = append(out, ev.Kind+" "+ev.Line)
	}
	return out
}

// noCloseHerdr lets every pane call through to the fake except ClosePane,
// which fails the test: at the crash boundary the pane is already gone and
// the ready stage must not try to close it again.
type noCloseHerdr struct {
	*fakeHerdr
	t *testing.T
}

func (h noCloseHerdr) ClosePane(_ context.Context, pane string) error {
	h.t.Errorf("ClosePane(%s) at the ready stage after the pane is gone", pane)
	return fmt.Errorf("pane %s is gone", pane)
}

// reportAtBranchRead is a fake Git that files the writer's report at the base
// read a resume makes after its plan and before its wait for the report: the
// plan must see no report yet, and this delivers the report deterministically
// before the wait begins.
type reportAtBranchRead struct {
	*fakeGit
	e    env
	id   string
	text string
	done bool
}

func (g *reportAtBranchRead) CurrentBranch(repo string) (string, error) {
	if !g.done {
		g.done = true
		if err := report.Write(g.e.reportDir, g.id, "", g.text); err != nil {
			return "", err
		}
	}
	return g.fakeGit.CurrentBranch(repo)
}

// TestReadyResumeOfAWorkingTask: a working task whose client died after its
// writer's report was filed resumes straight to ready.
func TestReadyResumeOfAWorkingTask(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	e.project.BaseBranch = "" // the base read is the hook that files the report
	deadClient(&e)
	id := seedResume(t, e, "working")
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	e.deps.Git = &reportAtBranchRead{fakeGit: e.git, e: e, id: id, text: "did the thing"}
	if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	if lines := mergeLines(t, e, id); len(lines) != 1 || lines[0] != readyLine("sha-1") {
		t.Fatalf("merge events = %q, want exactly %q", lines, readyLine("sha-1"))
	}
}

// seedCrashedReadyEvent leaves a working task whose client is dead, whose
// checks passed and whose ready merge event is already written: the crash
// shape between the event and the status change. The writer's run has ended
// and its report is filed, the way the real boundary looks: nothing is still
// running and no new report can appear.
func seedCrashedReadyEvent(t *testing.T, e env, id, line string) {
	t.Helper()
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	runID, err := e.led.StartRun(id, seatWriter, "fake", "model-a", "pane-1", "Sule")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := e.led.EndRun(runID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := report.Write(e.reportDir, id, "", "did the thing"); err != nil {
		t.Fatalf("write the writer's report: %v", err)
	}
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := e.led.AddEvent(id, "merge", line); err != nil {
		t.Fatalf("AddEvent merge: %v", err)
	}
}

// TestReadyContinueAfterACrashBetweenEventAndStatus: the crash shape at the
// real boundary, taken over by a continue's crash plan. The pane herdr knew
// is gone, so a second ClosePane would be an error; the task ends ready with
// exactly one ready event, no close and no new run.
func TestReadyContinueAfterACrashBetweenEventAndStatus(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	e.deps.ClientAlive = func(int) bool { return false }
	e.herdr.paneGone = true
	e.deps.Herdr = noCloseHerdr{fakeHerdr: e.herdr, t: t}
	id := seedTestedApplyTask(t, e)
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	seedCrashedReadyEvent(t, e, id, readyLine("sha-1"))

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	if lines := mergeLines(t, e, id); len(lines) != 1 || lines[0] != readyLine("sha-1") {
		t.Fatalf("merge events = %q, want exactly one %q", lines, readyLine("sha-1"))
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "done" {
		t.Fatalf("runs = %+v, want the ended writer run only", runs)
	}
	if len(e.herdr.closed) != 0 {
		t.Fatalf("closed panes = %v, want none at the gone-pane boundary", e.herdr.closed)
	}
}

// TestReadyResumeRefusedAfterACrashBetweenEventAndStatus: at the same boundary
// a resume has no running run to reattach to, so it refuses with one line,
// records its one escalate event, and changes nothing else: the non-refusal
// events, the client pid, the runs, the pane and the worktree stay as they
// were. A second identical refusal writes no second escalate event.
func TestReadyResumeRefusedAfterACrashBetweenEventAndStatus(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	deadClient(&e)
	e.herdr.paneGone = true
	e.deps.Herdr = noCloseHerdr{fakeHerdr: e.herdr, t: t}
	id := seedTestedApplyTask(t, e)
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	seedCrashedReadyEvent(t, e, id, readyLine("sha-1"))
	before := eventRecords(t, e, id)

	refuse := func() {
		t.Helper()
		if _, err := Resume(context.Background(), e.deps, e.repo, e.project, id); err == nil {
			t.Fatal("Resume succeeded; want the no-running-run refusal")
		} else if !strings.Contains(err.Error(), "no running run") {
			t.Fatalf("err = %q, want the no-running-run refusal", err)
		}
	}
	refuse()
	refuse()
	wantStatus(t, e.led, id, "working")
	if pid, ok, err := e.led.ClientPID(id); err != nil || !ok || pid != 4242 {
		t.Fatalf("client pid = %d, %v, %v; want it unchanged", pid, ok, err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "done" {
		t.Fatalf("runs = %+v, want the ended writer run only", runs)
	}
	if _, err := os.Stat(resumeDir(e)); err != nil {
		t.Fatalf("worktree %s is gone, want it kept: %v", resumeDir(e), err)
	}
	if len(e.herdr.closed) != 0 {
		t.Fatalf("closed panes = %v, want none", e.herdr.closed)
	}
	after := eventRecords(t, e, id)
	var escalates, nonRefusal []string
	for _, rec := range after {
		if strings.HasPrefix(rec, "escalate ") {
			escalates = append(escalates, rec)
		} else {
			nonRefusal = append(nonRefusal, rec)
		}
	}
	if len(escalates) != 1 {
		t.Fatalf("escalate events = %q, want exactly one after two refusals", escalates)
	}
	if strings.Join(nonRefusal, "\n") != strings.Join(before, "\n") {
		t.Fatalf("non-refusal events changed:\nbefore %q\nafter  %q", before, nonRefusal)
	}
}

// TestReadyEventWithADifferentShaIsNotTakenAsDone: a ready event naming another
// sha is stale; the guard and the sha rule decide as for a fresh run, and the
// correct ready line is recorded beside the stale one.
func TestReadyEventWithADifferentShaIsNotTakenAsDone(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedTestedApplyTask(t, e)
	if err := writeApplyStart(e.reportDir, id, applySHA("a"), nil); err != nil {
		t.Fatal(err)
	}
	stale := readyLine(applySHA("f"))
	if err := e.led.AddEvent(id, "merge", stale); err != nil {
		t.Fatal(err)
	}

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	lines := mergeLines(t, e, id)
	if len(lines) != 2 || lines[0] != stale || lines[1] != readyLine("sha-1") {
		t.Fatalf("merge events = %q, want the stale line then %q", lines, readyLine("sha-1"))
	}
}

// TestResumeOnReadyIsRefused: a resume refuses a ready task with the status
// line, as it refuses every status that is not working or review.
func TestResumeOnReadyIsRefused(t *testing.T) {
	e := newEnv(t)
	id := seedResume(t, e, "ready")
	_, err := Resume(context.Background(), e.deps, e.repo, e.project, id)
	if err == nil || !strings.Contains(err.Error(), `task status "ready" is not working or review`) {
		t.Fatalf("Resume err = %v, want the status refusal", err)
	}
}

// TestReadySpecParentStopsWithTicketsLeft: in apply mode a parent whose child
// goes ready stops when tickets remain, and the stop says why.
func TestReadySpecParentStopsWithTicketsLeft(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", abTickets)
	s.e.project.Land.Mode = config.LandApply
	s.e.git.headFn = func(int) string { return applySHA("a") }
	e := s.e

	_, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err == nil {
		t.Fatal("Run succeeded, want the ready-child stop")
	}
	want := "child a (T-2) is ready to apply; the next ticket builds on it and it is not on main until it is applied, so the parent stops: apply T-2, then run the rest (b)"
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %q, want it to contain %q", err, want)
	}
	wantStatus(t, e.led, "T-1", "stopped")
	wantStatus(t, e.led, "T-2", "ready")
	if _, err := e.led.Task("T-3"); err == nil {
		t.Fatal("child b started; want it not dispatched")
	}
	reports := strings.Join(eventLines(t, e.led, "T-1", "report"), "\n")
	if !strings.Contains(reports, "child a T-2 ready") || strings.Contains(reports, "child b") {
		t.Fatalf("report events = %q, want child a ready and nothing for b", reports)
	}
	dispatch := strings.Join(eventLines(t, e.led, "T-1", "dispatch"), "\n")
	if !strings.Contains(dispatch, "not run: b") {
		t.Fatalf("dispatch events = %q, want the not-run line", dispatch)
	}
	if causes := eventLines(t, e.led, "T-1", "cause"); len(causes) == 0 || causes[len(causes)-1] != "unset" {
		t.Fatalf("cause events = %q, want unset", causes)
	}
}

// TestReadySpecParentDoneWhenTheReadyChildWasLast: a parent whose only ticket
// went ready is done, and its report names the child ready.
func TestReadySpecParentDoneWhenTheReadyChildWasLast(t *testing.T) {
	s := newSpecRun(t, "# Spec\n\nbuild it\n", singleTicket)
	s.e.project.Land.Mode = config.LandApply
	s.e.git.headFn = func(int) string { return applySHA("a") }
	e := s.e

	id, err := Run(context.Background(), e.deps, e.repo, e.project, specReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	wantStatus(t, e.led, "T-2", "ready")
	reports := strings.Join(eventLines(t, e.led, id, "report"), "\n")
	if !strings.Contains(reports, "child a T-2 ready") {
		t.Fatalf("report events = %q, want child a ready", reports)
	}
}

// abTickets is a plan of a and b, b blocked by a.
const abTickets = `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
blocks = ["b"]

[[ticket]]
id = "b"
title = "B"
prompt = "do b"
`

// singleTicket is a plan with a single ticket.
const singleTicket = `[[ticket]]
id = "a"
title = "A"
prompt = "do a"
`

// TestEmptyDiffStopsTask: an ordinary task whose branch diff against its base
// is empty stops before it goes ready or lands in every mode: the reason is the
// empty-diff stop, the cause is unset, no ready or landed event is recorded, no
// diffstat is stored, the pane closes and the worktree and branch are kept.
func TestEmptyDiffStopsTask(t *testing.T) {
	modes := []struct {
		name string
		stat string
		mode string
	}{
		{name: "held", mode: "held"},
		{name: "held whitespace stat", stat: "  \n\t\n", mode: "held"},
		{name: "apply", mode: "apply"},
		{name: "squash", mode: "squash"},
	}
	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			var e env
			req := applyReq()
			switch tc.mode {
			case "held":
				e = newEnv(t)
				e.herdr.onRun = e.workerReports("did the thing")
				req.Hold = true
			case "apply":
				e, _ = applyEnv(t, "keep.txt")
			default:
				e = newEnv(t)
				e.herdr.onRun = e.workerReports("did the thing")
			}
			e.git.stat = tc.stat

			id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
			if err == nil || !strings.Contains(err.Error(), "task "+id+" stopped: empty diff: the worker changed no file") {
				t.Fatalf("Run = %v, want the empty-diff stop", err)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeUnset)
			wantEsc := "empty diff: the worker changed no file; worktree kept at " + filepath.Join(e.project.WorktreesDir, id)
			if esc := eventLines(t, e.led, id, "escalate"); len(esc) != 1 || esc[0] != wantEsc {
				t.Fatalf("escalate events = %q, want [%s]", esc, wantEsc)
			}
			if lines := mergeLines(t, e, id); len(lines) != 0 {
				t.Fatalf("merge events = %q, want none", lines)
			}
			if len(e.git.landed) != 0 || len(e.git.landAdds) != 0 {
				t.Fatalf("landed %v, land worktrees %v; want none", e.git.landed, e.git.landAdds)
			}
			task, err := e.led.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			if task.Diffstat != "" {
				t.Fatalf("stored diffstat = %q, want none", task.Diffstat)
			}
			if task.Branch == "" {
				t.Fatal("task branch gone, want it kept")
			}
			dir := filepath.Join(e.project.WorktreesDir, id)
			if _, err := os.Stat(dir); err != nil {
				t.Fatalf("worktree %s gone, want it kept: %v", dir, err)
			}
			closedPane(t, e.herdr, "pane-1")
		})
	}
}

// TestNonEmptyDiffGoesReady: a branch with a change against its base still
// reaches ready in the held and apply modes.
func TestNonEmptyDiffGoesReady(t *testing.T) {
	for _, mode := range []string{"held", "apply"} {
		t.Run(mode, func(t *testing.T) {
			var e env
			var wantLine string
			req := applyReq()
			if mode == "held" {
				e = newEnv(t)
				e.herdr.onRun = e.workerReports("did the thing")
				req.Hold = true
				wantLine = "ready: held "
			} else {
				e, _ = applyEnv(t, "keep.txt")
				wantLine = "ready: verified "
			}
			e.git.stat = " file.txt | 1 +\n 1 file changed, 1 insertion(+)\n"

			id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "ready")
			lines := mergeLines(t, e, id)
			if len(lines) != 1 || !strings.HasPrefix(lines[0], wantLine) {
				t.Fatalf("merge events = %q, want one %q line", lines, wantLine)
			}
		})
	}
}
