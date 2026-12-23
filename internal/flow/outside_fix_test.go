package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/report"
)

// runHoldReviewed runs a reviewed-tier held task whose review passes, so it
// ends ready with a "reviewed" checkpoint and a kept branch.
func runHoldReviewed(t *testing.T) (env, string) {
	t.Helper()
	e := newEnv(t)
	withOther(&e)
	e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), okVerdict)
	req := reviewedReq()
	req.Hold = true
	id, err := Run(context.Background(), e.deps, e.repo, e.project, req)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "ready")
	return e, id
}

// seedHeldWithRequest leaves a held ready task with the given request, a
// reviewed checkpoint at the tip and a held-ready event.
func seedHeldWithRequest(t *testing.T, e *env, r Request) (string, string) {
	t.Helper()
	withOther(e)
	id, dir := seedStopped(t, *e, r)
	addCheckpoint(t, *e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
	addCheckpoint(t, *e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
	v := addVerdict(t, *e, id, "VERDICT: OK")
	addCheckpoint(t, *e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: v, Harness: "other", Model: "rev-model", Effort: "high"})
	if err := e.led.AddEvent(id, "merge", heldReadyLine("sha-1")); err != nil {
		t.Fatalf("AddEvent merge: %v", err)
	}
	if err := e.led.SetStatus(id, "ready"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	return id, dir
}

// seedHeldReviewed is seedHeldWithRequest for a reviewed-tier held task.
func seedHeldReviewed(t *testing.T, e *env) (string, string) {
	t.Helper()
	r := reviewedReq()
	r.Hold = true
	return seedHeldWithRequest(t, e, r)
}

// wantOutsideRefused fails unless the continue refused with want before any
// claim, writing no event, no report file and no pid.
func wantOutsideRefused(t *testing.T, e env, id, want string, opts ContinueOptions) {
	t.Helper()
	before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
	reports := len(report.ReviewerReports(e.deps.ReportDir, id))
	_, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false, opts)
	if err == nil || !strings.HasPrefix(err.Error(), continueRefused) || !strings.Contains(err.Error(), want) {
		t.Fatalf("ContinueWith = %v, want refusal containing %q", err, want)
	}
	wantNoHeldWrites(t, e, id, before, pid)
	if got := len(report.ReviewerReports(e.deps.ReportDir, id)); got != reports {
		t.Fatalf("reviewer reports = %d, want the unchanged %d", got, reports)
	}
}

// TestOutsideFixRound: a held ready task with outside findings fixes once in a
// new writer session, is verified once with those findings, goes ready again
// with a new held line, and a plain continue then lands the new sha.
func TestOutsideFixRound(t *testing.T) {
	e, id := runHoldReviewed(t)
	branch := heldBranch(t, e, id)
	tip := "sha-1"
	e.git.headFn = func(int) string { return tip }
	findings := "the outside review found a dropped byte"
	var n reviewLaunches
	worker := e.workerReports("done: fixed it")
	e.herdr.onRun = verifyRoutes(e, func(dir string, argv []string) {
		tip = "sha-2"
		worker(dir, argv)
	}, okVerdict, verifyOK, &n)
	runs := e.herdr.runs

	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, false,
		ContinueOptions{FixOK: "D-7", Findings: findings})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	wantLine := fmt.Sprintf("continue %s: review fix after an outside review (1 of 3)", id)
	if line != wantLine {
		t.Fatalf("line = %q, want %q", line, wantLine)
	}
	wantStatus(t, e.led, id, "ready")
	if got := mergeLines(t, e, id); len(got) != 2 || got[0] != heldReadyLine("sha-1") || got[1] != heldReadyLine("sha-2") {
		t.Fatalf("merge lines = %q, want the old held line and the new held line", got)
	}

	// The four records, in order: the report file, the verdict event, the
	// reviewed checkpoint naming that verdict, and the dispatch.
	events := mustEvents(t, e, id)
	verdictAt, checkpointAt, dispatchAt := -1, -1, -1
	var verdictID int64
	var reviewed checkpoint
	for i, ev := range events {
		if verdictAt < 0 && ev.Kind == "verdict" && ev.Line == "VERDICT: blocking: outside review by D-7" {
			verdictAt, verdictID = i, ev.ID
		}
		if verdictAt >= 0 && checkpointAt < 0 && ev.Kind == "checkpoint" {
			var cp checkpoint
			if json.Unmarshal([]byte(ev.Line), &cp) == nil && cp.Stage == "reviewed" && cp.ReportID == verdictID {
				checkpointAt, reviewed = i, cp
			}
		}
		if checkpointAt >= 0 && dispatchAt < 0 && ev.Kind == "dispatch" && ev.Line == "continue: at review fix after an outside review by D-7 (1 of 3)" {
			dispatchAt = i
		}
	}
	if verdictAt < 0 || checkpointAt < 0 || dispatchAt < 0 || !(verdictAt < checkpointAt && checkpointAt < dispatchAt) {
		t.Fatalf("record indexes verdict %d, reviewed checkpoint %d, dispatch %d; want all in that order", verdictAt, checkpointAt, dispatchAt)
	}
	if reviewed.Harness != "other" || reviewed.Model != "rev-model" || reviewed.Effort != "high" {
		t.Fatalf("reviewed checkpoint lane = %s/%s/%s, want the lane of the earlier reviewed checkpoint", reviewed.Harness, reviewed.Model, reviewed.Effort)
	}
	wantReport := "VERDICT: blocking: outside review by D-7\n\n" + findings
	foundReport := false
	for _, rep := range report.ReviewerReports(e.deps.ReportDir, id) {
		body, err := os.ReadFile(rep.Path)
		if err != nil {
			t.Fatalf("read report: %v", err)
		}
		if string(body) == wantReport {
			foundReport = true
			if !strings.HasSuffix(rep.Path, ".reviewer.read") {
				t.Fatalf("report path = %q, want a .reviewer.read file", rep.Path)
			}
		}
	}
	if !foundReport {
		t.Fatal("no .reviewer.read report holds the outside verdict and the findings")
	}

	// The fix prompt and the verification prompt both hold the findings.
	if got := len(e.herdr.argvs) - runs; got != 2 {
		t.Fatalf("new launches = %d, want the fix writer and the verification", got)
	}
	fixPrompt := e.herdr.argvs[runs][len(e.herdr.argvs[runs])-1]
	if !strings.Contains(fixPrompt, continueFixNote) || !strings.Contains(fixPrompt, findings) {
		t.Fatalf("fix prompt lacks the continue note or the findings:\n%s", fixPrompt)
	}
	verifyPrompt := e.herdr.argvs[runs+1][len(e.herdr.argvs[runs+1])-1]
	if !strings.Contains(verifyPrompt, verificationMarker) || !strings.Contains(verifyPrompt, findings) {
		t.Fatalf("verification prompt lacks the verification marker or the findings:\n%s", verifyPrompt)
	}

	// A plain continue lands the new sha.
	line, err = Continue(context.Background(), e.deps, e.repo, e.project, id, false)
	if err != nil {
		t.Fatalf("plain Continue: %v", err)
	}
	if want := fmt.Sprintf("continue %s: landed held task onto main", id); line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantStatus(t, e.led, id, "done")
	if len(e.git.landed) != 1 || e.git.landed[0] != [3]string{branch, "main", "Fix x (T-1)"} {
		t.Fatalf("landed = %v, want one landing of the kept branch", e.git.landed)
	}
	if got := heldLandedLines(t, e, id); len(got) != 1 || !strings.Contains(got[0], "verified sha-2") {
		t.Fatalf("landed lines = %q, want the landed proof naming sha-2", got)
	}
}

