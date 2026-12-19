package flow

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/report"
)

// verifyBlock is the second reviewer's report, so a run ends at its
// verification.
const verifyBlock = "the fix misses the empty input\nVERDICT: blocking: empty input still drops a byte"

// spentT1 is the refusal of T-1 once its fix round ran.
const spentT1 = "the last stop was a blocking verification; its one fix round after a blocking verification is spent"

// verifyNextT1 is the next step a task T-1 stopped by a blocking verification
// is given.
const verifyNextT1 = "continue it once with anjir2 continue T-1 --fix-ok D-n, the user's or a delegate's yes to the question fix: continue T-1: (one fix round on the kept worktree, then one verification)"

// runToVerifyStop runs a reviewed task whose review blocks, whose fix passes
// the gate and whose verification blocks, and returns its id.
func runToVerifyStop(t *testing.T, e env) string {
	t.Helper()
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyBlock, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || n.verify != 1 {
		t.Fatalf("Run error = %v, verifications %d; want a stop by the verification", err, n.verify)
	}
	wantStatus(t, e.led, id, "stopped")
	return id
}

// TestContinueNamesVerificationStop: a plain continue of a task that a real
// run stopped at a blocking verification is refused with a text that names
// that stop and the --fix-ok step, and it changes nothing.
func TestContinueNamesVerificationStop(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := runToVerifyStop(t, e)
	runs := e.herdr.runs
	want := continueRefused + "the last stop was a blocking verification; " + verifyNextT1
	if got := continueRefusal(t, e, id, want); got != want {
		t.Fatalf("refusal = %q, want %q", got, want)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != runs {
		t.Fatalf("the refused continue launched %d panes", e.herdr.runs-runs)
	}
}

// TestPlanContinueNamesVerificationStop pins the plan rows: only a newest
// stop whose own escalate holds a blocking verdict, in any form parseVerdict
// accepts, gets the text. A newer gate stop after the review fix gets its own
// refusal; a later stop without its escalate, a newer stop of another kind, a
// verdict parseVerdict rejects and a size stop keep today's
// text; an outside stop after it continues.
func TestPlanContinueNamesVerificationStop(t *testing.T) {
	const escalate = "verification: VERDICT: blocking: empty input still drops a byte; worktree kept at /tmp/wt/T-1"
	verifyStop := func(t *testing.T, line string) (ContinueInput, *planLog) {
		in, log := planInputBase(t, TierReviewed)
		v := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
		log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: v, Harness: "other", Model: "rev-model"})
		log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-a", ReportID: log.add("report", "fixed"), Harness: "fake", Model: "model-a"})
		log.add("verdict", "verify: VERDICT: blocking: empty input still drops a byte")
		log.add("cause", causeUnset)
		log.add("escalate", line)
		in.Events = log.events
		return in, log
	}
	refusal := "the last stop was a blocking verification; " + verifyNextT1
	today := "the last stop was not an outside cause (cause: unset)"
	rows := []struct {
		name   string
		build  func(t *testing.T) ContinueInput
		next   ContinueNext
		reason string
	}{
		{name: "verification stop", reason: refusal, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t, escalate)
			return in
		}},
		{name: "verdict without the space", reason: refusal, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t, "verification: VERDICT:blocking: empty input still drops a byte; worktree kept at /tmp/wt/T-1")
			return in
		}},
		{name: "lower-case verdict", reason: today, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t, "verification: verdict: blocking: empty input still drops a byte")
			return in
		}},
		{name: "verdict without a reason", reason: today, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t, "verification: VERDICT: blocking:")
			return in
		}},
		{name: "a later stop without its escalate", reason: today, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t, escalate)
			log.add("cause", causeUnset)
			in.Events = log.events
			return in
		}},
		{name: "gate stop after it", reason: reviewFixTestRefusalT1, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t, escalate)
			log.add("cause", causeUnset)
			log.add("escalate", "test failed after the review fix; worktree kept at /tmp/wt/T-1")
			in.Events = log.events
			return in
		}},
		{name: "outside stop after it", next: NextVerify, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t, escalate)
			log.add("cause", causeOutside)
			in.Events = log.events
			return in
		}},
		{name: "resume refusal after it", reason: refusal, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t, escalate)
			log.add("escalate", resumeRefused+"run 3 (code-writer) is not running")
			in.Events = log.events
			return in
		}},
		{name: "size stop", reason: "the last stop was a size stop; continue it only with --size-ok D-n, the user's or a delegate's yes to the question size: continue T-1:", build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t, escalate)
			log.add("cause", causeUnset)
			log.add("escalate", sizePrefix+" over the cap")
			in.Events = log.events
			return in
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			plan := PlanContinue(row.build(t))
			if row.reason != "" {
				if plan.Next != "" || plan.Reason != row.reason {
					t.Fatalf("plan = %+v, want refusal %q", plan, row.reason)
				}
				return
			}
			if plan.Reason != "" || plan.Next != row.next {
				t.Fatalf("plan = %+v, want next %q", plan, row.next)
			}
		})
	}
}

