package flow

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// laneOverride is the reviewer lane a lane test stores.
var laneOverride = Lane{Harness: "other", Model: "new-model", Effort: "low"}

// seedTestedReviewed leaves a reviewed-tier task stopped outside after its
// gate, with no text rule stored, so a project rule cannot hide there.
func seedTestedReviewed(t *testing.T, e *env) string {
	t.Helper()
	withOther(e)
	e.project.Seats = map[string]config.SeatOverride{"code-writer": {TextRule: "project writer rule"}}
	r := reviewedReq()
	r.WriterTextRule = ""
	r.ReviewerTextRule = ""
	id, _ := seedStopped(t, *e, r)
	addCheckpoint(t, *e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, *e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	return id
}

// storedReq reads the request a continue stored for the task.
func storedReq(t *testing.T, l *ledger.Ledger, id string) (Request, string) {
	t.Helper()
	encoded, _, ok, err := l.TaskRequest(id)
	if err != nil {
		t.Fatalf("TaskRequest: %v", err)
	}
	if !ok {
		t.Fatal("no stored request")
	}
	var r Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatalf("decode stored request: %v", err)
	}
	return r, encoded
}

// dispatchLines returns the task's dispatch event lines.
func dispatchLines(t *testing.T, l *ledger.Ledger, id string) []string {
	t.Helper()
	return eventLines(t, l, id, "dispatch")
}

// TestContinueReviewerOverrideRewritesStoredLane: the override rewrites the
// stored request, not the one with the project rules, and its event comes first.
func TestContinueReviewerOverrideRewritesStoredLane(t *testing.T) {
	e := newEnv(t)
	id := seedTestedReviewed(t, &e)
	seeded, _ := storedReq(t, e.led, id)
	seeded.ReviewerBefore = []Lane{laneA}
	if err := e.led.SetTaskRequest(id, mustJSON(t, seeded), filepath.Join(e.project.WorktreesDir, id)); err != nil {
		t.Fatal(err)
	}
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

	if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"}); err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	wantStatus(t, e.led, id, "done")

	stored, _ := storedReq(t, e.led, id)
	if len(stored.ReviewerBefore) != 0 {
		t.Fatalf("stored earlier lanes = %+v, want none after the reviewer change", stored.ReviewerBefore)
	}
	if stored.Reviewer != laneOverride || stored.BriefReviewer != (Lane{}) {
		t.Fatalf("stored reviewer = %+v, brief reviewer = %+v; want %+v and the stored brief lane (none), never the reviewer's", stored.Reviewer, stored.BriefReviewer, laneOverride)
	}
	if stored.ReviewerActor != "" {
		t.Fatalf("stored reviewer actor = %q, want the lane's empty actor", stored.ReviewerActor)
	}
	if stored.WriterTextRule != "" {
		t.Fatalf("stored writer text rule = %q, want the stored request's empty rule, not the project's", stored.WriterTextRule)
	}
	lines := dispatchLines(t, e.led, id)
	if len(lines) < 2 || lines[0] != "lane: reviewer other/rev-model -> other/new-model by D-7" {
		t.Fatalf("dispatch events = %q, want the lane event first", lines)
	}
	continues := 0
	for _, line := range lines[1:] {
		if !strings.HasPrefix(line, "continue:") {
			continue
		}
		continues++
		if continues > 1 {
			t.Fatalf("dispatch events = %q, want one continue after the lane event", lines)
		}
	}
	if continues != 1 {
		t.Fatalf("dispatch events = %q, want the continue after the lane event", lines)
	}
}

// TestContinueReviewerOverrideDryRunWritesNothing: a dry run names the lane
// change in its plan line and changes no event and no stored request.
func TestContinueReviewerOverrideDryRunWritesNothing(t *testing.T) {
	e := newEnv(t)
	id := seedTestedReviewed(t, &e)
	_, beforeEncoded := storedReq(t, e.led, id)
	dispatches := len(dispatchLines(t, e.led, id))
	status, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}

	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	if want := "; reviewer lane other/rev-model -> other/new-model by D-7"; !strings.Contains(line, want) {
		t.Fatalf("plan line = %q, want %q", line, want)
	}
	if got := len(dispatchLines(t, e.led, id)); got != dispatches {
		t.Fatalf("dispatch events = %d, want the %d before the dry run", got, dispatches)
	}
	after, afterEncoded := storedReq(t, e.led, id)
	if afterEncoded != beforeEncoded {
		t.Fatalf("stored request changed by the dry run: %+v", after)
	}
	got, err := e.led.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != status.Status {
		t.Fatalf("status = %q, want %q", got.Status, status.Status)
	}
}

