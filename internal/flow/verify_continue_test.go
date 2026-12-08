package flow

import (
	"context"
	"testing"
)

// verifyBlock is the second reviewer's report, so a run ends at its
// verification.
const verifyBlock = "the fix misses the empty input\nVERDICT: blocking: empty input still drops a byte"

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
// accepts, gets the text. A later stop without its escalate, a newer stop of
// another kind, a verdict parseVerdict rejects and a size stop keep today's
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
		{name: "gate stop after it", reason: today, build: func(t *testing.T) ContinueInput {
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
