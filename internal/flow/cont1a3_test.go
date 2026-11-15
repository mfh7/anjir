package flow

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// lastEventID returns the id of the last event of kind for a task.
func lastEventID(t *testing.T, l *ledger.Ledger, id, kind string) int64 {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var got int64
	for _, event := range events {
		if event.Kind == kind {
			got = event.ID
		}
	}
	if got == 0 {
		t.Fatalf("no %s event for %s", kind, id)
	}
	return got
}

// countStage returns how many checkpoints have stage.
func countStage(cps []checkpoint, stage string) int {
	n := 0
	for _, cp := range cps {
		if cp.Stage == stage {
			n++
		}
	}
	return n
}

func TestCheckpointRefreshKeepsCompletedSHA(t *testing.T) {
	t.Run("reviewed", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		calls := 0
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			calls++
			if calls == 2 {
				return "FAIL after fix", errors.New("exit 1")
			}
			return "ok", nil
		}
		e.git.headFn = func(n int) string {
			if n <= 3 {
				return "sha-a"
			}
			return "sha-b"
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil || !strings.Contains(err.Error(), "test failed after the review fix") {
			t.Fatalf("Run error = %v, want the failed post-fix gate", err)
		}
		cps := checkpoints(t, e.led, id)
		last := cps[len(cps)-1]
		if last.Stage != "reviewed" || last.SHA != "sha-a" || !last.FixUsed {
			t.Fatalf("last checkpoint = %+v, want reviewed at sha-a with FixUsed true", last)
		}
		if want := lastEventID(t, e.led, id, "verdict"); last.ReportID != want {
			t.Fatalf("checkpoint report id = %d, want the review verdict id %d", last.ReportID, want)
		}
	})
	t.Run("written", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			return "FAIL: boom", errors.New("exit 1")
		}
		e.git.headFn = func(n int) string {
			if n <= 1 {
				return "sha-a"
			}
			return "sha-b"
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err == nil || !strings.Contains(err.Error(), "test failed twice") {
			t.Fatalf("Run error = %v, want the failed post-fix gate", err)
		}
		cps := checkpoints(t, e.led, id)
		last := cps[len(cps)-1]
		if last.Stage != "written" || last.SHA != "sha-a" || !last.FixUsed {
			t.Fatalf("last checkpoint = %+v, want written at sha-a with FixUsed true", last)
		}
	})
}

func TestCheckpointFixedWrittenOnce(t *testing.T) {
	t.Run("gate fix", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		calls := 0
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			calls++
			if calls == 1 {
				return "FAIL: boom", errors.New("exit 1")
			}
			return "ok", nil
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 1 {
			t.Fatalf("fixed checkpoints = %d, want 1", got)
		}
	})
	t.Run("review fix", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if got := countStage(checkpoints(t, e.led, id), "fixed"); got != 1 {
			t.Fatalf("fixed checkpoints = %d, want 1", got)
		}
	})
}
