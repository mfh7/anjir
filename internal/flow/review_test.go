package flow

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/harness"
	"github.com/mfh7/anjir/v2/internal/report"
)

const (
	reviewerMarker = "read-only reviewer"
	okVerdict      = "looks good\nVERDICT: OK"
	blockVerdict   = "found a bug in parse\nVERDICT: blocking: parse drops the last byte"
)

// reviewedReq is a reviewed-tier request: the worker runs on fake, the
// reviewer on other, so the lanes differ.
func reviewedReq() Request {
	return Request{
		WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule,
		Title:    "Fix x",
		Prompt:   "fix x",
		Harness:  "fake",
		Tier:     TierReviewed,
		Reviewer: Lane{Harness: "other", Model: "rev-model", Effort: "high"},
	}
}

// withOther adds the reviewer's harness to the table.
func withOther(e *env) {
	e.deps.Harnesses["other"] = harness.Harness{
		Name:       "other",
		Cmd:        "other-agent",
		ModelArgs:  []string{"--model", "{model}"},
		EffortArgs: []string{"--effort", "{effort}"},
		PromptArgs: []string{"--prompt", "{prompt}"},
	}
}

// routeRuns sends a launch to the reviewer or the worker simulation: a
// launch whose prompt is the reviewer's files reviewerText; any other launch
// is the worker, served by worker.
func routeRuns(e env, worker func(dir string, argv []string), reviewerText string) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			if m := reportID.FindStringSubmatch(argv[len(argv)-1]); m != nil {
				_ = report.Write(e.reportDir, m[1], "reviewer", reviewerText)
			}
			return
		}
		worker(dir, argv)
	}
}

func TestReviewedOKLandsAfterVerdict(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict", "merge")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
	if e.herdr.panes != 2 {
		t.Fatalf("panes issued = %d, want 2 (worker and reviewer)", e.herdr.panes)
	}
	closedPane(t, e.herdr, "pane-1")
	closedPane(t, e.herdr, "pane-2")
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 2 || runs[1].Role != "code-reviewer" || runs[1].Harness != "other" || runs[1].Model != "rev-model" {
		t.Fatalf("runs = %+v, want worker then reviewer on other/rev-model", runs)
	}
	if runs[1].Status != "done" {
		t.Fatalf("reviewer run status = %q, want done", runs[1].Status)
	}
	if got := eventLines(t, e.led, id, "tier"); got[0] != tierReason {
		t.Fatalf("tier line = %q, want the default reason", got[0])
	}
	if got := eventLines(t, e.led, id, "verdict"); got[0] != "VERDICT: OK" {
		t.Fatalf("verdict line = %q", got[0])
	}
}

func TestReviewedBlockingFixLandsWithOneFix(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict",
		"dispatch", "dispatch", "report", "test", "dispatch", "verdict", "merge")
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("worker prompts = %d, want exactly one fix prompt", len(e.herdr.prompts))
	}
	if !strings.Contains(e.herdr.prompts[0], "parse drops the last byte") {
		t.Fatalf("fix prompt lacks the findings: %q", e.herdr.prompts[0])
	}
	if e.herdr.runs != 3 {
		t.Fatalf("RunCommand calls = %d, want 3 (worker, review, verification)", e.herdr.runs)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
}

func TestConflictingReviewVerdictGetsTheFix(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	conflict := "VERDICT: blocking: parse drops the last byte\nfound a bug in parse\nVERDICT: OK"
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), conflict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("worker prompts = %d, want exactly one fix prompt", len(e.herdr.prompts))
	}
	if !strings.Contains(e.herdr.prompts[0], "parse drops the last byte") {
		t.Fatalf("fix prompt lacks the findings: %q", e.herdr.prompts[0])
	}
	verdicts := eventLines(t, e.led, id, "verdict")
	if len(verdicts) != 2 || verdicts[0] != "VERDICT: blocking: parse drops the last byte" {
		t.Fatalf("verdict events = %q, want the blocking review first", verdicts)
	}
	if n.verify != 1 {
		t.Fatalf("verification launches = %d, want one", n.verify)
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict",
		"dispatch", "dispatch", "report", "test", "dispatch", "verdict", "merge")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
}

func TestConflictingVerificationVerdictStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	still := "VERDICT: blocking: the fix still drops the last byte\nVERDICT: OK"
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, still, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want an error when the verification report contradicts itself")
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict",
		"dispatch", "dispatch", "report", "test", "dispatch", "verdict", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "verification: VERDICT: blocking: the fix still drops the last byte") {
		t.Fatalf("escalate = %q, want the verification reason", esc)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	wantStatus(t, e.led, id, "stopped")
}

func TestReviewedBlockingFixTestsFailStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	calls := 0
	e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
		calls++
		if calls == 1 {
			return "", nil
		}
		return "FAIL after fix", errors.New("exit 1")
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want an error when tests fail after the fix")
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict",
		"dispatch", "dispatch", "report", "test", "escalate")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
	if _, err := os.Stat(e.herdr.dir); err != nil {
		t.Fatalf("worktree gone: %v", err)
	}
	closedPane(t, e.herdr, "pane-1")
	closedPane(t, e.herdr, "pane-2")
	wantStatus(t, e.led, id, "stopped")
}

func TestReviewedSameModelRefusedBeforeSideEffects(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	// Both seats answer, so a broken check lands the task and fails the
	// assertion below instead of waiting for a report.
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	r := reviewedReq()
	r.Reviewer = Lane{Harness: "fake", Model: ""}
	r.Model = ""
	_, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err == nil || !strings.Contains(err.Error(), "fake") {
		t.Fatalf("Run error = %v, want an independence error naming fake", err)
	}
	if tasks, _ := e.led.Tasks(); len(tasks) != 0 {
		t.Fatalf("tasks = %d, want none before refusal", len(tasks))
	}
	if len(e.git.worktrees) != 0 || e.herdr.panes != 0 {
		t.Fatalf("worktrees = %v, panes = %d; want none", e.git.worktrees, e.herdr.panes)
	}
}

func TestReviewedMissingOrMalformedVerdictStops(t *testing.T) {
	cases := map[string]string{
		"missing":       "looks good but no verdict",
		"lower case ok": "looks good\nVERDICT: ok",
		"empty reason":  "bad\nVERDICT: blocking:",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), text)
			// If a broken check treats the verdict as blocking, the fix round
			// gets an answer and the assertions below fail, not a hang.
			e.herdr.onPrompt = e.workerReportsAgain("fixed it")

			id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
			if err == nil {
				t.Fatal("Run: want an error for a missing or malformed verdict")
			}
			if len(e.git.landed) != 0 {
				t.Fatalf("landed = %v, want nothing landed", e.git.landed)
			}
			wantStatus(t, e.led, id, "stopped")
			if len(e.herdr.prompts) != 0 {
				t.Fatalf("worker was re-prompted: %v", e.herdr.prompts)
			}
		})
	}
}

func TestReviewedAgentNotStartedRelaunchesOnce(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = e.workerReports("did the thing")
	e.herdr.waitFails = func(n int) error {
		if n == 1 {
			return nil // the worker starts
		}
		return errors.New("agent_not_found")
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want an error when the reviewer never starts")
	}
	if e.herdr.runs != 3 {
		t.Fatalf("RunCommand calls = %d, want 3 (worker, reviewer, one relaunch)", e.herdr.runs)
	}
	wantStatus(t, e.led, id, "stopped")
	closedPane(t, e.herdr, "pane-1")
	closedPane(t, e.herdr, "pane-3")
	runs, _ := e.led.Runs(id)
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Reason.String != runReasonAgentNotStarted {
		t.Fatalf("reviewer run = %+v, want reason %s", last, runReasonAgentNotStarted)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

func TestReviewerPromptQuotesExeAndIsReadOnly(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.deps.Exe = "/Applications/Any Dir/anjir2"
	var reviewerPrompt string
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			reviewerPrompt = argv[len(argv)-1]
			_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
			return
		}
		e.workerReports("did the thing")(dir, argv)
	}

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq()); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(reviewerPrompt, "'/Applications/Any Dir/anjir2' report T-1") {
		t.Fatalf("reviewer prompt lacks the quoted exe: %q", reviewerPrompt)
	}
	if !strings.Contains(reviewerPrompt, "do NOT edit files") || !strings.Contains(reviewerPrompt, "do NOT commit") {
		t.Fatalf("reviewer prompt lacks the read-only rule: %q", reviewerPrompt)
	}
	if !strings.Contains(reviewerPrompt, "VERDICT: OK or VERDICT: blocking:") {
		t.Fatalf("reviewer prompt lacks the verdict contract: %q", reviewerPrompt)
	}
}

func TestReviewedValidationRefusesBeforeSideEffects(t *testing.T) {
	cases := map[string]struct {
		mutate func(*Request)
		want   string
	}{
		"unknown tier":        {func(r *Request) { r.Tier = "fast" }, "unknown tier"},
		"no reviewer lane":    {func(r *Request) { r.Reviewer = Lane{} }, "reviewer lane"},
		"unknown reviewer":    {func(r *Request) { r.Reviewer.Harness = "nope" }, "unknown reviewer harness"},
		"same harness, model": {func(r *Request) { r.Reviewer = Lane{Harness: "other", Model: ""}; r.Harness = "other" }, "must differ"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			r := reviewedReq()
			c.mutate(&r)
			_, err := Run(context.Background(), e.deps, e.repo, e.project, r)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("Run error = %v, want one containing %q", err, c.want)
			}
			if tasks, _ := e.led.Tasks(); len(tasks) != 0 {
				t.Fatalf("tasks = %d, want none", len(tasks))
			}
			if e.herdr.panes != 0 || len(e.git.worktrees) != 0 {
				t.Fatalf("side effects before refusal: panes %d, worktrees %v", e.herdr.panes, e.git.worktrees)
			}
		})
	}
}

