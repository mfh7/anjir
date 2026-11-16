package flow

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// verificationMarker is in the verification prompt only, not in the first review.
const verificationMarker = "this is the verification of a fix"

// reviewLaunches counts the reviewer launches: the first review and the
// verification of the fix.
type reviewLaunches struct{ review, verify int }

// verifyRoutes answers the first review with first and the verification with
// second; the worker is served by worker. It counts each launch in n.
func verifyRoutes(e env, worker func(dir string, argv []string), first, second string, n *reviewLaunches) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			worker(dir, argv)
			return
		}
		text := first
		if strings.Contains(p, verificationMarker) {
			n.verify++
			text = second
		} else {
			n.review++
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			role := "reviewer"
			if strings.Contains(p, verificationMarker) {
				role = "reviewer"
			}
			_ = report.Write(e.reportDir, m[1], role, text)
		}
	}
}

const verifyOK = "the fix holds\nVERDICT: OK"

// Blocking review, one fix, OK verification: the task lands. Panes are the
// worker (pane-1), the review (pane-2) and the verification (pane-3).
func TestVerifiedBlockingFixLandsAfterVerifyOK(t *testing.T) {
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
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one each", n.review, n.verify)
	}
	if e.herdr.runs != 3 {
		t.Fatalf("RunCommand calls = %d, want 3 (worker, review, verification)", e.herdr.runs)
	}
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantStatus(t, e.led, id, "done")
	closedPane(t, e.herdr, "pane-2")
	closedPane(t, e.herdr, "pane-3")
	if got := eventLines(t, e.led, id, "dispatch"); !strings.HasPrefix(got[len(got)-1], "verification reviewer other/rev-model pane pane-3") {
		t.Fatalf("last dispatch = %q, want the verification reviewer pane", got[len(got)-1])
	}
	verdicts := eventLines(t, e.led, id, "verdict")
	if len(verdicts) != 2 || verdicts[0] != "VERDICT: blocking: parse drops the last byte" || verdicts[1] != "verify: VERDICT: OK" {
		t.Fatalf("verdict events = %q", verdicts)
	}
	runs, err := e.led.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	// Four runs: the writer's first, the review, the fix round's own writer
	// run, and the verification reviewer.
	wantRoles := []string{"code-writer", "code-reviewer", "code-writer", "code-reviewer"}
	if len(runs) != len(wantRoles) {
		t.Fatalf("runs = %+v, want %d runs", runs, len(wantRoles))
	}
	for i, want := range wantRoles {
		if runs[i].Role != want || runs[i].Status != "done" || !runs[i].EndedAt.Valid {
			t.Fatalf("run %d = %+v, want role %s, status done and an ended time", i, runs[i], want)
		}
	}
}

// Blocking review, one fix, blocking verification: the task stops naming the
// verification, nothing lands, the worktree is kept, and there is no third
// launch.
func TestVerifiedBlockingFixStopsWhenVerificationBlocks(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	still := "the fix still drops the last byte\nVERDICT: blocking: the fix still drops the last byte"
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, still, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want an error when the verification blocks")
	}
	wantEvents(t, e.led, id, "tier", "dispatch", "report", "test", "dispatch", "verdict",
		"dispatch", "dispatch", "report", "test", "dispatch", "verdict", "escalate")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.Contains(esc[0], "verification: VERDICT: blocking: the fix still drops") {
		t.Fatalf("escalate = %q, want the verification reason", esc)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	if n.review != 1 || n.verify != 1 || e.herdr.runs != 3 {
		t.Fatalf("launches review %d verify %d, RunCommand %d; want one review, one verification, no third", n.review, n.verify, e.herdr.runs)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	if len(e.git.removed) != 0 {
		t.Fatalf("worktree removed = %v, want it kept", e.git.removed)
	}
	if _, err := os.Stat(e.herdr.dir); err != nil {
		t.Fatalf("worktree gone: %v", err)
	}
	wantStatus(t, e.led, id, "stopped")
	closedPane(t, e.herdr, "pane-1")
	closedPane(t, e.herdr, "pane-2")
	closedPane(t, e.herdr, "pane-3")
	runs, _ := e.led.Runs(id)
	// Every run ended with the report that answered it, the blocking
	// verification included: it delivered a verdict, and the stop is the
	// task's, not an open run's. Nothing stays running.
	if len(runs) != 4 {
		t.Fatalf("runs = %+v, want four runs", runs)
	}
	for i, run := range runs {
		if run.Status != "done" || !run.EndedAt.Valid {
			t.Fatalf("run %d = %+v, want done with an ended time", i, run)
		}
	}
}

// The verification prompt carries the findings of the first review, the scope,
// the diffstat, the run-it-yourself rule, the process rule and the first-line
// verdict template.
func TestVerificationPromptCarriesFindingsScopeAndRunRule(t *testing.T) {
	p := verifyPrompt("", reviewTextRule, "fix x", promptAgent("/Applications/Any Dir/anjir2", "T-1"), "main", []string{"frontend/"},
		" frontend/a.ts | 2 +-", "found a bug\nVERDICT: blocking: parse drops the last byte")
	for _, want := range []string{
		"parse drops the last byte",
		"frontend/",
		"frontend/a.ts | 2 +-",
		"check ONLY",
		"by running the project, not by reading the diff",
		"any finding that is not fixed is a blocking finding",
		"PYTHONDONTWRITEBYTECODE=1",
		"read-only reviewer",
		"never kill processes by name or pattern",
		"VERDICT: OK or VERDICT: blocking:",
		"FIRST line",
		"'/Applications/Any Dir/anjir2' report T-1",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("verification prompt lacks %q:\n%s", want, p)
		}
	}
}

