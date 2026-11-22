package flow

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/report"
)

// withCaps sets the project's changed-line caps by model.
func withCaps(e *env, caps map[string]int) {
	e.project.Models = make(map[string]config.ModelOverride, len(caps))
	for model, lines := range caps {
		e.project.Models[model] = config.ModelOverride{MaxChangedLines: lines}
	}
}

// splitFileLines is the per-file count of the split tests: one code file and
// one test file, the larger part 300 lines.
func splitFileLines() map[string]int {
	return map[string]int{"internal/a.go": 300, "internal/a_test.go": 212}
}

// splitReviewEvents returns the review-part and verdict events in order, as
// "kind: line", so a test reads the split's verdict sequence.
func splitReviewEvents(t *testing.T, e env, id string) []string {
	t.Helper()
	evs, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range evs {
		if ev.Kind == "review-part" || ev.Kind == "verdict" {
			out = append(out, ev.Kind+": "+ev.Line)
		}
	}
	return out
}

func TestSplitReviewLands(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-a": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	want := []string{"lane review alpha/m-a split: 512 changed lines over cap 400; A 300 lines in 1 files, B 212 lines in 1 files"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	wantSeq := []string{
		"review-part: A: VERDICT: OK",
		"review-part: B: VERDICT: OK",
		"verdict: VERDICT: OK",
	}
	if got := splitReviewEvents(t, e, id); !slices.Equal(got, wantSeq) {
		t.Fatalf("review events = %q, want part A, part B, then one verdict %q", got, wantSeq)
	}
	var reviewed bool
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage != "reviewed" {
			continue
		}
		reviewed = true
		if cp.Harness != laneA.Harness || cp.Model != laneA.Model {
			t.Fatalf("reviewed checkpoint lane = %s/%s, want %s/%s", cp.Harness, cp.Model, laneA.Harness, laneA.Model)
		}
	}
	if !reviewed {
		t.Fatal("no reviewed checkpoint")
	}
	if e.git.linesByFileCalls != 1 || e.git.changedLinesCalls != 1 {
		t.Fatalf("counts = %d per file, %d whole; want one of each", e.git.linesByFileCalls, e.git.changedLinesCalls)
	}
}

func TestSplitReviewFixAndVerifySameLane(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-a": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()
	var launched []string
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		launched = append(launched, agentOf(argv))
		text := okVerdict
		switch {
		case strings.Contains(p, verificationMarker):
			text = verifyOK
		case strings.Contains(p, "part B of two"):
			text = "B1 missing test\nVERDICT: blocking: B1 missing test"
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", text)
		}
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha", "alpha", "alpha"}; !slices.Equal(launched, want) {
		t.Fatalf("launched = %v, want part A, part B and one verification %v", launched, want)
	}
	dispatch := eventLines(t, e.led, id, "dispatch")
	var fixes, verifies int
	for _, line := range dispatch {
		switch {
		case line == "fix: re-prompted the worker with the review findings":
			fixes++
		case strings.HasPrefix(line, "verification reviewer alpha/m-a pane "):
			verifies++
		}
	}
	if fixes != 1 {
		t.Fatalf("fix dispatches = %d, want exactly one; dispatch events %q", fixes, dispatch)
	}
	if verifies != 1 {
		t.Fatalf("verification dispatches = %d, want exactly one; dispatch events %q", verifies, dispatch)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want one", len(e.herdr.prompts))
	}
	fixPrompt := e.herdr.prompts[0]
	for _, want := range []string{"part A review (code files):", "part B review (test files):"} {
		if !strings.Contains(fixPrompt, want) {
			t.Fatalf("fix prompt misses %q: %s", want, fixPrompt)
		}
	}
	wantSeq := []string{
		"review-part: A: VERDICT: OK",
		"review-part: B: VERDICT: blocking: B1 missing test",
		"verdict: VERDICT: blocking: part B: B1 missing test",
		"verdict: verify: VERDICT: OK",
	}
	if got := splitReviewEvents(t, e, id); !slices.Equal(got, wantSeq) {
		t.Fatalf("review events = %q, want %q", got, wantSeq)
	}
}

func TestSplitReviewAltLane(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-a": 100, "m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	want := []string{"lane review beta/m-b split: 512 changed lines over cap 400; A 300 lines in 1 files, B 212 lines in 1 files"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the one split line %q", got, want)
	}
	if want := []string{"beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts on the alternative %v", bl.launched, want)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var reviewers []string
	for _, r := range runs {
		if r.Role == "code-reviewer" {
			reviewers = append(reviewers, r.Harness+"/"+r.Model+"/"+r.Actor.String)
		}
	}
	if want := []string{"beta/m-b/act-b", "beta/m-b/act-b"}; !slices.Equal(reviewers, want) {
		t.Fatalf("reviewer runs = %v, want %v", reviewers, want)
	}
}

