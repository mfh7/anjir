package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
)

// glmLane and solLane are the primary and alternative reviewer lanes of the
// cap tests: glm is over its cap, sol fits and carries the seat's actor.
var (
	glmLane = Lane{Harness: "other", Model: "glm", Effort: "low"}
	solLane = Lane{Harness: "sol", Model: "sol-model", Effort: "high", Actor: "act-sol"}
	glmCaps = map[string]int{"glm": 300}
)

// withSol adds the alternative reviewer's harness to the table.
func withSol(e *env) {
	e.deps.Harnesses["sol"] = harness.Harness{
		Name:       "sol",
		Cmd:        "sol-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

// capReq is a reviewed request with the GLM primary and the Sol alternative.
func capReq() Request {
	r := reviewedReq()
	r.Reviewer = glmLane
	r.ReviewerAlts = []Lane{solLane}
	return r
}

func TestPickReviewLaneUnderCapKeepsPrimary(t *testing.T) {
	for _, changed := range []int{0, 299, 300} {
		lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, glmCaps, changed, "", nil, time.Time{})
		if !ok || lane != glmLane || line != "" {
			t.Fatalf("changed %d: lane = %+v, line = %q, ok = %v; want the primary, no line", changed, lane, line, ok)
		}
	}
	lane, line, ok := pickReviewLane(glmLane, nil, nil, 100000, "", nil, time.Time{})
	if !ok || lane != glmLane || line != "" {
		t.Fatalf("no caps: lane = %+v, line = %q, ok = %v; want the primary", lane, line, ok)
	}
}

func TestPickReviewLaneOverCapTakesNextAlt(t *testing.T) {
	lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, glmCaps, 512, "", nil, time.Time{})
	if !ok || lane != solLane {
		t.Fatalf("lane = %+v, ok = %v; want sol", lane, ok)
	}
	if want := "lane review other/glm -> sol/sol-model: 512 changed lines over cap 300"; line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
}

func TestPickReviewLaneNoLaneFits(t *testing.T) {
	caps := map[string]int{"glm": 300, "sol-model": 100}
	if _, _, ok := pickReviewLane(glmLane, []Lane{solLane}, caps, 512, "", nil, time.Time{}); ok {
		t.Fatal("both over their caps: want no fitting lane")
	}
	if _, _, ok := pickReviewLane(glmLane, nil, glmCaps, 512, "", nil, time.Time{}); ok {
		t.Fatal("no alternatives: want no fitting lane")
	}
}

func TestPickReviewLaneZeroCapMeansNone(t *testing.T) {
	lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, map[string]int{"glm": 300}, 999999, "", nil, time.Time{})
	if !ok || lane != solLane {
		t.Fatalf("alt without a cap: lane = %+v, ok = %v; want sol", lane, ok)
	}
	lane, line, ok = pickReviewLane(glmLane, []Lane{solLane}, nil, 512, "", nil, time.Time{})
	if !ok || lane != glmLane || line != "" {
		t.Fatalf("no cap at all: lane = %+v, line = %q, ok = %v; want the primary", lane, line, ok)
	}
}

func TestPickReviewLaneOverCapWaiverKeepsPrimary(t *testing.T) {
	lane, line, ok := pickReviewLane(glmLane, []Lane{solLane}, glmCaps, 512, "D-9", nil, time.Time{})
	if !ok || lane != glmLane {
		t.Fatalf("lane = %+v, ok = %v; want the primary kept", lane, ok)
	}
	if want := "lane review other/glm kept over cap 300 (512 lines) by D-9"; line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	// A waiver under the cap keeps the primary and records no line.
	lane, line, ok = pickReviewLane(glmLane, []Lane{solLane}, glmCaps, 100, "D-9", nil, time.Time{})
	if !ok || lane != glmLane || line != "" {
		t.Fatalf("waiver under the cap: lane = %+v, line = %q, ok = %v", lane, line, ok)
	}
}

