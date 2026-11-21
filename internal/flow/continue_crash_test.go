package flow

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// crashInput is a working task with a dead client and no cause event.
func crashInput(t *testing.T, tier string) (ContinueInput, *planLog) {
	t.Helper()
	in, log := planInputBase(t, tier)
	in.Task.Status = "working"
	in.ClientDead = true
	log.events = nil
	return in, log
}

func TestPlanContinueAfterClientCrash(t *testing.T) {
	in, log := crashInput(t, TierReviewed)
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	in.Events = log.events

	plan := PlanContinue(in)
	if plan.Reason != "" {
		t.Fatalf("plan refused: %s", plan.Reason)
	}
	if plan.Next != NextReview || !plan.AfterCrash {
		t.Fatalf("plan = %+v, want the review after a crash", plan)
	}
}

func TestPlanContinueCrashInReviewStatus(t *testing.T) {
	in, log := crashInput(t, TierReviewed)
	in.Task.Status = "review"
	reportID := log.add("verdict", okVerdict)
	log.checkpoint(t, checkpoint{Stage: "reviewed", SHA: "sha-a", ReportID: reportID, Harness: "other", Model: "rev-model"})
	in.Events = log.events

	plan := PlanContinue(in)
	if plan.Reason != "" {
		t.Fatalf("plan refused: %s", plan.Reason)
	}
	if plan.Next != NextLand || !plan.AfterCrash {
		t.Fatalf("plan = %+v, want the land after a crash", plan)
	}
}

func TestPlanContinueRefusesLiveClient(t *testing.T) {
	in, log := crashInput(t, TierOneShot)
	in.ClientDead = false
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	in.Events = log.events

	plan := PlanContinue(in)
	if plan.Reason != `task status "working" is not stopped` {
		t.Fatalf("reason = %q, want the unchanged status refusal", plan.Reason)
	}
	if plan.AfterCrash {
		t.Fatal("AfterCrash = true on a refusal")
	}
}

func TestPlanContinueCrashWithRunningRun(t *testing.T) {
	in, log := crashInput(t, TierOneShot)
	log.checkpoint(t, checkpoint{Stage: "tested", SHA: "sha-a", Harness: "fake", Model: "model-a"})
	in.Events = log.events
	in.Runs = []ledger.Run{{ID: 7, Role: "code-writer", Status: "running"}}

	plan := PlanContinue(in)
	want := "run 7 (code-writer) is still running; a dead client with a running run is anjir2 resume's case"
	if plan.Reason != want {
		t.Fatalf("reason = %q, want %q", plan.Reason, want)
	}
}

// TestPlanContinueCrashHandWriterWithRunningRun covers the hand plan's own
// running-run check on the crash path.
func TestPlanContinueCrashHandWriterWithRunningRun(t *testing.T) {
	in, _ := crashInput(t, TierOneShot)
	in.Request.Seat = "code-writer"
	in.Runs = []ledger.Run{
		{ID: 5, Role: "code-writer", Status: "running"},
		{ID: 6, Role: "code-writer", Origin: ledger.OriginHand, Status: "done"},
	}

	plan := PlanContinue(in)
	want := "run 5 (code-writer) is still running; a dead client with a running run is anjir2 resume's case"
	if plan.Reason != want {
		t.Fatalf("reason = %q, want %q", plan.Reason, want)
	}
}

// TestContinueAfterCrashInHandCommit starts from the post-crash state of
// PANE1c: the hand commit is the tip and no checkpoint follows it.
func TestContinueAfterCrashInHandCommit(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	r := reviewedReq()
	r.Seat = "code-writer"
	id, _ := seedHandWriter(t, e, r)
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	if err := e.led.AddEvent(id, "report", "hand work"); err != nil {
		t.Fatalf("AddEvent report: %v", err)
	}
	if err := e.led.AddEvent(id, "dispatch", "hand commit: from sha-1"); err != nil {
		t.Fatalf("AddEvent hand commit: %v", err)
	}
	e.git.headFn = func(int) string { return "sha-2" }
	e.deps.PID = func() int { return 9999 }
	e.deps.ClientAlive = func(int) bool { return false }
	e.herdr.onRun = routeRuns(e, func(string, []string) { t.Error("unexpected worker launch") }, okVerdict)

	line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(line, "after a client crash (pid 4242)") {
		t.Fatalf("line = %q, want the crash line", line)
	}
	wantStatus(t, e.led, id, "done")
	if e.git.commits != 0 {
		t.Fatalf("commits = %d, want no second commit", e.git.commits)
	}
	written := 0
	for _, cp := range checkpoints(t, e.led, id) {
		if cp.Stage == "written" {
			written++
			// The hand writer answered no failure, so the checkpoint records no
			// fix round.
			if cp.FixUsed {
				t.Fatalf("written checkpoint FixUsed = true, want false")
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

func TestContinueAfterCrashLineCounts(t *testing.T) {
	e := newEnv(t)
	id, dir := seedStopped(t, e, handReq())
	addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	e.deps.PID = func() int { return 9999 }
	e.deps.ClientAlive = func(int) bool { return false }

	for i := 1; i <= continueLimit; i++ {
		if err := e.led.SetStatus(id, "working"); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
		if err := e.led.SetClientPID(id, 4242); err != nil {
			t.Fatalf("SetClientPID: %v", err)
		}
		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("Continue %d: %v", i, err)
		}
		if !strings.Contains(line, "after a client crash (pid 4242)") {
			t.Fatalf("line %d = %q, want the crash line", i, line)
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("recreate worktree: %v", err)
		}
	}
	if got := continueCount(mustEvents(t, e, id)); got != continueLimit {
		t.Fatalf("continue count = %d, want %d", got, continueLimit)
	}

	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := e.led.SetClientPID(id, 4242); err != nil {
		t.Fatalf("SetClientPID: %v", err)
	}
	_, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err == nil || !strings.Contains(err.Error(), "continue is limited to 3") {
		t.Fatalf("error = %v, want the continue limit", err)
	}
}

// mustEvents reads a task's events, failing the test on a read error.
func mustEvents(t *testing.T, e env, id string) []ledger.Event {
	t.Helper()
	events, err := e.led.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	return events
}

func TestContinueUnknownClientPIDRefused(t *testing.T) {
	e := newEnv(t)
	id, _ := seedStopped(t, e, handReq())
	if err := e.led.SetStatus(id, "working"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	e.deps.ClientAlive = func(int) bool { return false }

	continueRefusal(t, e, id, `task status "working" is not stopped`)
}