// TestContinueNamesVerificationStopAfterRefusedResume: a crashed continue
// whose Resume is then refused leaves the refusal row after the stop's own
// cause and escalate. That row is a diagnostic, not a new stop, so a plain
// continue still refuses with the blocking verification and its --fix-ok step
// (R4) instead of running a verification with no fix.
func TestContinueNamesVerificationStopAfterRefusedResume(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	id := runToVerifyStop(t, e)
	pid, _, _ := e.led.ClientPID(id)
	if won, err := e.led.ClaimTask(id, pid, pid+1, "stopped"); err != nil || !won {
		t.Fatalf("ClaimTask = %v, %v", won, err)
	}
	deadClient(&e)
	// A cancelled context ends a wrongly resumed writer at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Resume(ctx, e.deps, e.repo, e.project, id); err == nil {
		t.Fatal("Resume: want a refusal for the crashed continue with no running run")
	}
	runs := e.herdr.runs
	continueRefusal(t, e, id, "the last stop was a blocking verification; "+verifyNextT1)
	if e.herdr.runs != runs {
		t.Fatalf("the refused continue launched %d panes", e.herdr.runs-runs)
	}
}

// TestContinueFixOKAfterVerificationStop: a task stopped by a blocking
// verification is refused a plain continue with the --fix-ok step; with
// --fix-ok it takes one fix round in a new writer session with the
// verification's points and one verification by the reviewer that judged,
// with no review and no brief round. An OK lands it; a second blocking
// verification stops it for good: every later continue, with or without a
// new answer, is refused with the user's close or relaunch. A continue that
// died after its claim and before its dispatch spent nothing: a plain continue
// is still refused, and the answer still opens the round.
func TestContinueFixOKAfterVerificationStop(t *testing.T) {
	for _, tc := range []struct {
		name, second string
		crash        bool
	}{{"verified lands", verifyOK, false}, {"second block stops for good", verifyBlock, false}, {"crash between claim and dispatch", verifyOK, true}} {
		second, ok := tc.second, tc.second == verifyOK
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			id := runToVerifyStop(t, e)
			if tc.crash {
				pid, _, _ := e.led.ClientPID(id)
				if won, err := e.led.ClaimTask(id, pid, pid+1, "stopped"); err != nil || !won {
					t.Fatalf("ClaimTask = %v, %v", won, err)
				}
				deadClient(&e)
			}
			continueRefusal(t, e, id, "the last stop was a blocking verification; continue it once with anjir2 continue T-1 --fix-ok D-n, the user's or a delegate's yes to the question fix: continue T-1: (one fix round on the kept worktree, then one verification)")

			var n reviewLaunches
			e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed the empty input"), okVerdict, second, &n)
			runs := e.herdr.runs
			line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{FixOK: "D-7"})
			if ok != (err == nil) {
				t.Fatalf("ContinueWith error = %v, want a stop only on the second block", err)
			}
			if ok && line != "continue T-1: review fix after a blocking verification (1 of 3)" {
				t.Fatalf("line = %q", line)
			}
			if n.review != 0 || n.verify != 1 || e.herdr.runs-runs != 2 {
				t.Fatalf("launches = %+v, %d runs; want the fix writer and one verification", n, e.herdr.runs-runs)
			}
			fix := e.herdr.argvs[runs]
			if p := fix[len(fix)-1]; !strings.Contains(p, continueFixNote) || !strings.Contains(p, "empty input still drops a byte") {
				t.Fatalf("fix prompt lacks the continue note or the verification's points:\n%s", p)
			}
			verify, dispatch := e.herdr.argvs[runs+1], eventLines(t, e.led, id, "dispatch")
			if !hasPair(verify, "--model", "rev-model") || !containsLine(dispatch, "continue: at review fix after a blocking verification by D-7 (1 of 3)") {
				t.Fatalf("verification argv = %q, dispatch = %q; want the reviewer that judged and the fix line", verify, dispatch)
			}
			if ok {
				wantStatus(t, e.led, id, "done")
				if len(e.git.landed) != 1 {
					t.Fatalf("landed = %v, want one landing", e.git.landed)
				}
				return
			}
			wantStatus(t, e.led, id, "stopped")
			if len(e.git.landed) != 0 {
				t.Fatalf("landed = %v, want none", e.git.landed)
			}
			spent := `the last stop was a blocking verification; its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close T-1 "<reason>", or relaunch it with anjir2 run --supersedes T-1`
			continueRefusal(t, e, id, spent)
			if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{FixOK: "D-8"}); err == nil || !strings.Contains(err.Error(), spent) {
				t.Fatalf("second --fix-ok = %v, want %q", err, spent)
			}
		})
	}
}