// TestOutsideFixRefused: every refusal of the outside round comes before the
// claim, writing no event, no report file and no pid.
func TestOutsideFixRefused(t *testing.T) {
	opts := ContinueOptions{FixOK: "D-7", Findings: "findings text"}

	t.Run("apply land mode", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		e.project.Land.Mode = config.LandApply
		want := fmt.Sprintf("task %s was held with --hold in squash mode, but [land] mode is not squash; set mode = \"squash\" again or close it", id)
		wantOutsideRefused(t, e, id, want, opts)
	})
	for _, tier := range []string{TierOneShot, TierSpec} {
		t.Run("tier "+tier, func(t *testing.T) {
			e := newEnv(t)
			r := reviewedReq()
			r.Hold = true
			r.Tier = tier
			id, _ := seedHeldWithRequest(t, &e, r)
			want := fmt.Sprintf("the task has no reviewer; relaunch it with --supersedes %s", id)
			wantOutsideRefused(t, e, id, want, opts)
		})
	}
	t.Run("missing worktree", func(t *testing.T) {
		e := newEnv(t)
		id, dir := seedHeldReviewed(t, &e)
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("the worktree %s is missing", dir), opts)
	})
	t.Run("worktree not clean", func(t *testing.T) {
		e := newEnv(t)
		id, dir := seedHeldReviewed(t, &e)
		e.git.dirty = map[string]bool{dir: true}
		wantOutsideRefused(t, e, id, fmt.Sprintf("the worktree %s is not clean; commit or discard its changes first", dir), opts)
	})
	t.Run("no held-ready event", func(t *testing.T) {
		e := newEnv(t)
		r := reviewedReq()
		r.Hold = true
		id, _ := seedStopped(t, e, r)
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
		v := addVerdict(t, e, id, "VERDICT: OK")
		addCheckpoint(t, e, id, checkpoint{Stage: "reviewed", SHA: "sha-1", ReportID: v, Harness: "other", Model: "rev-model"})
		if err := e.led.SetStatus(id, "ready"); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("task %s has no held-ready event; close it", id), opts)
	})
	t.Run("landing dispatch newer", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		if err := e.led.AddEvent(id, "dispatch", heldLandingPrefix+"main"); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("task %s already has a landing dispatch; finish the landing with a plain continue", id), opts)
	})
	t.Run("landed line newer", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		if err := e.led.AddEvent(id, "merge", "landed t/1-stop into main as sha-1; verified sha-1"); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("task %s already has a landed record; close it", id), opts)
	})
	t.Run("branch tip moved", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		e.git.headAnswer = "sha-2"
		wantOutsideRefused(t, e, id, "the branch tip sha-2 differs from the last checkpoint's sha sha-1", opts)
	})
	t.Run("no reviewed checkpoint", func(t *testing.T) {
		e := newEnv(t)
		r := reviewedReq()
		r.Hold = true
		id, _ := seedStopped(t, e, r)
		addCheckpoint(t, e, id, checkpoint{Stage: "written", SHA: "sha-1", Harness: "fake"})
		addCheckpoint(t, e, id, checkpoint{Stage: "tested", SHA: "sha-1", Harness: "fake"})
		if err := e.led.AddEvent(id, "merge", heldReadyLine("sha-1")); err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetStatus(id, "ready"); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("task %s has no \"reviewed\" checkpoint; an outside review needs the lane that reviewed", id), opts)
	})
	t.Run("outside round already used", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		if err := e.led.AddEvent(id, "dispatch", outsideFixDispatch+" by D-1 (1 of 3)"); err != nil {
			t.Fatal(err)
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("the one fix round after an outside review of %s is already used", id), opts)
	})
	t.Run("three continues used", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		for i := 1; i <= continueLimit; i++ {
			if err := e.led.AddEvent(id, "dispatch", fmt.Sprintf("continue: at writer after an outside stop (%d of %d)", i, continueLimit)); err != nil {
				t.Fatal(err)
			}
		}
		wantOutsideRefused(t, e, id, fmt.Sprintf("continue is limited to %d; this task already used %d", continueLimit, continueLimit), opts)
	})
	t.Run("live client", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		if err := e.led.SetClientPID(id, 4242); err != nil {
			t.Fatal(err)
		}
		liveClient(&e)
		wantOutsideRefused(t, e, id, "another client took the task", opts)
	})
	t.Run("quota spent", func(t *testing.T) {
		e := newEnv(t)
		id, _ := seedHeldReviewed(t, &e)
		opts := ContinueOptions{FixOK: "D-7", Findings: "findings text", QuotaCheck: func(context.Context, Lane, ContinueNext) error {
			return errors.New("no writer lane quota for a review fix")
		}}
		wantOutsideRefused(t, e, id, "no writer lane quota for a review fix", opts)
	})
}

