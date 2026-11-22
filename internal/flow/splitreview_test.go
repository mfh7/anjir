package flow

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// splitStep is the hand-built review step of the split-round tests: a real
// task, a temporary worktree path, the request and caps the round reads, and
// the split under test.
func splitStep(t *testing.T, e env, req Request, split *reviewSplit, caps map[string]int) reviewStep {
	t.Helper()
	id, err := e.led.NewTask("split review", TierReviewed, "t/1-split-review")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	return reviewStep{
		id: id, repo: e.repo, dir: t.TempDir(), base: "main", branch: "t/1-split-review",
		req:  req,
		note: func(kind, line string) error { return e.led.AddEvent(id, kind, line) },
		runs: newRunBook(e.led), caps: caps, split: split,
	}
}

// splitRound runs the review lanes of a step once, as the review stage does,
// with the step's own review as the run.
func splitRound(t *testing.T, e env, s *reviewStep) (verdict, error) {
	t.Helper()
	ctx := context.Background()
	return e.deps.reviewLanes(ctx, s, func(s reviewStep) (verdict, error) { return e.deps.review(ctx, s) }, "review")
}

// splitPromptRun is an onRun that answers a reviewer launch by part: it reads
// the part out of the prompt and files the matching text, and records every
// reviewer launch. A worker launch goes to worker.
func splitPromptRun(e env, launched *[]string, aText, bText string, worker func(dir string, argv []string)) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			worker(dir, argv)
			return
		}
		*launched = append(*launched, agentOf(argv)+"/"+modelOf(argv))
		text := aText
		if strings.Contains(p, "part B of two") {
			text = bText
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", text)
		}
	}
}

// modelOf is the model argument of a launch argv.
func modelOf(argv []string) string {
	i := slices.Index(argv, "--model")
	if i < 0 || i+1 >= len(argv) {
		return ""
	}
	return argv[i+1]
}

func TestSplitPartBlocks(t *testing.T) {
	a := splitPartBlock("A", splitPart{paths: []string{"internal/a.go", "docs/x.md"}, lines: 35})
	wantA := "\n\nSplit review, part A of two: read and judge the diff of only these files: " +
		"internal/a.go, docs/x.md; the test files are read in a separate review; you may open any file as context."
	if a != wantA {
		t.Fatalf("part A block = %q, want %q", a, wantA)
	}
	b := splitPartBlock("B", splitPart{paths: []string{"internal/a_test.go"}, lines: 50})
	wantB := "\n\nSplit review, part B of two: read and judge the diff of only these test files: " +
		"internal/a_test.go: each required test exists, asserts the effect, and passes; read the code as context only; do not judge code files."
	if b != wantB {
		t.Fatalf("part B block = %q, want %q", b, wantB)
	}
}

func TestCombineSplitVerdicts(t *testing.T) {
	cases := []struct {
		name string
		a, b verdict
		ok   bool
		line string
	}{
		{
			name: "both ok",
			a:    verdict{ok: true, line: "VERDICT: OK", text: "a fine"},
			b:    verdict{ok: true, line: "VERDICT: OK", text: "b fine"},
			ok:   true,
			line: "VERDICT: OK",
		},
		{
			name: "A blocks",
			a:    verdict{line: "VERDICT: blocking: a1", text: "a bad"},
			b:    verdict{ok: true, line: "VERDICT: OK", text: "b fine"},
			line: "VERDICT: blocking: part A: a1",
		},
		{
			name: "B blocks",
			a:    verdict{ok: true, line: "VERDICT: OK", text: "a fine"},
			b:    verdict{line: "VERDICT: blocking:  b1 ", text: "b bad"},
			line: "VERDICT: blocking: part B: b1",
		},
		{
			name: "both block",
			a:    verdict{line: "VERDICT: blocking: a1", text: "a bad"},
			b:    verdict{line: "VERDICT: blocking: b1", text: "b bad"},
			line: "VERDICT: blocking: part A: a1; part B: b1",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := combineSplit(c.a, c.b)
			if got.ok != c.ok || got.line != c.line {
				t.Fatalf("combineSplit = ok %v line %q, want ok %v line %q", got.ok, got.line, c.ok, c.line)
			}
			wantText := "part A review (code files):\n" + c.a.text + "\n\npart B review (test files):\n" + c.b.text
			if got.text != wantText {
				t.Fatalf("combineSplit text = %q, want %q", got.text, wantText)
			}
			v, ok := parseVerdict(got.line)
			if !ok || v.ok != c.ok {
				t.Fatalf("parseVerdict(%q) = ok %v, parsed %v; want ok %v", got.line, ok, v.ok, c.ok)
			}
		})
	}
}

