package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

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
// committed by the flow, checkpointed with FixUsed, gated, reviewed and landed.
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
			if !cp.FixUsed {
				t.Fatalf("written checkpoint FixUsed = false, want true")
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
// writer stops the task with no fix round.
func TestContinueAfterHandWriterScopeFailStops(t *testing.T) {
	e := newEnv(t)
	r := handReq()
	r.Scope = []string{"internal/flow/"}
	id, dir := seedHandWriter(t, e, r)
	e.git.dirty = map[string]bool{dir: true}
	e.git.changed = func(int) []string { return []string{"outside.go"} }
	handReport(t, e, id)

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "out of scope") {
		t.Fatalf("error = %v, want the scope failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 0 {
		t.Fatalf("panes = %d, want no fix round", e.herdr.panes)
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
// already the tip, so the continue writes the checkpoint without a commit.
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
			if !cp.FixUsed {
				t.Fatalf("written checkpoint FixUsed = false, want true")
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

// TestContinueAfterHandWriterBlockingReviewStops: a blocking review after a
// hand writer stops the task instead of opening a fix.
func TestContinueAfterHandWriterBlockingReviewStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &dirtyOnceGit{fakeGit: e.git}
	handReport(t, e, id)
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, blockVerdict)

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "blocking after the hand writer") {
		t.Fatalf("error = %v, want the hand writer blocking stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.panes != 1 {
		t.Fatalf("panes = %d, want the reviewer only", e.herdr.panes)
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 0 {
		t.Fatalf("fixed checkpoints = %d, want none", got)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want none", e.git.landed)
	}
}

// TestCheckpointAfterHandWriterKeepsFixUsed: a checkpoint written after a hand
// writer keeps FixUsed true, so a later stop grants no second fix.
func TestCheckpointAfterHandWriterKeepsFixUsed(t *testing.T) {
	e := newEnv(t)
	id, dir := seedHandWriter(t, e, handReq())

	if err := e.deps.writeCheckpoint(id, dir, "t/1-stop", checkpoint{Stage: "tested", Harness: "fake"}); err != nil {
		t.Fatalf("writeCheckpoint: %v", err)
	}
	cps := checkpoints(t, e.led, id)
	last := cps[len(cps)-1]
	if last.Stage != "tested" || !last.FixUsed {
		t.Fatalf("checkpoint = %+v, want tested with FixUsed true", last)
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

// TestContinueAfterInterruptedHandReviewStops: a hand continue whose review
// stopped outside cannot later grant a fix; a blocking verdict stops the task.
func TestContinueAfterInterruptedHandReviewStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	id, _ := seedHandWriter(t, e, r)
	e.deps.Git = &handCrashGit{fakeGit: e.git}
	handReport(t, e, id)
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected writer launch") }, blockVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err == nil {
		t.Fatal("Continue: want the review's outside stop")
	}
	wantStatus(t, e.led, id, "stopped")

	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "blocking after the hand writer") {
		t.Fatalf("error = %v, want the hand writer blocking stop", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.prompts != nil {
		t.Fatalf("prompts = %v, want no writer launched", e.herdr.prompts)
	}
	if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 0 {
		t.Fatalf("fixed checkpoints = %d, want none", got)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want none", e.git.landed)
	}
}