// TestOutsideFixDryRun: a dry run prints the outside round's plan line and
// writes nothing, as a continue's dry run does.
func TestOutsideFixDryRun(t *testing.T) {
	e := newEnv(t)
	id, _ := seedHeldReviewed(t, &e)
	before, pid := eventRecords(t, e, id), clientPIDOf(t, e, id)
	reports := len(report.ReviewerReports(e.deps.ReportDir, id))
	quota := false
	line, err := ContinueWith(context.Background(), e.deps, e.repo, e.project, id, true, ContinueOptions{
		FixOK: "D-7", Findings: "findings text",
		QuotaCheck: func(context.Context, Lane, ContinueNext) error {
			quota = true
			return errors.New("a dry run must not check the quota")
		},
	})
	if err != nil {
		t.Fatalf("ContinueWith: %v", err)
	}
	want := fmt.Sprintf("continue %s: review fix after an outside review (1 of 3)", id)
	if line != want {
		t.Fatalf("line = %q, want %q", line, want)
	}
	wantNoHeldWrites(t, e, id, before, pid)
	if quota {
		t.Fatal("a dry run called QuotaCheck")
	}
	if got := len(report.ReviewerReports(e.deps.ReportDir, id)); got != reports {
		t.Fatalf("reviewer reports = %d, want the unchanged %d", got, reports)
	}
}