// TestPlanContinueFixOK pins the fix answer's plan rows: it is refused on any
// stop but a blocking verification and after a crash, it needs the "fixed"
// checkpoint after a review, and a continue after an outside stop inside the
// verification's fix round is refused while one after it verifies.
func TestPlanContinueFixOK(t *testing.T) {
	verifyStop := func(t *testing.T) (ContinueInput, *planLog) {
		in, log := planInputBase(t, TierReviewed)
		v := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
		log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: v, Harness: "other", Model: "rev-model"})
		log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-a", ReportID: log.add("report", "fixed"), Harness: "fake", Model: "model-a"})
		log.add("verdict", "verify: VERDICT: blocking: empty input still drops a byte")
		log.add("cause", causeUnset)
		log.add("escalate", "verification: VERDICT: blocking: empty input still drops a byte; worktree kept at /tmp/wt/T-1")
		in.Events = log.events
		return in, log
	}
	// secondBlock is the round's second blocking verdict, before its stop or
	// after it.
	secondBlock := func(t *testing.T, stopped bool) (ContinueInput, *planLog) {
		in, log := verifyStop(t)
		log.add("dispatch", verifyFixDispatch+" by D-7 (1 of 3)")
		log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-a", ReportID: log.add("report", "fixed again"), Harness: "fake", Model: "model-a"})
		log.add("verdict", "verify: VERDICT: blocking: still drops a byte")
		if stopped {
			log.add("cause", causeUnset)
			log.add("escalate", "verification: VERDICT: blocking: still drops a byte")
		}
		in.Events = log.events
		return in, log
	}
	rows := []struct {
		name   string
		build  func(t *testing.T) ContinueInput
		next   ContinueNext
		reason string
	}{
		{name: "verification stop", next: NextReviewFix, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t)
			in.FixOK = true
			return in
		}},
		{name: "gate stop", reason: fixOKStopRefusal, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t)
			log.add("cause", causeUnset)
			log.add("escalate", "test failed after the review fix; worktree kept at /tmp/wt/T-1")
			in.Events, in.FixOK = log.events, true
			return in
		}},
		{name: "crash between claim and dispatch", next: NextReviewFix, build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t)
			in.Task.Status, in.ClientDead, in.FixOK = "working", true, true
			return in
		}},
		{name: "plain continue after that crash", reason: "the last stop was a blocking verification; continue it once with anjir2 continue T-1 --fix-ok D-n", build: func(t *testing.T) ContinueInput {
			in, _ := verifyStop(t)
			in.Task.Status, in.ClientDead = "working", true
			return in
		}},
		{name: "crash after the second block", reason: spentT1, build: func(t *testing.T) ContinueInput {
			in, _ := secondBlock(t, false)
			in.Task.Status, in.ClientDead = "working", true
			return in
		}},
		{name: "fix answer after that crash", reason: spentT1, build: func(t *testing.T) ContinueInput {
			in, _ := secondBlock(t, false)
			in.Task.Status, in.ClientDead, in.FixOK = "working", true, true
			return in
		}},
		{name: "spent round before a hand writer", reason: spentT1, build: func(t *testing.T) ContinueInput {
			in, _ := secondBlock(t, true)
			in.Request.Seat = "code-writer"
			in.Runs = []ledger.Run{{ID: 9, Task: "T-1", Role: "code-writer", Origin: ledger.OriginHand, Status: "done"}}
			return in
		}},
		{name: "no fixed checkpoint", reason: `the blocking verification left no "fixed" checkpoint after a review`, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t)
			log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: 1, Harness: "other", Model: "rev-model"})
			log.add("cause", causeUnset)
			log.add("escalate", "verification: VERDICT: blocking: again")
			in.Events, in.FixOK = log.events, true
			return in
		}},
		{name: "outside stop inside the fix round", reason: "stopped inside the fix stage; continue cannot pick that up yet", build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t)
			log.add("dispatch", verifyFixDispatch+" by D-7 (1 of 3)")
			log.add("cause", causeOutside)
			in.Events = log.events
			return in
		}},
		{name: "outside stop after the fix round", next: NextVerify, build: func(t *testing.T) ContinueInput {
			in, log := verifyStop(t)
			log.add("dispatch", verifyFixDispatch+" by D-7 (1 of 3)")
			log.checkpoint(t, checkpoint{Stage: "fixed", SHA: "sha-a", ReportID: log.add("report", "fixed again"), Harness: "fake", Model: "model-a"})
			log.add("cause", causeOutside)
			in.Events = log.events
			return in
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			plan := PlanContinue(row.build(t))
			if row.reason != "" {
				if plan.Next != "" || !strings.Contains(plan.Reason, row.reason) {
					t.Fatalf("plan = %+v, want refusal %q", plan, row.reason)
				}
				return
			}
			if plan.Reason != "" || plan.Next != row.next || plan.VerifyFix != (row.next == NextReviewFix) {
				t.Fatalf("plan = %+v, want next %q", plan, row.next)
			}
			if row.next == NextReviewFix && plan.Reviewer != (Lane{Harness: "other", Model: "rev-model"}) {
				t.Fatalf("reviewer = %+v, want the lane that reviewed", plan.Reviewer)
			}
		})
	}
}

