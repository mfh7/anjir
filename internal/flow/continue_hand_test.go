package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// seedHandWriter leaves a stopped task with a done hand run of its writer seat
// and the seat open's dispatch event, as a hand writer leaves them.
func seedHandWriter(t *testing.T, e env, r Request) (string, string) {
	t.Helper()
	id, dir := seedStopped(t, e, r)
	if _, err := e.led.StartHandRun(id, r.Seat, "fake", "hand-model", "hand-pane", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if err := e.led.EndRun(runs[len(runs)-1].ID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	line := "hand writer " + r.Seat + " on fake/hand-model pane hand-pane from sha-1, dirty: none"
	if err := e.led.AddEvent(id, "dispatch", line); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
	return id, dir
}

// dirtyOnceGit reports the worktree dirty for the plan's check and clean after
// the flow's own commit, as a real commit clears it.
type dirtyOnceGit struct {
	*fakeGit
	calls int
}

func (g *dirtyOnceGit) Clean(string) (bool, error) {
	g.calls++
	return g.calls > 1, nil
}

// crossSecond sleeps past the whole-second boundary, so a run seeded now no
// longer shares its start second with events the flow writes later: the
// whole-second compare of fix rounds needs distinct seconds.
func crossSecond(t *testing.T) {
	t.Helper()
	now := time.Now().Unix()
	for time.Now().Unix() == now {
		time.Sleep(20 * time.Millisecond)
	}
}

// handReport files the worker report a hand writer leaves.
func handReport(t *testing.T, e env, id string) {
	t.Helper()
	if err := report.Write(e.reportDir, id, "", "hand work"); err != nil {
		t.Fatalf("write hand report: %v", err)
	}
}

// handReq is a one-shot request whose writer seat is named, so the hand plan
// applies.
func handReq() Request {
	return Request{
		WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
		Title: "Hand work", Prompt: "do the work", Harness: "fake", Seat: "code-writer",
	}
}

// TestContinueAfterHandWriterLandsThroughGate: a hand writer's changes are
// committed by the flow, checkpointed, gated, reviewed and landed. The hand
// writer answered no failure, so its checkpoint records no fix round.
func TestContinueAfterHandWriterLandsThroughGate(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	r.Scope = []string{"internal/flow/"}
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
	handReport(t, e, id)
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(line, "continued after a hand writer") {
		t.Fatalf("line = %q, want the hand writer line", line)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.commits != 1 {
		t.Fatalf("commits = %d, want one hand writer commit", e.git.commits)
	}
	written := 0
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage == "written" {
			written++
			if cp.FixUsed {
				t.Fatalf("written checkpoint FixUsed = true, want false")
			}
		}
	}
	if written != 1 {
		t.Fatalf("written checkpoints = %d, want 1", written)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	if e.herdr.panes != 1 {
		t.Fatalf("panes = %d, want the reviewer only", e.herdr.panes)
	}
}

// TestContinueAfterHandWriterScopeFailStops: a scope failure after a hand
// writer that answered no failure opens the gate's one fix round; a second
// scope failure stops the task with no second fix writer.
func TestContinueAfterHandWriterScopeFailStops(t *testing.T) {
	e := newEnv(t)
	r := handReq()
	r.Scope = []string{"internal/flow/"}
	id, dir := seedHandWriter(t, e, r)
	e.git.dirty = map[string]bool{dir: true}
	e.git.changed = func(int) []string { return []string{"outside.go"} }
	handReport(t, e, id)
	e.herdr.onRun = routeRuns(e, e.workerReports("fixed it"), okVerdict)

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "out of scope after the fix") {
		t.Fatalf("error = %v, want the second scope failure stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 1 {
		t.Fatalf("panes = %d, want the one gate fix writer", e.herdr.panes)
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 0 {
		t.Fatalf("fixed checkpoints = %d, want none", got)
	}
}

// TestContinueAfterHandWriterRefusesCommittedTip: a moved tip with a dirty
// worktree is a hand writer's own commit and is refused.
func TestContinueAfterHandWriterRefusesCommittedTip(t *testing.T) {
	e := newEnv(t)
	id, dir := seedHandWriter(t, e, handReq())
	e.git.dirty = map[string]bool{dir: true}
	e.git.headFn = func(int) string { return "sha-2" }

	continueRefusal(t, e, id, "the hand writer committed")
}

// TestContinueAfterHandWriterRefusesNoChanges: a hand writer that changed
// nothing is refused.
func TestContinueAfterHandWriterRefusesNoChanges(t *testing.T) {
	e := newEnv(t)
	id, _ := seedHandWriter(t, e, handReq())

	continueRefusal(t, e, id, "the hand writer changed nothing")
}

// TestContinueAfterHandWriterOtherModelNeedsNoNewDecision: the hand writer's
// model may differ from the stored writer lane without a new decision.
func TestContinueAfterHandWriterOtherModelNeedsNoNewDecision(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	r.Model = "stored-model"
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
	handReport(t, e, id)
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueAfterHandWriterCrashAfterCommit: the flow's own hand commit is
// already the tip, so the continue writes the checkpoint without a commit. The
// hand writer answered no failure, so its checkpoint records no fix round.
func TestContinueAfterHandWriterCrashAfterCommit(t *testing.T) {
	e := newEnv(t)
	id, _ := seedHandWriter(t, e, handReq())
	if err := e.led.AddEvent(id, "report", "hand work"); err != nil {
		t.Fatalf("AddEvent report: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "hand commit: from sha-1"); err != nil {
		t.Fatalf("AddEvent hand commit: %v", err)
	}
	e.git.headFn = func(int) string { return "sha-2" }

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.commits != 0 {
		t.Fatalf("commits = %d, want no second commit", e.git.commits)
	}
	written := 0
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage == "written" {
			written++
			if cp.FixUsed {
				t.Fatalf("written checkpoint FixUsed = true, want false")
			}
		}
	}
	if written != 1 {
		t.Fatalf("written checkpoints = %d, want 1", written)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestContinueAfterHandWriterRefusesCommitWithoutEvent: a moved tip without
// the flow's hand commit event is the hand writer's own commit and is refused.
func TestContinueAfterHandWriterRefusesCommitWithoutEvent(t *testing.T) {
	e := newEnv(t)
	id, _ := seedHandWriter(t, e, handReq())
	e.git.headFn = func(int) string { return "sha-2" }

	continueRefusal(t, e, id, "the hand writer committed")
}

// TestContinueAfterHandWriterBlockingReviewOpensFix: a blocking review after
// a hand writer that answered no failure opens the review's fix round; the fix
// is verified and the task lands.
func TestContinueAfterHandWriterBlockingReviewOpensFix(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
	crossSecond(t)
	handReport(t, e, id)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("review launches = %+v, want one review and one verification", n)
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got == 0 {
		t.Fatalf("fixed checkpoints = 0, want the fix checkpointed")
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}

// TestCheckpointAfterHandWriterHasNoFixRound: a checkpoint written after a
// hand writer that answered no failure keeps FixUsed false, so a later stop
// still grants the fix round.
func TestCheckpointAfterHandWriterHasNoFixRound(t *testing.T) {
	e := newEnv(t)
	id, dir := seedHandWriter(t, e, handReq())

	if err := e.deps.writeCheckpoint(id, dir, "t/1-stop", checkpoint{Stage: "tested", Harness: "fake"}); err != nil {
		t.Fatalf("writeCheckpoint: %v", err)
	}
	cps := checkpoints(t, e.led, id)
	last := cps[len(cps)-1]
	if last.Stage != "tested" || last.FixUsed {
		t.Fatalf("checkpoint = %+v, want tested with FixUsed false", last)
	}
}

// TestContinueAfterHandWriterEmptyStoredSeat: a stored request from before Seat
// existed uses the writer role, so the hand plan still applies.
func TestContinueAfterHandWriterEmptyStoredSeat(t *testing.T) {
	e := newEnv(t)
	r := handReq()
	r.Seat = ""
	id, dir := seedStopped(t, e, r)
	if _, err := e.led.StartHandRun(id, "code-writer", "fake", "hand-model", "hand-pane", ""); err != nil {
		t.Fatalf("StartHandRun: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if err := e.led.EndRun(runs[len(runs)-1].ID, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "hand writer code-writer on fake/hand-model pane hand-pane from sha-1, dirty: none"); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
	e.git.dirty = map[string]bool{dir: true}
	handReport(t, e, id)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.commits != 1 {
		t.Fatalf("commits = %d, want one hand writer commit", e.git.commits)
	}
}

// TestContinueAfterHandWriterDirtyPathWithFrom: a dirty path that contains
// " from " does not corrupt the base sha parsed from the dispatch event.
func TestContinueAfterHandWriterDirtyPathWithFrom(t *testing.T) {
	e := newEnv(t)
	id, dir := seedHandWriter(t, e, handReq())
	line := "hand writer code-writer on fake/hand-model pane hand-pane from sha-1, dirty: copy from original.txt"
	if err := e.led.AddEvent(id, "dispatch", line); err != nil {
		t.Fatalf("AddEvent dispatch: %v", err)
	}
	e.git.dirty = map[string]bool{dir: true}
	handReport(t, e, id)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.commits != 1 {
		t.Fatalf("commits = %d, want one hand writer commit", e.git.commits)
	}
}

// handCrashGit answers the plan and the flow: the worktree is dirty at the
// continue, the review's clean check fails once, then the worktree is clean.
type handCrashGit struct {
	*fakeGit
	calls int
}

func (g *handCrashGit) Clean(string) (bool, error) {
	g.calls++
	switch g.calls {
	case 1:
		return false, nil
	case 2:
		return false, errors.New("clean check failed")
	}
	return true, nil
}

// TestContinueAfterInterruptedHandReviewOpensFix: a hand continue whose
// review stopped outside keeps the blocking verdict on the task; the next
// continue opens the review's fix round, verifies it and lands.
func TestContinueAfterInterruptedHandReviewOpensFix(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &handCrashGit{fakeGit: e.git}
	crossSecond(t)
	handReport(t, e, id)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("Continue: want the review's outside stop")
	}
	wantStatus(t, e.led, id, "stopped")

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	// The first continue's review ran before its outside stop; the second
	// continue re-reviews, then fixes and verifies.
	if n.review != 2 || n.verify != 1 {
		t.Fatalf("review launches = %+v, want two reviews and one verification", n)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
}
