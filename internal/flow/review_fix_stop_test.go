package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// reviewFixTestRefusalT1 is the continue refusal of a task T-1 stopped by a
// failing test after its review fix, byte for byte.
const reviewFixTestRefusalT1 = `the last stop was a failing test after the review fix; continue does not run the tests again, and the review's one fix round is spent, so it goes to the user: close it with anjir2 close T-1 "<reason>", or relaunch it with anjir2 run "<task>" --supersedes T-1, which closes T-1 when it lands`

// TestPlanContinueNamesReviewFixTestStop: a stop whose cause is unset and
// whose escalate opens with "test failed after the review fix" is refused with
// its close and relaunch exits (GitHub #56, D-2510), also when a test and a
// scope failure stop together or a refused resume wrote its diagnostic after
// the stop. A scope-only stop, the gate's own fix round, a later stop without
// its escalate and an outside cause keep their texts.
func TestPlanContinueNamesReviewFixTestStop(t *testing.T) {
	const testLine = `test failed after the review fix: test command "go test ./...": exit status 1; worktree kept at /tmp/wt/T-1`
	today := "the last stop was not an outside cause (cause: unset)"
	stop := func(t *testing.T, cause, line string) (ContinueInput, *planLog) {
		in, log := planInputBase(t, TierReviewed)
		v := log.add("verdict", "VERDICT: blocking: parse drops the last byte")
		log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: v, Harness: "other", Model: "rev-model"})
		log.add("report", "fixed it")
		log.add("cause", cause)
		log.add("escalate", line)
		in.Request.Seat = "code-writer"
		in.Runs = []ledger.Run{{ID: 4, Task: "T-1", Role: "code-writer", Status: "done", StartedAt: "2026-01-01T00:00:02Z"}}
		in.Events = log.events
		return in, log
	}
	rows := []struct {
		name   string
		build  func(t *testing.T) ContinueInput
		reason string
	}{
		{name: "test failure", reason: reviewFixTestRefusalT1, build: func(t *testing.T) ContinueInput {
			in, _ := stop(t, causeUnset, testLine)
			return in
		}},
		{name: "test and scope failure", reason: reviewFixTestRefusalT1, build: func(t *testing.T) ContinueInput {
			in, _ := stop(t, causeUnset, `test failed after the review fix: test command "go test ./...": exit status 1; out of scope after the review fix: a.go`)
			return in
		}},
		{name: "refused resume after it", reason: reviewFixTestRefusalT1, build: func(t *testing.T) ContinueInput {
			in, log := stop(t, causeUnset, testLine)
			log.add("escalate", resumeRefused+"run 4 (code-writer) is not running")
			in.Events = log.events
			return in
		}},
		{name: "scope only", reason: "the last stop was not an outside cause (cause: scope)", build: func(t *testing.T) ContinueInput {
			in, _ := stop(t, causeScope, "out of scope after the review fix: a.go; worktree kept at /tmp/wt/T-1")
			return in
		}},
		{name: "the gate's own fix round", reason: today, build: func(t *testing.T) ContinueInput {
			in, _ := stop(t, causeUnset, `test failed after the fix: test command "go test ./...": exit status 1`)
			return in
		}},
		{name: "a later stop without its escalate", reason: today, build: func(t *testing.T) ContinueInput {
			in, log := stop(t, causeUnset, testLine)
			log.add("cause", causeUnset)
			in.Events = log.events
			return in
		}},
		{name: "outside cause", reason: "stopped inside the fix stage; continue cannot pick that up yet", build: func(t *testing.T) ContinueInput {
			in, _ := stop(t, causeOutside, testLine)
			return in
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			plan := PlanContinue(row.build(t))
			if plan.Next != "" || plan.Reason != row.reason {
				t.Fatalf("plan = %+v, want refusal %q", plan, row.reason)
			}
		})
	}
}

// TestContinueRefusesReviewFixTestStop: a reviewed task that a real run
// stopped on a failing test after its review fix is refused by a plain
// continue with the close and relaunch exits, and nothing is written.
func TestContinueRefusesReviewFixTestStop(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	calls := 0
	e.deps.TestRunner = func(context.Context, string, string) (string, error) {
		calls++
		if calls == 1 {
			return "ok", nil
		}
		return "FAIL", errors.New("exit status 1")
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if id != "T-1" {
		t.Fatalf("Run id = %q, want T-1", id)
	}
	if err == nil || !strings.Contains(err.Error(), "test failed after the review fix") {
		t.Fatalf("Run error = %v, want the review-fix test failure", err)
	}
	before := len(kinds(t, e.led, id))
	got := continueRefusal(t, e, id, reviewFixTestRefusalT1)
	if want := continueRefused + reviewFixTestRefusalT1; got != want {
		t.Fatalf("refusal = %q, want %q", got, want)
	}
	if after := len(kinds(t, e.led, id)); after != before {
		t.Fatalf("events = %d, want %d: a refusal writes nothing", after, before)
	}
	wantStatus(t, e.led, id, "stopped")
}
