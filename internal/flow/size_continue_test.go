package flow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// sizeStopLine is the escalate line the size check leaves; sizeAskRefusal is
// the plan's answer to a size stop that carries no answer.
const (
	sizeStopLine   = "size: 15 changed lines (code and tests) over the ticket cap 10; split the ticket by testable behaviour; worktree kept at /tmp/wt/T-1"
	sizeAskRefusal = "the last stop was a size stop; continue it only with --size-ok D-n, the user's or a delegate's yes to the question size: continue T-1:"
	sizeOKRefusal  = "--size-ok continues only a size stop or an outside stop; the last stop of this task was neither"
)

// seedSizeStop leaves a task stopped by its size check after its "tested"
// checkpoint, the branch tip at that checkpoint's sha.
func seedSizeStop(t *testing.T, e env, r Request) string {
	t.Helper()
	id, _ := seedStopped(t, e, r)
	addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	stopCauseUnset(t, e, id)
	if err := e.led.AddEvent(id, "escalate", sizeStopLine); err != nil {
		t.Fatalf("AddEvent escalate: %v", err)
	}
	return id
}

// TestPlanContinueSizeStop pins the plan of a size stop: the answer continues
// it from "tested", a stored answer continues a plain continue, and every
// other stop is refused with its own text.
func TestPlanContinueSizeStop(t *testing.T) {
	tests := []struct {
		name     string
		tier     string
		cause    string
		escalate string
		sizeOK   bool
		stored   string
		next     ContinueNext
		reason   string
	}{
		{"size stop with the answer, one-shot", TierOneShot, causeUnset, sizeStopLine, true, "", NextLand, ""},
		{"size stop with the answer, reviewed", TierReviewed, causeUnset, sizeStopLine, true, "", NextReview, ""},
		{"size stop without the answer", TierOneShot, causeUnset, sizeStopLine, false, "", "", sizeAskRefusal},
		{"size stop whose answer a crashed client stored", TierOneShot, causeUnset, sizeStopLine, false, "D-7", NextLand, ""},
		{"outside stop with the answer", TierOneShot, "", "", true, "", NextLand, ""},
		{"a flow stop with the answer", TierOneShot, causeUnset, "scope: out of scope after the fix; worktree kept at /tmp/wt/T-1", true, "", "", sizeOKRefusal},
		{"a flow stop without the answer", TierOneShot, causeUnset, "scope: out of scope after the fix; worktree kept at /tmp/wt/T-1", false, "", "", "the last stop was not an outside cause (cause: unset)"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			in, log := planInputBase(t, tc.tier)
			log.checkpoint(t, checkpoint{Stage: "written", SHA: "sha-a", Harness: "fake", Model: "model-a"})
			log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
			if tc.cause != "" {
				log.add("cause", tc.cause)
				log.add("escalate", tc.escalate)
			}
			in.Events, in.SizeOK, in.Request.SizeOK = log.events, tc.sizeOK, tc.stored
			plan := PlanContinue(in)
			if plan.Reason != tc.reason || plan.Next != tc.next || (tc.reason == "" && plan.Stage != "tested") {
				t.Fatalf("plan = %q, %q at %q; want %q, %q after tested", plan.Next, plan.Reason, plan.Stage, tc.next, tc.reason)
			}
		})
	}
}

// TestContinueSizeOKKeepsAndStores: the answer continues a task stopped by its
// size, records the kept line with the decision and stores it in the task's
// request, so a later plain continue keeps the ticket too.
func TestContinueSizeOKKeepsAndStores(t *testing.T) {
	tests := []struct {
		name   string
		req    Request
		launch int
	}{
		{"one-shot", sizeOneShot(), 0},
		{"reviewed", reviewedReq(), 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			withOther(&e)
			e.project.Size.MaxChangedLines = 10
			e.git.linesByFile = overCapFiles()
			e.herdr.onRun = routeRuns(e, e.workerReports("did it"), okVerdict)
			id := seedSizeStop(t, e, tc.req)

			if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{SizeOK: "D-7"}); err != nil {
				t.Fatalf("ContinueWith: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if len(e.git.landed) != 1 || e.herdr.runs != tc.launch {
				t.Fatalf("landed = %v, runs = %d; want one landing and %d runs", e.git.landed, e.herdr.runs, tc.launch)
			}
			wantSizeKept(t, e, id)
			if got := storedSizeOK(t, e, id); got != "D-7" {
				t.Errorf("stored SizeOK = %q, want D-7", got)
			}
		})
	}
}