func TestParseVerdict(t *testing.T) {
	cases := []struct {
		name string
		text string
		ok   bool
		line string
	}{
		{"ok", "fine\nVERDICT: OK", true, "VERDICT: OK"},
		{"blocking", "bug\nVERDICT: blocking: nil deref", false, "VERDICT: blocking: nil deref"},
		{"blocking before OK wins", "VERDICT: blocking: a\nVERDICT: OK", false, "VERDICT: blocking: a"},
		{"OK before blocking", "VERDICT: OK\nVERDICT: blocking: a", false, "VERDICT: blocking: a"},
		{"last blocking wins", "VERDICT: blocking: a\nVERDICT: blocking: b\nVERDICT: OK", false, "VERDICT: blocking: b"},
		{"lower case ok after blocking", "VERDICT: blocking: a\nVERDICT: ok", false, "VERDICT: blocking: a"},
		{"no reason before OK", "VERDICT: blocking\nVERDICT: OK", false, ""},
		{"other before OK", "VERDICT: OK\nVERDICT: maybe", false, ""},
		{"two OK", "VERDICT: OK\nVERDICT: OK", true, "VERDICT: OK"},
		{"lower case", "VERDICT: ok", false, ""},
		{"no reason", "VERDICT: blocking:", false, ""},
		{"absent", "no verdict here", false, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v, ok := parseVerdict(c.text)
			if ok != (c.line != "") {
				t.Fatalf("parseVerdict ok = %v, want %v", ok, c.line != "")
			}
			if ok && (v.ok != c.ok || v.line != c.line) {
				t.Fatalf("verdict = %+v, want ok %v line %q", v, c.ok, c.line)
			}
		})
	}
}

func TestReviewFixPromptTailsFindings(t *testing.T) {
	long := strings.Repeat("x", maxTailRunes) + "\nVERDICT: blocking: end"
	p := reviewFixPrompt(promptAgent("/bin/anjir2", "T-1"), long)
	if !strings.Contains(p, "VERDICT: blocking: end") {
		t.Fatal("fix prompt lost the verdict line")
	}
	if strings.Count(p, "x") > maxTailRunes {
		t.Fatal("fix prompt not tail-limited")
	}
}

// A reviewer must not change the worktree: the fix round commits whatever is
// left there and would land it. Both verdicts are refused when it is dirty.
func TestReviewerThatChangesTheWorktreeStopsTheTask(t *testing.T) {
	for _, verdictText := range []string{okVerdict, blockVerdict} {
		e := newEnv(t)
		withOther(&e)
		e.git.dirty = map[string]bool{}
		worker := e.workerReports("did the thing")
		reviewer := routeRuns(e, worker, verdictText)
		e.herdr.onRun = func(dir string, argv []string) {
			if strings.Contains(argv[len(argv)-1], reviewerMarker) {
				e.git.dirty[dir] = true // the reviewer wrote a file
			}
			reviewer(dir, argv)
		}
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")

		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil || !strings.Contains(err.Error(), "read-only") {
			t.Fatalf("verdict %q: err = %v, want the read-only violation", verdictText, err)
		}
		wantStatus(t, e.led, id, "stopped")
		if len(e.git.landed) != 0 {
			t.Fatalf("verdict %q: landed %v, want nothing", verdictText, e.git.landed)
		}
		if len(e.herdr.prompts) != 0 {
			t.Fatalf("verdict %q: the worker was prompted to fix after a dirty review", verdictText)
		}
		if got := eventLines(t, e.led, id, "escalate"); len(got) != 1 {
			t.Fatalf("verdict %q: escalate events = %v, want one", verdictText, got)
		}
		if len(e.git.removed) != 0 {
			t.Fatalf("verdict %q: worktree removed %v, want it kept", verdictText, e.git.removed)
		}
	}
}