// TestResumeRefusesVerificationFixWriter: a writer that is the fix round
// after a blocking verification is not resumed, since a resume would review
// it again from the start; the refusal names the user's close or relaunch and
// leaves the task as it was.
func TestResumeRefusesVerificationFixWriter(t *testing.T) {
	e := resumeEnv(t)
	deadClient(&e)
	id := seedResume(t, e, "working")
	if err := e.led.AddEvent(id, "dispatch", verifyFixDispatch+" by D-7 (1 of 3)"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}

	// A cancelled context ends a wrongly resumed writer at once.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Resume(ctx, e.deps, e.repo, e.project, id)
	want := resumeRefused + `the running writer is the fix round after a blocking verification, which resume cannot pick up; its one fix round after a blocking verification is spent, so it goes to the user: close it with anjir2 close T-1 "<reason>", or relaunch it with anjir2 run --supersedes T-1`
	if err == nil || err.Error() != want {
		t.Fatalf("Resume error = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "working")
	if pid, _, _ := e.led.ClientPID(id); pid != 100 {
		t.Fatalf("client pid = %d, want the dead client's 100 kept", pid)
	}
}

// TestContinueFixOKJudgedReport: the round's writer gets the report the
// verification judged: a reviewer file filed after it, unconsumed, changes
// nothing, and with that report gone the continue is refused and launches
// nothing, never falling back to the review's older report.
func TestContinueFixOKJudgedReport(t *testing.T) {
	for _, gone := range []bool{false, true} {
		t.Run(map[bool]string{false: "newer unconsumed file", true: "judged report missing"}[gone], func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			id := runToVerifyStop(t, e)
			if gone {
				if err := os.Remove(report.ReviewerReports(e.deps.ReportDir, id)[0].Path); err != nil {
					t.Fatal(err)
				}
			} else if err := report.Write(e.deps.ReportDir, id, "reviewer", "stray point\nVERDICT: blocking: stray"); err != nil {
				t.Fatal(err)
			}
			var n reviewLaunches
			e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed the empty input"), okVerdict, verifyOK, &n)
			runs := e.herdr.runs
			_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{FixOK: "D-7"})
			if gone {
				want := continueRefused + "the report the blocking verification judged is missing; continue cannot read its findings"
				if err == nil || err.Error() != want || e.herdr.runs != runs {
					t.Fatalf("ContinueWith = %v, %d launches; want %q and none", err, e.herdr.runs-runs, want)
				}
				return
			}
			if err != nil {
				t.Fatalf("ContinueWith: %v", err)
			}
			if p := e.herdr.argvs[runs]; strings.Contains(p[len(p)-1], "stray point") || !strings.Contains(p[len(p)-1], "empty input still drops a byte") {
				t.Fatalf("fix prompt is not the judged report's:\n%s", p[len(p)-1])
			}
		})
	}
}