// TestContinueSizeStopWithoutSizeOKRefused: a plain continue of a size stop is
// refused before anything is claimed, run or landed.
func TestContinueSizeStopWithoutSizeOKRefused(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	id := seedSizeStop(t, e, sizeOneShot())

	if refusal := continueRefusal(t, e, id, sizeAskRefusal); !strings.Contains(refusal, "--size-ok D-n") {
		t.Fatalf("refusal = %q, want the flag named", refusal)
	}
	wantStatus(t, e.led, id, "stopped")
	if e.herdr.runs != 0 || e.herdr.panes != 0 || len(e.git.landed) != 0 {
		t.Fatalf("runs = %d, panes = %d, landed = %v; want nothing started", e.herdr.runs, e.herdr.panes, e.git.landed)
	}
}

// TestContinueSizeOKRefusedOnReadyTask: a ready task is claimed for the apply
// stage, so a size answer is refused before anything starts.
func TestContinueSizeOKRefusedOnReadyTask(t *testing.T) {
	e := newEnv(t)
	e.project.Land.Mode = config.LandApply
	id := seedReady(t, &e)

	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{SizeOK: "D-7"})
	if want := continueRefused + sizeOKRefusal; err == nil || err.Error() != want {
		t.Fatalf("ContinueWith error = %v, want %q", err, want)
	}
	wantStatus(t, e.led, id, "ready")
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
}

// TestContinueSizeOKStoreFailureRetries: a failed store stops the task outside
// and leaves the answer unstored; the same answer then lands the ticket.
func TestContinueSizeOKStoreFailureRetries(t *testing.T) {
	e := newEnv(t)
	e.project.Size.MaxChangedLines = 10
	e.git.linesByFile = overCapFiles()
	id := seedSizeStop(t, e, sizeOneShot())
	e.deps.storeRequest = func(_, _, _ string) error { return errors.New("ledger is locked") }

	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{SizeOK: "D-7"})
	if err == nil || !strings.Contains(err.Error(), "store the size answer") {
		t.Fatalf("ContinueWith error = %v, want the store failure", err)
	}
	wantStatus(t, e.led, id, "stopped")
	causes, escalates := eventLines(t, e.led, id, "cause"), eventLines(t, e.led, id, "escalate")
	if latest := causes[len(causes)-1]; latest != causeOutside {
		t.Fatalf("newest cause = %q, want outside", latest)
	}
	if latest, stored := escalates[len(escalates)-1], storedSizeOK(t, e, id); !strings.HasPrefix(latest, "store the size answer") || stored != "" {
		t.Fatalf("newest escalate = %q, stored SizeOK = %q; want the store failure and no answer", latest, stored)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}

	e.deps.storeRequest = nil
	if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{SizeOK: "D-7"}); err != nil {
		t.Fatalf("ContinueWith retry: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 {
		t.Fatalf("landed = %v, want one landing", e.git.landed)
	}
	wantSizeKept(t, e, id)
	if got := storedSizeOK(t, e, id); got != "D-7" {
		t.Errorf("stored SizeOK = %q, want D-7", got)
	}
}

// wantSizeKept fails unless a dispatch line records that D-7 kept the stop.
func wantSizeKept(t *testing.T, e env, id string) {
	t.Helper()
	lines := eventLines(t, e.led, id, "dispatch")
	for _, line := range lines {
		if strings.Contains(line, "kept by D-7") {
			return
		}
	}
	t.Fatalf("dispatch events = %q, want the kept line", lines)
}

// storedSizeOK reads the SizeOK field of a task's stored request.
func storedSizeOK(t *testing.T, e env, id string) string {
	t.Helper()
	encoded, _, ok, err := e.led.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest: %v, ok %v", err, ok)
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatalf("decode stored request: %v", err)
	}
	return r.SizeOK
}