// TestReviewedRunWithActorsPassesActorNamesToStartRun tests that a reviewed run
// with Request WriterActor and ReviewerActor passes these actor names to StartRun
// for the code-writer run and for the code-reviewer run.
func TestReviewedRunWithActorsPassesActorNamesToStartRun(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Roster = []config.Lane{
		{Harness: "fake", Model: "m1"},
		{Harness: "other", Model: "m2"},
	}

	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	req := reviewedReq()
	req.WriterActor = "Opick"
	req.ReviewerActor = "Sule"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}

	// Expect 2 runs: writer, reviewer (review)
	if len(runs) != 2 {
		t.Fatalf("runs = %d, want 2 (writer, review)", len(runs))
	}

	// First run: code-writer with WriterActor
	if runs[0].Role != "code-writer" {
		t.Errorf("run 0 role = %q, want code-writer", runs[0].Role)
	}
	if !runs[0].Actor.Valid || runs[0].Actor.String != "Opick" {
		t.Errorf("run 0 actor = %v, want Opick", runs[0].Actor)
	}

	// Second run: code-reviewer (review) with ReviewerActor
	if runs[1].Role != "code-reviewer" {
		t.Errorf("run 1 role = %q, want code-reviewer", runs[1].Role)
	}
	if !runs[1].Actor.Valid || runs[1].Actor.String != "Sule" {
		t.Errorf("run 1 actor = %v, want Sule", runs[1].Actor)
	}
}

// TestReviewedRunWithEmptyActorsPassesEmptyToStartRun tests that with empty actors,
// StartRun receives empty strings for the writer run, the review run and the
// verification run.
func TestReviewedRunWithEmptyActorsPassesEmptyToStartRun(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Roster = []config.Lane{
		{Harness: "fake", Model: "m1"},
		{Harness: "other", Model: "m2"},
	}

	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	req := reviewedReq()
	// Leave WriterActor and ReviewerActor empty (default)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	if n.review != 1 || n.verify != 1 {
		t.Fatalf("review launches = %+v, want one review and one verification", n)
	}

	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}

	// Expect 4 runs: writer, review, the fix round's own writer run, and the
	// verification of the fix.
	if len(runs) != 4 {
		t.Fatalf("runs = %d, want 4 (writer, review, fix, verification)", len(runs))
	}

	// Every run must have been started with an empty actor.
	for i, run := range runs {
		if run.Actor.Valid && run.Actor.String != "" {
			t.Errorf("run %d actor = %q, want empty", i, run.Actor.String)
		}
	}
}

// TestReviewedBlockingRunWithActorsPassesActorToBothReviewerRuns tests that
// with a blocking verdict and fix, the ReviewerActor is passed to BOTH the
// review run and the verification run.
func TestReviewedBlockingRunWithActorsPassesActorToBothReviewerRuns(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.project.Roster = []config.Lane{
		{Harness: "fake", Model: "m1"},
		{Harness: "other", Model: "m2"},
	}

	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	req := reviewedReq()
	req.WriterActor = "Opick"
	req.ReviewerActor = "Sule"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}

	// Expect 4 runs: writer, reviewer (review), the fix round's own writer
	// run, and reviewer (verification).
	if len(runs) != 4 {
		t.Fatalf("runs = %d, want 4 (writer, review, fix, verification)", len(runs))
	}

	// First run: code-writer with WriterActor
	if runs[0].Role != "code-writer" {
		t.Errorf("run 0 role = %q, want code-writer", runs[0].Role)
	}
	if !runs[0].Actor.Valid || runs[0].Actor.String != "Opick" {
		t.Errorf("run 0 actor = %v, want Opick", runs[0].Actor)
	}

	// Second run: code-reviewer (review) with ReviewerActor
	if runs[1].Role != "code-reviewer" {
		t.Errorf("run 1 role = %q, want code-reviewer", runs[1].Role)
	}
	if !runs[1].Actor.Valid || runs[1].Actor.String != "Sule" {
		t.Errorf("run 1 actor = %v, want Sule", runs[1].Actor)
	}

	// Third run: the fix round is a code-writer run on the same pane, model
	// and actor as the writer.
	if runs[2].Role != "code-writer" {
		t.Errorf("run 2 role = %q, want code-writer", runs[2].Role)
	}
	if !runs[2].Actor.Valid || runs[2].Actor.String != "Opick" {
		t.Errorf("run 2 actor = %v, want Opick", runs[2].Actor)
	}
	if runs[2].Pane != runs[0].Pane || runs[2].Model != runs[0].Model {
		t.Errorf("fix run = %+v, want the writer's pane and model", runs[2])
	}

	// Fourth run: code-reviewer (verification) with ReviewerActor
	if runs[3].Role != "code-reviewer" {
		t.Errorf("run 3 role = %q, want code-reviewer", runs[3].Role)
	}
	if !runs[3].Actor.Valid || runs[3].Actor.String != "Sule" {
		t.Errorf("run 3 actor = %v, want Sule", runs[3].Actor)
	}
}