func TestActorOfLane(t *testing.T) {
	r := Request{Reviewer: glmLane, ReviewerActor: "act-glm", ReviewerAlts: []Lane{solLane}}
	if got := actorOfLane(r, glmLane); got != "act-glm" {
		t.Fatalf("primary actor = %q, want act-glm", got)
	}
	if got := actorOfLane(r, Lane{Harness: "sol", Model: "sol-model"}); got != "act-sol" {
		t.Fatalf("alt actor = %q, want act-sol", got)
	}
	if got := actorOfLane(r, Lane{Harness: "x", Model: "y"}); got != "" {
		t.Fatalf("unknown lane actor = %q, want empty", got)
	}
}

func TestReviewerStageSwitchesLaneOverCap(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.project.Models = map[string]config.ModelOverride{"glm": {MaxChangedLines: 300}}
	e.git.changedLines = 512
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "code-reviewer" || runs[1].Harness != solLane.Harness || runs[1].Model != solLane.Model {
		t.Fatalf("runs = %+v, want the reviewer on sol/sol-model", runs)
	}
	lines := eventLines(t, e.led, id, "lane")
	if len(lines) != 1 || lines[0] != "lane review other/glm -> sol/sol-model: 512 changed lines over cap 300" {
		t.Fatalf("lane events = %q, want the one switch line", lines)
	}
}

func TestVerifyKeepsReviewedLaneOverCap(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.project.Models = map[string]config.ModelOverride{"glm": {MaxChangedLines: 300}}
	e.git.changedLines = 512
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = %+v, want one review and one verification", n)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != solLane.Harness || last.Model != solLane.Model {
		t.Fatalf("verification run = %+v, want sol/sol-model", last)
	}
	if e.git.changedLinesCalls != 1 {
		t.Fatalf("ChangedLines calls = %d, want one, at the review start only", e.git.changedLinesCalls)
	}
	if lines := eventLines(t, e.led, id, "lane"); len(lines) != 1 {
		t.Fatalf("lane events = %q, want the one switch from the review start", lines)
	}
}

func TestBriefRoundNeverRepicked(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Models = map[string]config.ModelOverride{"model-b": {MaxChangedLines: 300}}
	e.git.changedLines = 512
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, briefReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 || runs[0].Role != briefSeat || runs[0].Harness != "other" || runs[0].Model != "model-b" {
		t.Fatalf("runs = %+v, want the brief round kept on other/model-b", runs)
	}
	if lines := eventLines(t, e.led, id, "lane"); len(lines) != 0 {
		t.Fatalf("lane events = %q, want none in the brief round", lines)
	}
}

func TestContinueReviewPicksLane(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.project.Models = map[string]config.ModelOverride{"glm": {MaxChangedLines: 300}}
	e.git.changedLines = 512
	id, _ := seedStopped(t, e, capReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) == 0 || runs[len(runs)-1].Role != "code-reviewer" || runs[len(runs)-1].Harness != solLane.Harness || runs[len(runs)-1].Model != solLane.Model {
		t.Fatalf("runs = %+v, want the continue's review on sol/sol-model", runs)
	}
	lines := eventLines(t, e.led, id, "lane")
	if len(lines) != 1 || lines[0] != "lane review other/glm -> sol/sol-model: 512 changed lines over cap 300" {
		t.Fatalf("lane events = %q, want the one switch line", lines)
	}
}

// seedReviewedSol leaves a stopped task whose reviewed checkpoint blocked on
// Sol, with the findings filed, so a continue plans the fix round.
func seedReviewedSol(t *testing.T, e *env, r Request) string {
	t.Helper()
	id, _ := seedStopped(t, *e, r)
	addCheckpoint(t, *e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, *e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	reportID := addVerdict(t, *e, id, blockVerdict)
	addCheckpoint(t, *e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: reportID, Harness: solLane.Harness, Model: solLane.Model})
	if err := report.Write(e.reportDir, id, "reviewer", blockVerdict); err != nil {
		t.Fatalf("write findings: %v", err)
	}
	return id
}

