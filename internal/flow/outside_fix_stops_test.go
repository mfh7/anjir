package flow

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// failReviewHerdr fails the launch of a reviewer prompt, leaving the task
// stopped after the fix round's "fixed" checkpoint.
type failReviewHerdr struct {
	*fakeHerdr
}

func (h *failReviewHerdr) RunCommand(ctx context.Context, pane string, argv []string) error {
	if strings.Contains(argv[len(argv)-1], reviewerMarker) {
		return errors.New("reviewer launch failed")
	}
	return h.fakeHerdr.RunCommand(ctx, pane, argv)
}

// TestOutsideFixStops: a writer timeout stops inside the fix stage; a stop
// after the "fixed" checkpoint continues at the verification and reads the
// outside report's findings; a blocking verification keeps its own --fix-ok
// round, once.
func TestOutsideFixStops(t *testing.T) {
	t.Run("writer timeout", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		e.deps.WorkerTimeout = 20 * time.Millisecond
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{FixOK: "D-7", Findings: "findings text"})
		if err == nil || !strings.Contains(err.Error(), "worker timeout") {
			t.Fatalf("ContinueWith = %v, want a worker timeout stop", err)
		}
		wantStatus(t, e.led, id, "stopped")
		_, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err == nil || !strings.Contains(err.Error(), "stopped inside the fix stage") {
			t.Fatalf("plain Continue = %v, want the stopped inside the fix stage refusal", err)
		}
	})
	t.Run("stop after fixed verifies with the findings", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		findings := "parse drops the last byte"
		tip := "sha-1"
		e.git.headFn = func(int) string { return tip }
		var n reviewLaunches
		worker := e.workerReports("fixed the byte")
		e.herdr.onRun = verifyRoutes(e, func(dir string, argv []string) {
			tip = "sha-2"
			worker(dir, argv)
		}, okVerdict, verifyOK, &n)
		e.deps.Herdr = &failReviewHerdr{fakeHerdr: e.herdr}
		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{FixOK: "D-7", Findings: findings}); err == nil || !strings.Contains(err.Error(), "reviewer launch failed") {
			t.Fatalf("ContinueWith = %v, want the reviewer launch failure stop", err)
		}
		wantStatus(t, e.led, id, "stopped")

		e.deps.Herdr = e.herdr
		var n2 reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("fixed it"), okVerdict, verifyOK, &n2)
		runs := e.herdr.runs
		line, err := Continue(context.Background(), e.deps, e.repo, e.project, id, false)
		if err != nil {
			t.Fatalf("plain Continue: %v", err)
		}
		if !strings.Contains(line, "verify after the fixed checkpoint") {
			t.Fatalf("line = %q, want the verification after the fixed checkpoint", line)
		}
		wantStatus(t, e.led, id, "ready")
		if n2.verify != 1 {
			t.Fatalf("verification launches = %d, want one", n2.verify)
		}
		if got := len(e.herdr.argvs) - runs; got != 1 {
			t.Fatalf("new launches = %d, want the verification only", got)
		}
		prompt := e.herdr.argvs[runs][len(e.herdr.argvs[runs])-1]
		if !strings.Contains(prompt, findings) || !strings.Contains(prompt, "outside review by D-7") {
			t.Fatalf("verification prompt lacks the outside report's findings:\n%s", prompt)
		}
	})
	t.Run("blocking verification keeps its own round once", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		tip := "sha-1"
		e.git.headFn = func(int) string { return tip }
		var n reviewLaunches
		worker := e.workerReports("fixed the byte")
		e.herdr.onRun = verifyRoutes(e, func(dir string, argv []string) {
			tip = "sha-2"
			worker(dir, argv)
		}, okVerdict, verifyBlock, &n)
		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{FixOK: "D-7", Findings: "outside findings"}); err == nil {
			t.Fatal("ContinueWith: want the blocking verification stop")
		}
		wantStatus(t, e.led, id, "stopped")

		var n2 reviewLaunches
		worker2 := e.workerReports("fixed it again")
		e.herdr.onRun = verifyRoutes(e, func(dir string, argv []string) {
			tip = "sha-3"
			worker2(dir, argv)
		}, okVerdict, verifyBlock, &n2)
		if _, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{FixOK: "D-8"}); err == nil {
			t.Fatal("ContinueWith with --fix-ok: want the second blocking verification stop")
		}
		wantStatus(t, e.led, id, "stopped")
		if n2.verify != 1 {
			t.Fatalf("verification launches = %d, want one", n2.verify)
		}
		_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
			ContinueOptions{FixOK: "D-9"})
		if err == nil || !strings.Contains(err.Error(), "its one fix round after a blocking verification is spent") {
			t.Fatalf("third --fix-ok = %v, want the spent refusal", err)
		}
	})
}