// The findings in the verification prompt are tail-limited, and the verdict
// line at their end is kept.
func TestVerifyPromptTailsFindings(t *testing.T) {
	long := strings.Repeat("ü", 3*maxTailRunes) + "\nVERDICT: blocking: end"
	p := verifyPrompt("", reviewTextRule, "fix x", promptAgent("/bin/anjir2", "T-1"), "main", nil, "a | 1 +", long)
	if !strings.Contains(p, "VERDICT: blocking: end") {
		t.Fatal("verification prompt lost the verdict line of the findings")
	}
	if n := strings.Count(p, "ü"); n > maxTailRunes {
		t.Fatalf("findings in the prompt = %d runes, want at most %d", n, maxTailRunes)
	}
}

// A verification reviewer that changes the worktree stops the task.
func TestVerificationReviewerChangingTheWorktreeStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.git.dirty = map[string]bool{}
	var n reviewLaunches
	route := verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], verificationMarker) {
			e.git.dirty[dir] = true
		}
		route(dir, argv)
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("err = %v, want the read-only violation", err)
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 || len(e.herdr.prompts) != 1 {
		t.Fatalf("landed %v, prompts %d; want nothing landed after one fix", e.git.landed, len(e.herdr.prompts))
	}
}

// A verification reviewer whose report has no valid verdict line stops the task.
func TestVerificationMissingOrMalformedVerdictStops(t *testing.T) {
	cases := map[string]string{
		"missing":       "the fix looks fine but no verdict",
		"lower case ok": "fine\nVERDICT: ok",
		"empty reason":  "bad\nVERDICT: blocking:",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			var n reviewLaunches
			e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, text, &n)
			e.herdr.onPrompt = e.workerReportsAgain("fixed it")

			id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
			if err == nil || !strings.Contains(err.Error(), "no valid VERDICT line") {
				t.Fatalf("err = %v, want the missing verdict", err)
			}
			wantStatus(t, e.led, id, "stopped")
			if len(e.git.landed) != 0 || len(e.herdr.prompts) != 1 {
				t.Fatalf("landed %v, prompts %d; want nothing landed after one fix", e.git.landed, len(e.herdr.prompts))
			}
		})
	}
}