func TestSplitReviewSkipsBlockedPrimary(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	withCaps(&e, map[string]int{"m-a": 400, "m-b": 400})
	e.git.changedLines = 512
	e.git.linesByFile = splitFileLines()
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	want := []string{
		"lane review alpha/m-a skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
		"lane review beta/m-b split: 512 changed lines over cap 400; A 300 lines in 1 files, B 212 lines in 1 files",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	if want := []string{"beta/m-b", "beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts on the lane after the blocked primary %v", bl.launched, want)
	}
}

func TestSplitReviewNoSplitStops(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T, e *env)
		suffix string
	}{
		{
			name:   "test globs off",
			setup:  func(t *testing.T, e *env) { e.project.Files.Tests = []string{} },
			suffix: "; no split: test globs are off",
		},
		{
			name: "no test file changed",
			setup: func(t *testing.T, e *env) {
				e.git.linesByFile = map[string]int{"internal/a.go": 512}
			},
			suffix: "; no split: no changed file matches the test globs",
		},
		{
			name: "larger part over every cap",
			setup: func(t *testing.T, e *env) {
				e.git.linesByFile = map[string]int{"internal/a.go": 450, "internal/a_test.go": 62}
			},
			suffix: "; no split: the larger part has 450 changed lines and no free lane's cap covers it",
		},
		{
			name:   "per-file count fails",
			setup:  func(t *testing.T, e *env) { e.git.linesByFileErr = errors.New("boom") },
			suffix: "; no split: count the changed lines per file: boom",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bl := &blockLanes{}
			e := blockEnv(t, bl)
			withCaps(&e, map[string]int{"m-a": 400})
			e.git.changedLines = 512
			e.git.linesByFile = splitFileLines()
			c.setup(t, &e)

			id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq())
			if err == nil {
				t.Fatal("Run succeeded; want the no-fit stop")
			}
			base := "no reviewer lane fits 512 changed lines (caps: m-a=400)"
			if !strings.Contains(err.Error(), base) {
				t.Fatalf("err = %v, want %q", err, base)
			}
			if !strings.HasSuffix(err.Error(), c.suffix) {
				t.Fatalf("err = %v, want the suffix %q", err, c.suffix)
			}
			wantStatus(t, e.led, id, "stopped")
			wantCause(t, e.led, id, causeOutside)
			if len(bl.launched) != 0 {
				t.Fatalf("launched = %v, want no reviewer", bl.launched)
			}
		})
	}
}

func TestSplitReviewNotTried(t *testing.T) {
	t.Run("no caps, every lane off", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		withSol(&e)
		e.deps.Now = func() time.Time { return windowNow }
		e.project.Models = map[string]config.ModelOverride{
			"glm":       {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
			"sol-model": {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
		}
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := Run(context.Background(), e.deps, e.repo, e.project, capReq()); err == nil {
			t.Fatal("Run succeeded; want the no-fit stop")
		} else if strings.Contains(err.Error(), "no split") {
			t.Fatalf("err = %v, want no split tried without caps", err)
		}
		if e.git.linesByFileCalls != 0 {
			t.Fatalf("ChangedLinesByFile calls = %d, want none", e.git.linesByFileCalls)
		}
	})
	t.Run("waiver", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		withSol(&e)
		e.deps.Now = func() time.Time { return windowNow }
		e.project.Models = map[string]config.ModelOverride{
			"glm":       {NotDuring: []string{"Mon-Fri 13:00-17:00 +00:00"}},
			"sol-model": {MaxChangedLines: 100},
		}
		e.git.changedLines = 512
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
		r := capReq()
		r.ReviewerOverCap = "D-9"

		if _, err := Run(context.Background(), e.deps, e.repo, e.project, r); err == nil {
			t.Fatal("Run succeeded; want the no-fit stop")
		} else if strings.Contains(err.Error(), "no split") {
			t.Fatalf("err = %v, want no split under a waiver", err)
		}
		if e.git.linesByFileCalls != 0 {
			t.Fatalf("ChangedLinesByFile calls = %d, want none", e.git.linesByFileCalls)
		}
	})
}

func TestSplitReviewCrashBetweenPartsPlansReview(t *testing.T) {
	in, log := planInputBase(t, TierReviewed)
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	log.add("dispatch", "reviewer part A other/rev-model pane p1")
	log.add("review-part", "A: VERDICT: blocking: x")
	in.Events = log.events

	plan := PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextReview {
		t.Fatalf("plan = %+v, want NextReview after a stop between the parts", plan)
	}
	in.ReviewerOverride = true
	plan = PlanContinue(in)
	if plan.Reason != "" || plan.Next != NextReview {
		t.Fatalf("plan with a reviewer override = %+v, want NextReview, not a refusal", plan)
	}
}