func TestSplitRoundsBothOK(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	s := splitStep(t, e, blockReq(), &reviewSplit{
		a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
		b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
		larger: 300,
	}, map[string]int{"m-a": 400})
	id := s.id

	v, err := splitRound(t, e, &s)
	if err != nil {
		t.Fatalf("reviewLanes: %v", err)
	}
	if !v.ok {
		t.Fatalf("verdict = %+v, want OK", v)
	}
	if want := []string{"alpha/m-a", "alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want both parts on the primary %v", bl.launched, want)
	}
	dispatch := eventLines(t, e.led, id, "dispatch")
	if len(dispatch) != 2 ||
		!strings.HasPrefix(dispatch[0], "reviewer part A alpha/m-a pane ") ||
		!strings.HasPrefix(dispatch[1], "reviewer part B alpha/m-a pane ") {
		t.Fatalf("dispatch events = %q, want part A then part B", dispatch)
	}
	if got, want := eventLines(t, e.led, id, "review-part"), []string{"A: VERDICT: OK", "B: VERDICT: OK"}; !slices.Equal(got, want) {
		t.Fatalf("review-part events = %q, want %q", got, want)
	}
	if got, want := eventLines(t, e.led, id, "verdict"), []string{"VERDICT: OK"}; !slices.Equal(got, want) {
		t.Fatalf("verdict events = %q, want %q", got, want)
	}
	if len(e.herdr.argvs) != 2 {
		t.Fatalf("launches = %d, want two reviewer rounds", len(e.herdr.argvs))
	}
	first := e.herdr.argvs[0][len(e.herdr.argvs[0])-1]
	second := e.herdr.argvs[1][len(e.herdr.argvs[1])-1]
	if !strings.Contains(first, "part A of two") || strings.Contains(first, "part B of two") {
		t.Fatalf("first prompt = %q, want part A only", first)
	}
	if !strings.Contains(second, "part B of two") || !strings.Contains(second, "internal/a_test.go") {
		t.Fatalf("second prompt = %q, want part B", second)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	var reviews int
	for _, r := range runs {
		if r.Role != "code-reviewer" {
			continue
		}
		reviews++
		if r.Status != "done" {
			t.Fatalf("reviewer run %+v, want done", r)
		}
	}
	if reviews != 2 {
		t.Fatalf("reviewer runs = %d, want 2", reviews)
	}
	evs, err := e.led.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	last := evs[len(evs)-1]
	if last.Kind != "verdict" {
		t.Fatalf("last event = %+v, want the combined verdict", last)
	}
	lastID, err := e.led.LastEventID(id)
	if err != nil || lastID != last.ID {
		t.Fatalf("LastEventID = %d, %v; want the verdict event %d", lastID, err, last.ID)
	}
	if e.git.changedLinesCalls != 0 {
		t.Fatalf("ChangedLines calls = %d, want none in a split round", e.git.changedLinesCalls)
	}
}

func TestSplitRoundsBlockingCombined(t *testing.T) {
	cases := []struct {
		name, aText, bText, line string
	}{
		{"A blocks", "a1\nVERDICT: blocking: a1", okVerdict, "VERDICT: blocking: part A: a1"},
		{"B blocks", okVerdict, "b1\nVERDICT: blocking:  b1 ", "VERDICT: blocking: part B: b1"},
		{"both block", "a1\nVERDICT: blocking: a1", "b1\nVERDICT: blocking: b1", "VERDICT: blocking: part A: a1; part B: b1"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			e := blockEnv(t, &blockLanes{})
			var launched []string
			e.herdr.onRun = splitPromptRun(e, &launched, c.aText, c.bText, e.workerReports("did the thing"))
			s := splitStep(t, e, blockReq(), &reviewSplit{
				a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
				b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
				larger: 300,
			}, map[string]int{"m-a": 400})

			v, err := splitRound(t, e, &s)
			if err != nil {
				t.Fatalf("reviewLanes: %v", err)
			}
			if v.ok {
				t.Fatalf("verdict = %+v, want blocking", v)
			}
			if want := []string{"alpha/m-a", "alpha/m-a"}; !slices.Equal(launched, want) {
				t.Fatalf("launched = %v, want part B after a blocking part A %v", launched, want)
			}
			if got, want := eventLines(t, e.led, s.id, "verdict"), []string{c.line}; !slices.Equal(got, want) {
				t.Fatalf("verdict events = %q, want %q", got, want)
			}
			// The report read trims the text's edges, so the case's own spaces go.
			if got := v.text; !strings.HasPrefix(got, "part A review (code files):\n"+strings.TrimSpace(c.aText)) ||
				!strings.HasSuffix(got, "part B review (test files):\n"+strings.TrimSpace(c.bText)) {
				t.Fatalf("verdict text = %q, want both reviews, A first", got)
			}
		})
	}
}

