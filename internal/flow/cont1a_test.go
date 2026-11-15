package flow

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// checkpoints reads the checkpoint events of a task in order.
func checkpoints(t *testing.T, l *ledger.Ledger, id string) []checkpoint {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var out []checkpoint
	for _, event := range events {
		if event.Kind != "checkpoint" {
			continue
		}
		var cp checkpoint
		if err := json.Unmarshal([]byte(event.Line), &cp); err != nil {
			t.Fatalf("checkpoint %d: %v", event.ID, err)
		}
		out = append(out, cp)
	}
	return out
}

// wantCause fails unless the task recorded exactly one cause event with want.
func wantCause(t *testing.T, l *ledger.Ledger, id, want string) {
	t.Helper()
	got := eventLines(t, l, id, "cause")
	if len(got) != 1 || got[0] != want {
		t.Fatalf("cause events = %v, want [%s]", got, want)
	}
}

func TestStopCauseOutside(t *testing.T) {
	cases := map[string]error{
		"quota":   outside(errors.New("quota: no lane at or above 90 percent")),
		"timeout": context.DeadlineExceeded,
	}
	for name, cause := range cases {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			id, err := e.led.NewTask("Stop", TierOneShot, "")
			if err != nil {
				t.Fatal(err)
			}
			_ = e.deps.finalize(context.Background(), e.repo, id, nil, "", "", "stopped", "stopped", cause)
			wantCause(t, e.led, id, causeOutside)
		})
	}
	t.Run("index.lock land", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		e.git.landErr = errors.New("land: git index.lock held (5 tries)")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeOutside)
	})
	t.Run("bad object merge", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		e.git.landErr = errors.New("squash merge failure: bad object")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeOutside)
	})
	t.Run("herdr connection refused", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.newPaneErr = errors.New("connection refused")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeOutside)
	})
}

func TestStopCauseUnset(t *testing.T) {
	t.Run("blocking verification", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		still := "the fix still drops the last byte\nVERDICT: blocking: the fix still drops the last byte"
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, still, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeUnset)
	})
	t.Run("blocking verification mentions quota", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		still := "quota is fine but the fix still drops the last byte\nVERDICT: blocking: quota does not fix the parse"
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, still, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeUnset)
	})
	t.Run("test still failing after the fix", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		e.herdr.onRun = routeRuns(e, e.workerReports("did the thing"), blockVerdict)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		calls := 0
		e.deps.TestRunner = func(_ context.Context, _, _ string) (string, error) {
			calls++
			if calls == 1 {
				return "", nil
			}
			return "FAIL after fix", errors.New("exit 1")
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err == nil {
			t.Fatal("Run: want an error")
		}
		wantCause(t, e.led, id, causeUnset)
	})
}

func TestCheckpointAfterEachStage(t *testing.T) {
	t.Run("reviewed with one fix", func(t *testing.T) {
		e := newEnv(t)
		withOther(&e)
		var n reviewLaunches
		e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
		e.herdr.onPrompt = e.workerReportsAgain("fixed it")
		e.git.headFn = func(n int) string {
			switch {
			case n <= 4:
				return "sha-a"
			case n <= 7:
				return "sha-b"
			default:
				return "sha-c"
			}
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		cps := checkpoints(t, e.led, id)
		wantStages := []string{"written", "tested", "reviewed", "fixed", "fixed", "verified"}
		wantSHAs := []string{"sha-a", "sha-a", "sha-a", "sha-a", "sha-b", "sha-b"}
		if len(cps) != len(wantStages) {
			t.Fatalf("checkpoints = %+v, want %d", cps, len(wantStages))
		}
		for i, cp := range cps {
			if cp.Stage != wantStages[i] || cp.SHA != wantSHAs[i] {
				t.Fatalf("checkpoint %d = %+v, want stage %s sha %s", i, cp, wantStages[i], wantSHAs[i])
			}
		}
		if !cps[3].FixUsed || !cps[4].FixUsed || !cps[5].FixUsed {
			t.Fatalf("fix used = %v, %v, %v; want true after the fix", cps[3].FixUsed, cps[4].FixUsed, cps[5].FixUsed)
		}
	})
	t.Run("one-shot", func(t *testing.T) {
		e := newEnv(t)
		e.herdr.onRun = e.workerReports("did the thing")
		e.git.headFn = func(n int) string {
			if n <= 3 {
				return "sha-a"
			}
			return "sha-b"
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		cps := checkpoints(t, e.led, id)
		if len(cps) != 2 || cps[0].Stage != "written" || cps[1].Stage != "tested" {
			t.Fatalf("checkpoints = %+v, want written then tested", cps)
		}
		if cps[0].SHA != "sha-a" || cps[1].SHA != "sha-a" {
			t.Fatalf("checkpoint shas = %q, %q; want sha-a", cps[0].SHA, cps[1].SHA)
		}
	})
	t.Run("one-shot with a test-gate fix", func(t *testing.T) {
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
		e.git.headFn = func(n int) string {
			switch {
			case n <= 2:
				return "sha-a"
			case n <= 5:
				return "sha-b"
			default:
				return "sha-c"
			}
		}
		id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		cps := checkpoints(t, e.led, id)
		wantStages := []string{"written", "fixed", "fixed", "tested"}
		wantSHAs := []string{"sha-a", "sha-a", "sha-b", "sha-b"}
		if len(cps) != len(wantStages) {
			t.Fatalf("checkpoints = %+v, want %d", cps, len(wantStages))
		}
		for i, cp := range cps {
			if cp.Stage != wantStages[i] || cp.SHA != wantSHAs[i] {
				t.Fatalf("checkpoint %d = %+v, want stage %s sha %s", i, cp, wantStages[i], wantSHAs[i])
			}
		}
		if !cps[1].FixUsed || !cps[2].FixUsed || !cps[3].FixUsed {
			t.Fatalf("fix used = %v, %v, %v; want true after the test-gate fix", cps[1].FixUsed, cps[2].FixUsed, cps[3].FixUsed)
		}
	})
}

func TestLandRefusesTipOtherThanVerified(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	var n reviewLaunches
	e.herdr.onRun = verifyRoutes(e, e.workerReports("did the thing"), blockVerdict, verifyOK, &n)
	e.herdr.onPrompt = e.workerReportsAgain("fixed it")
	e.git.headFn = func(n int) string {
		if n <= 6 {
			return "sha-a"
		}
		return "sha-b"
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, reviewedReq())
	if err == nil || !strings.Contains(err.Error(), "verified sha") {
		t.Fatalf("Run error = %v, want the verified-sha refusal", err)
	}
	if len(e.git.landed) != 0 {
		t.Fatalf("landed = %v, want nothing landed", e.git.landed)
	}
	wantCause(t, e.led, id, causeOutside)
	wantStatus(t, e.led, id, "stopped")
}

func TestMergeNoteNamesVerifiedSha(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	e.git.headFn = func(n int) string {
		if n <= 3 {
			return "sha-verified"
		}
		return "sha-main"
	}
	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	merge := eventLines(t, e.led, id, "merge")
	if len(merge) != 1 || !strings.Contains(merge[0], "sha-verified") || !strings.Contains(merge[0], "sha-main") {
		t.Fatalf("merge event = %v, want both shas", merge)
	}
}