// A verification reviewer whose agent never starts is relaunched once, then the
// task stops as agent-not-started.
func TestVerificationAgentNotStartedRelaunchesOnceThenStops(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	// Starts: worker 1, review 2 succeed; verification 3 and its relaunch 4 fail.
	e.herdr.waitFails = func(k int) error {
		if k >= 3 {
			return errors.New("agent_not_found")
		}
		return nil
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run: want an error when the verification reviewer never starts")
	}
	if e.herdr.runs != 4 || n.verify != 2 {
		t.Fatalf("RunCommand = %d, verification launches = %d; want 4 and 2 (one relaunch)", e.herdr.runs, n.verify)
	}
	wantStatus(t, e.led, id, "stopped")
	closedPane(t, e.herdr, "pane-3")
	closedPane(t, e.herdr, "pane-4")
	runs, _ := e.led.Runs(id)
	last := runs[len(runs)-1]
	if last.Role != "code-reviewer" || last.Reason.String != runReasonAgentNotStarted {
		t.Fatalf("verification run = %+v, want reason %s", last, runReasonAgentNotStarted)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// The stall guard covers the verification wait: one interrupt of the
// verification pane, then the task stops.
func TestGuardCoversTheVerificationWait(t *testing.T) {
	verifying := false
	e := reviewerGuardEnv(t, func(h string) (time.Time, error) {
		if h == "other" && verifying {
			return time.Time{}, nil // the verification reviewer is silent
		}
		return time.Now(), nil
	})
	withOther(&e)
	var n reviewLaunches
	route := verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onRun = func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], verificationMarker) {
			verifying = true // and no report: the reviewer stays silent
			n.verify++
			return
		}
		route(dir, argv)
	}
	e.herdr.onPrompt = func(text string) {
		if strings.Contains(text, "an independent review of your work") {
			_ = report.Write(e.reportDir, "T-1", "", "fixed it")
		}
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run succeeded; want the silent verification reviewer stopped")
	}
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-3" {
		t.Fatalf("interrupts = %v, want the verification pane once", e.herdr.interrupts)
	}
	if n := stallLines(t, e, id, "stalled 50ms"); n != 1 {
		t.Fatalf("stall events = %d; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
	wantStatus(t, e.led, id, "stopped")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// A fix that still fails the tests or leaves the scope stops before any
// verification is launched.
func TestFixThatFailsTheGateStopsBeforeVerification(t *testing.T) {
	t.Run("tests", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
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
			t.Fatal("Run: want an error")
		}
		if n.verify != 0 || e.herdr.runs != 2 {
			t.Fatalf("verification launches = %d, RunCommand = %d; want none and 2", n.verify, e.herdr.runs)
		}
		wantStatus(t, e.led, id, "stopped")
	})
	t.Run("scope", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it, and touched tally")
		e.git.changed = changedSeq(nil, []string{"tally/db.py"})
		req := reviewedReq()
		req.Scope = []string{"frontend/"}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
		if err == nil || !strings.Contains(err.Error(), "out of scope after the review fix") {
			t.Fatalf("Run error = %v, want out of scope after the review fix", err)
		}
		if n.verify != 0 || e.herdr.runs != 2 {
			t.Fatalf("verification launches = %d, RunCommand = %d; want none and 2", n.verify, e.herdr.runs)
		}
		wantStatus(t, e.led, id, "stopped")
	})
}

// The first review and the verification both open with the code-reviewer
// profile: each reviewer launch gets the profile of its seat.
func TestVerificationPromptOpensWithReviewerProfile(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	const profile = "REVIEWER-PROFILE-V"
	var n reviewLaunches
	route := verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	var reviewPrompts []string
	e.herdr.onRun = func(dir string, argv []string) {
		if p := argv[len(argv)-1]; strings.Contains(p, reviewerMarker) {
			reviewPrompts = append(reviewPrompts, p)
		}
		route(dir, argv)
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	req := reviewedReq()
	req.ReviewerProfile = profile

	if _, err := Run(context.Background(), e.deps, e.repo, e.project, req); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(reviewPrompts) != 2 || !strings.Contains(reviewPrompts[1], verificationMarker) {
		t.Fatalf("reviewer prompts = %d, want the review and then the verification", len(reviewPrompts))
	}
	for i, p := range reviewPrompts {
		if !strings.HasPrefix(p, profile) {
			t.Errorf("reviewer prompt %d does not open with the profile: %.60q", i, p)
		}
	}
}

// TestVerificationLateWorkerReportIsIgnored proves that a worker report filed
// while the verification reviewer waits is not consumed by the reviewer wait.
// This is the regression test for the original bug where a late worker report
// was consumed by the verification wait, causing "no valid VERDICT line".
func TestVerificationLateWorkerReportIsIgnored(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		text := blockVerdict
		if strings.Contains(p, verificationMarker) {
			n.verify++
			// File a late worker report while verification waits
			if err := report.Write(e.reportDir, "T-1", "", "late worker report after verification started"); err != nil {
				t.Fatal(err)
			}
			text = verifyOK
		} else {
			n.review++
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			_ = report.Write(e.reportDir, m[1], "reviewer", text)
		}
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if n.review != 1 || n.verify != 1 {
		t.Fatalf("reviewer launches = review %d, verify %d; want one each", n.review, n.verify)
	}
	// The late worker report should still be on disk, unconsumed
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	lateReport, err := report.Wait(ctx, e.reportDir, "T-1", "", time.Millisecond)
	if err != nil || lateReport != "late worker report after verification started" {
		t.Fatalf("late worker report = %q, %v; want it unconsumed", lateReport, err)
	}
	// Verify the verdict events show the verification OK
	verdicts := eventLines(t, e.led, id, "verdict")
	if len(verdicts) != 2 || verdicts[1] != "verify: VERDICT: OK" {
		t.Fatalf("verdict events = %q, want verification OK as second", verdicts)
	}
}