// TestContinueReviewerOverrideLaunchesNewLane: the run a continue launches
// uses the new lane, not the stored one.
func TestContinueReviewerOverrideLaunchesNewLane(t *testing.T) {
	t.Run("review after a tested checkpoint", func(t *testing.T) {
		e := newEnv(t)
		id := seedTestedReviewed(t, &e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"}); err != nil {
			t.Fatalf("ContinueWith: %v", err)
		}
		runs, err := e.led.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		var reviewer *ledger.Run
		for i := range runs {
			if runs[i].Role == "code-reviewer" {
				reviewer = &runs[i]
			}
		}
		if reviewer == nil {
			t.Fatalf("runs = %+v, want a reviewer run", runs)
		}
		if reviewer.Harness != laneOverride.Harness || reviewer.Model != laneOverride.Model {
			t.Fatalf("reviewer run = %s/%s, want %s/%s", reviewer.Harness, reviewer.Model, laneOverride.Harness, laneOverride.Model)
		}
		if !launchedWith(e.herdr.argvs, laneOverride.Model) {
			t.Fatalf("launches = %q, want one on %s", e.herdr.argvs, laneOverride.Model)
		}
	})
	t.Run("brief round", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		id, _ := seedStopped(t, e, briefReq())
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"}); err != nil {
			t.Fatalf("ContinueWith: %v", err)
		}
		runs, err := e.led.Runs(id)
		if err != nil {
			t.Fatal(err)
		}
		if len(runs) == 0 || runs[0].Role != briefSeat {
			t.Fatalf("runs = %+v, want the brief reviewer first", runs)
		}
		if runs[0].Harness != laneOverride.Harness || runs[0].Model != laneOverride.Model {
			t.Fatalf("brief run = %s/%s, want %s/%s", runs[0].Harness, runs[0].Model, laneOverride.Harness, laneOverride.Model)
		}
		if !launchedWith(e.herdr.argvs, laneOverride.Model) {
			t.Fatalf("launches = %q, want one on %s", e.herdr.argvs, laneOverride.Model)
		}
	})
}

// launchedWith reports whether one launch argv names the model.
func launchedWith(argvs [][]string, model string) bool {
	for _, argv := range argvs {
		for _, arg := range argv {
			if arg == model {
				return true
			}
		}
	}
	return false
}

// TestContinueReviewerOverrideCountsOnce: the lane event never counts against
// the limit, so a crash between it and the request write leaves a retry.
func TestContinueReviewerOverrideCountsOnce(t *testing.T) {
	t.Run("one continue", func(t *testing.T) {
		e := newEnv(t)
		id := seedTestedReviewed(t, &e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"}); err != nil {
			t.Fatalf("ContinueWith: %v", err)
		}
		events, err := e.led.Events(id)
		if err != nil {
			t.Fatal(err)
		}
		continues, lanes := countDispatch(events)
		if continues != 1 || lanes != 1 {
			t.Fatalf("continue lines = %d, lane lines = %d; want one of each", continues, lanes)
		}
		if got := continueCount(events); got != 1 {
			t.Fatalf("continueCount = %d, want used+1 = 1", got)
		}
	})
	t.Run("after a crash between the event and the request", func(t *testing.T) {
		e := newEnv(t)
		id := seedTestedReviewed(t, &e)
		// The lane event of a continue that crashed before its request write.
		if err := e.led.AddEvent(id, "dispatch", "lane: reviewer other/rev-model -> other/new-model by D-7"); err != nil {
			t.Fatal(err)
		}
		stored, _ := storedReq(t, e.led, id)
		if stored.Reviewer == laneOverride {
			t.Fatal("the simulated crash already wrote the stored lane")
		}
		events, err := e.led.Events(id)
		if err != nil {
			t.Fatal(err)
		}
		if got := continueCount(events); got != 0 {
			t.Fatalf("continueCount after the crash = %d, want 0", got)
		}
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)

		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, ContinueOptions{Reviewer: laneOverride, Decision: "D-7"}); err != nil {
			t.Fatalf("ContinueWith after the crash: %v", err)
		}
		events, err = e.led.Events(id)
		if err != nil {
			t.Fatal(err)
		}
		continues, lanes := countDispatch(events)
		if continues != 1 || lanes != 2 {
			t.Fatalf("continue lines = %d, lane lines = %d; want the retry's one continue line and both lane lines", continues, lanes)
		}
		if got := continueCount(events); got != 1 {
			t.Fatalf("continueCount = %d, want used+1 = 1", got)
		}
		got, _ := storedReq(t, e.led, id)
		if got.Reviewer != laneOverride {
			t.Fatalf("stored reviewer = %+v, want %+v", got.Reviewer, laneOverride)
		}
	})
}

// countDispatch counts the dispatch lines that start with "continue:" and
// those that start with "lane:".
func countDispatch(events []ledger.Event) (continues, lanes int) {
	for _, event := range events {
		if event.Kind != "dispatch" {
			continue
		}
		switch {
		case strings.HasPrefix(event.Line, "continue:"):
			continues++
		case strings.HasPrefix(event.Line, "lane:"):
			lanes++
		}
	}
	return continues, lanes
}
