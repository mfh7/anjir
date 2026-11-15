package flow

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/report"
)

// stepClock is a fake clock that moves a fixed step on every read, so a guard
// tick crosses the API grace without a sleep.
type stepClock struct {
	now  time.Time
	step time.Duration
}

func (c *stepClock) Now() time.Time {
	c.now = c.now.Add(c.step)
	return c.now
}

// reviewerAPIEnv is newEnv with a reviewer lane, a step clock and a short guard
// tick: the reviewer's wait runs the API check, the stall rule stays off.
func reviewerAPIEnv(t *testing.T) (env, *stepClock) {
	t.Helper()
	e := newEnv(t)
	withOther(&e)
	clk := &stepClock{now: time.Now(), step: 10 * time.Second}
	e.deps.Now = clk.Now
	e.deps.StallAfter = 50 * time.Millisecond
	return e, clk
}

// reviewerSilent routes the worker's report and leaves the reviewer silent.
func reviewerSilent(e env) func(dir string, argv []string) {
	return func(dir string, argv []string) {
		if strings.Contains(argv[len(argv)-1], reviewerMarker) {
			return
		}
		e.workerReports("did the thing")(dir, argv)
	}
}

func TestReviewerAPITransientPromptsOnce(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	tr := true
	e.deps.ReviewerAPIError = func(harness, dir string, since time.Time) (APIRecord, bool, error) {
		if since.IsZero() {
			t.Error("since is zero")
		}
		return APIRecord{ID: "e1", Status: 503, Transient: &tr}, true, nil
	}
	e.herdr.onRun = reviewerSilent(e)
	e.herdr.onPrompt = func(text string) {
		if !strings.Contains(text, "read-only reviewer") || !strings.Contains(text, "the review") {
			t.Errorf("prompt = %q, want the read-only resume rule", text)
		}
		_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.herdr.interrupts) != 1 || e.herdr.interrupts[0] != "pane-2" {
		t.Fatalf("interrupts = %v, want the reviewer pane once", e.herdr.interrupts)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("prompts = %d, want exactly one", len(e.herdr.prompts))
	}
	if n := stallLines(t, e, id, "api error: 503"); n != 1 {
		t.Fatalf("api error events = %d, want 1; events %v", n, eventLines(t, e.led, id, "watchdog"))
	}
}

func TestReviewerAPINonTransientStopsOutside(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	e.deps.ReviewerAPIError = func(string, string, time.Time) (APIRecord, bool, error) {
		return APIRecord{ID: "e1", Status: 429, Code: "usage_limit_reached"}, true, nil
	}
	e.herdr.onRun = reviewerSilent(e)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run succeeded; want the provider error to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %v, want outside", got)
	}
	if got := eventLines(t, e.led, id, "api-block"); len(got) != 1 || got[0] != "api error: usage_limit_reached" {
		t.Fatalf("api-block = %v, want one event", got)
	}
	if len(e.herdr.prompts) != 0 || len(e.herdr.interrupts) != 0 {
		t.Fatalf("prompts = %v, interrupts = %v; want nothing typed", e.herdr.prompts, e.herdr.interrupts)
	}
}

func TestReviewerStallGuardStaysOff(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	calls := 0
	e.deps.ReviewerAPIError = func(string, string, time.Time) (APIRecord, bool, error) {
		calls++
		if calls == 3 {
			_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
		}
		return APIRecord{}, false, nil
	}
	e.herdr.onRun = reviewerSilent(e)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if calls == 0 {
		t.Fatal("the API check never ran")
	}
	if len(e.herdr.interrupts) != 0 || len(e.herdr.prompts) != 0 {
		t.Fatalf("interrupts = %v, prompts = %v; want the stall rule off", e.herdr.interrupts, e.herdr.prompts)
	}
	if got := eventLines(t, e.led, id, "watchdog"); len(got) != 0 {
		t.Fatalf("watchdog events = %v, want none", got)
	}
}

func TestReviewerAPIIgnoresWriterSession(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	writerAt := time.Now().Add(-time.Hour)
	var since []time.Time
	calls := 0
	e.deps.ReviewerAPIError = func(_ string, _ string, s time.Time) (APIRecord, bool, error) {
		calls++
		since = append(since, s)
		if calls == 2 {
			_ = report.Write(e.reportDir, "T-1", "reviewer", okVerdict)
		}
		// The writer's error is older than the round: it never counts.
		if s.IsZero() || s.Before(writerAt) {
			return APIRecord{ID: "writer", Status: 429, Code: "usage_limit_reached"}, true, nil
		}
		return APIRecord{}, false, nil
	}
	e.herdr.onRun = reviewerSilent(e)

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if len(since) == 0 {
		t.Fatal("the API check never ran")
	}
	for _, s := range since {
		if s.IsZero() || s.Before(writerAt) {
			t.Fatalf("since = %v, want the round's start after the writer's error", s)
		}
	}
	if len(e.herdr.interrupts) != 0 || len(e.herdr.prompts) != 0 {
		t.Fatalf("interrupts = %v, prompts = %v; want no action on the writer's error", e.herdr.interrupts, e.herdr.prompts)
	}
	if got := eventLines(t, e.led, id, "api-block"); len(got) != 0 {
		t.Fatalf("api-block = %v, want none", got)
	}
}

func TestVerifyRoundAPIErrorCovered(t *testing.T) {
	e, _ := reviewerAPIEnv(t)
	verifying := false
	e.deps.ReviewerAPIError = func(string, string, time.Time) (APIRecord, bool, error) {
		if !verifying {
			return APIRecord{}, false, nil
		}
		return APIRecord{ID: "v1", Status: 429, Code: "usage_limit_reached"}, true, nil
	}
	var n reviewLaunches
	e.herdr.onRun = func(dir string, argv []string) {
		p := argv[len(argv)-1]
		if !strings.Contains(p, reviewerMarker) {
			e.workerReports("did the thing")(dir, argv)
			return
		}
		if strings.Contains(p, verificationMarker) {
			n.verify++
			verifying = true
			return // the verification reviewer dies on the provider error
		}
		if m := reportID.FindStringSubmatch(p); m != nil {
			n.review++
			_ = report.Write(e.reportDir, m[1], "reviewer", blockVerdict)
		}
	}
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")

	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil {
		t.Fatal("Run succeeded; want the verification's provider error to stop the task")
	}
	wantStatus(t, e.led, id, "stopped")
	if n.verify != 1 {
		t.Fatalf("verification launches = %d, want 1", n.verify)
	}
	if got := eventLines(t, e.led, id, "cause"); len(got) != 1 || got[0] != "outside" {
		t.Fatalf("cause = %v, want outside", got)
	}
	if got := eventLines(t, e.led, id, "api-block"); len(got) != 1 {
		t.Fatalf("api-block = %v, want one event", got)
	}
	if len(e.herdr.prompts) != 1 {
		t.Fatalf("prompts = %d, want only the fix prompt", len(e.herdr.prompts))
	}
}