func TestSplitRoundsProviderBlockRedoesBoth(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	// alpha answers part A and is provider-blocked on part B only.
	alphaRuns := 0
	e.deps.ReviewerAPIError = func(h, _ string, _ time.Time) (APIRecord, bool, error) {
		if h == "alpha" && alphaRuns >= 2 {
			return APIRecord{ID: "b-alpha", Status: 429, Code: "usage_limit_reached"}, true, nil
		}
		return APIRecord{}, false, nil
	}
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		h := agentOf(argv)
		bl.launched = append(bl.launched, h+"/"+modelOf(argv))
		if h == "alpha" {
			alphaRuns++
			if strings.Contains(p, "part B of two") {
				return // the provider blocks this round: no report
			}
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", okVerdict)
		}
	}
	s := splitStep(t, e, blockReq(laneB, laneC), &reviewSplit{
		a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
		b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
		larger: 300,
	}, map[string]int{"m-a": 400, "m-b": 200, "m-c": 400})

	v, err := splitRound(t, e, &s)
	if err != nil {
		t.Fatalf("reviewLanes: %v", err)
	}
	if !v.ok {
		t.Fatalf("verdict = %+v, want OK from the lane that redid both parts", v)
	}
	if want := []string{"alpha/m-a", "alpha/m-a", "gamma/m-c", "gamma/m-c"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want beta's cap passed over and both parts redone on gamma %v", bl.launched, want)
	}
	if got, want := eventLines(t, e.led, s.id, "lane"), []string{"lane review alpha/m-a -> gamma/m-c: provider blocked (usage_limit_reached)"}; !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want %q", got, want)
	}
	want := []string{"A: VERDICT: OK", "A: VERDICT: OK", "B: VERDICT: OK"}
	if got := eventLines(t, e.led, s.id, "review-part"); !slices.Equal(got, want) {
		t.Fatalf("review-part events = %q, want %q", got, want)
	}
	if got := eventLines(t, e.led, s.id, "verdict"); len(got) != 1 || got[0] != "VERDICT: OK" {
		t.Fatalf("verdict events = %q, want one OK", got)
	}
	if laneID(s.req.Reviewer) != laneID(laneC) {
		t.Fatalf("reviewer = %s, want gamma/m-c", laneID(s.req.Reviewer))
	}
	if e.git.changedLinesCalls != 0 {
		t.Fatalf("ChangedLines calls = %d, want none in a split round", e.git.changedLinesCalls)
	}
}

func TestSplitRoundsNoVerdictStops(t *testing.T) {
	bl := &blockLanes{first: "looks good but no verdict"}
	e := blockEnv(t, bl)
	s := splitStep(t, e, blockReq(), &reviewSplit{
		a:      splitPart{paths: []string{"internal/a.go"}, lines: 300},
		b:      splitPart{paths: []string{"internal/a_test.go"}, lines: 212},
		larger: 300,
	}, map[string]int{"m-a": 400})

	_, err := splitRound(t, e, &s)
	if err == nil || !strings.Contains(err.Error(), "reviewer report has no valid VERDICT line") {
		t.Fatalf("err = %v, want the no-verdict stop", err)
	}
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want part A only %v", bl.launched, want)
	}
	if got := eventLines(t, e.led, s.id, "review-part"); len(got) != 0 {
		t.Fatalf("review-part events = %q, want none", got)
	}
	if got := eventLines(t, e.led, s.id, "verdict"); len(got) != 0 {
		t.Fatalf("verdict events = %q, want none", got)
	}
	wantStatus(t, e.led, s.id, "stopped")
}

func TestNextReviewLaneSplitRule(t *testing.T) {
	req := Request{Reviewer: laneA, ReviewerAlts: []Lane{laneB, laneC}}
	caps := map[string]int{"m-b": 200, "m-c": 400}

	e := newEnv(t)
	split := reviewStep{req: req, caps: caps, split: &reviewSplit{larger: 300}}
	lane, ok := e.deps.nextReviewLane(split, nil)
	if !ok || laneID(lane) != laneID(laneC) {
		t.Fatalf("split lane = %s, ok = %v; want gamma/m-c", laneID(lane), ok)
	}
	if e.git.changedLinesCalls != 0 {
		t.Fatalf("ChangedLines calls = %d, want none for a split", e.git.changedLinesCalls)
	}

	e2 := newEnv(t)
	e2.git.changedLines = 300
	single := reviewStep{req: req, caps: caps}
	lane, ok = e2.deps.nextReviewLane(single, nil)
	if !ok || laneID(lane) != laneID(laneC) {
		t.Fatalf("single lane = %s, ok = %v; want gamma/m-c", laneID(lane), ok)
	}
	if e2.git.changedLinesCalls != 1 {
		t.Fatalf("ChangedLines calls = %d, want today's one count", e2.git.changedLinesCalls)
	}
}