func TestContinueFixVerifiesWithReviewedLane(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	id := seedReviewedSol(t, &e, capReq())
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("unused")

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.verify != 1 {
		t.Fatalf("reviewer launches = %+v, want one verification", n)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != solLane.Harness || last.Model != solLane.Model {
		t.Fatalf("verification run = %+v, want sol/sol-model, not the primary", last)
	}
}

func TestContinueFixVerifierActorAfterSwitch(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	r := capReq()
	r.ReviewerActor = "act-glm"
	id := seedReviewedSol(t, &e, r)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("unused")

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != solLane.Harness || last.Model != solLane.Model {
		t.Fatalf("verification run = %+v, want the sol lane", last)
	}
	if got := last.Actor.String; got != "act-sol" {
		t.Fatalf("verification actor = %q, want act-sol, never act-glm", got)
	}
}

func TestContinueVerifyActorAfterSwitch(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	r := capReq()
	r.ReviewerActor = "act-glm"
	id := seedReviewedSol(t, &e, r)
	addCheckpoint(t, e, id, checkpoint{Stage: "fixed", SHA: "sha-1", Harness: "fake"})
	e.herdr.onRun = routeRuns(e, e.workerReports("unused"), verifyOK)

	if _, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Harness != solLane.Harness || last.Model != solLane.Model {
		t.Fatalf("verification run = %+v, want sol/sol-model", last)
	}
	if got := last.Actor.String; got != "act-sol" {
		t.Fatalf("verification actor = %q, want act-sol from the alternative lane", got)
	}
}

// windowNow is a Monday 14:00 UTC, inside the test windows below.
var windowNow = time.Date(2026, 11, 16, 14, 0, 0, 0, time.UTC)

func TestReviewRoundStartSkipsModelOff(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.deps.Now = func() time.Time { return windowNow }
	e.project.Models = map[string]config.ModelOverride{
		"glm": {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "code-reviewer" || runs[1].Harness != solLane.Harness || runs[1].Model != solLane.Model {
		t.Fatalf("runs = %+v, want the reviewer on sol/sol-model", runs)
	}
	lines := eventLines(t, e.led, id, "lane")
	want := "lane review other/glm -> sol/sol-model: not during Mon-Fri 13:00-17:00 +00:00"
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("lane events = %q, want %q", lines, want)
	}
}

func TestReviewNoLaneFitsModelOff(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.deps.Now = func() time.Time { return windowNow }
	e.project.Models = map[string]config.ModelOverride{
		"glm":       {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
		"sol-model": {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err == nil {
		t.Fatal("Run succeeded; want a stop with no lane fitting")
	}
	if !strings.Contains(err.Error(), "no reviewer lane fits") || !strings.Contains(err.Error(), "not during") {
		t.Fatalf("err = %v, want the no-fit stop naming the window", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %q, want outside", got)
	}
}

func TestVerifyKeepsReviewerInWindow(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	now := time.Date(2026, 11, 16, 12, 0, 0, 0, time.UTC)
	e.deps.Now = func() time.Time { return now }
	e.project.Models = map[string]config.ModelOverride{
		"glm": {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
	}
	var n reviewLaunches
	base := verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onRun = func(dir string, argv []string) {
		base(dir, argv)
		p := argv[len(argv)-1]
		if strings.Contains(p, reviewerMarker) && !strings.Contains(p, verificationMarker) {
			now = windowNow
		}
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = %+v, want one review and one verification", n)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var reviewers []string
	for _, r := range runs {
		if r.Role == "code-reviewer" {
			reviewers = append(reviewers, r.Harness+"/"+r.Model)
		}
	}
	if len(reviewers) != 2 || reviewers[0] != "other/glm" || reviewers[1] != "other/glm" {
		t.Fatalf("reviewer runs = %v, want the review and the verification on other/glm", reviewers)
	}
}

func TestReviewCountErrorStillSkipsModelOff(t *testing.T) {
	notices := quietNotice(t)
	e := newEnv(t)
	withOther(&e)
	withSol(&e)
	e.deps.Now = func() time.Time { return windowNow }
	e.project.Models = map[string]config.ModelOverride{
		"glm": {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
	}
	e.git.changedLinesErr = errors.New("numstat failed")
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, capReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "code-reviewer" || runs[1].Harness != solLane.Harness || runs[1].Model != solLane.Model {
		t.Fatalf("runs = %+v, want the reviewer on sol/sol-model", runs)
	}
	lines := eventLines(t, e.led, id, "lane")
	want := "lane review other/glm -> sol/sol-model: not during Mon-Fri 13:00-17:00 +00:00"
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("lane events = %q, want %q", lines, want)
	}
	if len(*notices) == 0 {
		t.Fatal("want a warning for the failed count")
	}
}
