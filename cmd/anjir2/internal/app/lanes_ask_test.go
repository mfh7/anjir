package app_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestGivenLaneFallbackUsesAskLine is N1: a given lane with no quota left falls
// back to the first roster lane that is above 0 and at or above its ask line,
// never to a lane that is under it.
func TestGivenLaneFallbackUsesAskLine(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	roster := rosterLane("claude", "m1") + rosterLane("pi", "m2") + rosterLane("codex", "m3")
	_, f, repo := rosterRepo(t, "", roster, &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 5, "codex/m3": 50}, nil))
	f.onRun = workerCommitsAndReports(t, a, repo)

	id, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	runs, err := openLedger(t, repo).Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Harness != "codex" || runs[0].Model != "m3" {
		t.Fatalf("runs = %+v, want one run on codex/m3", runs)
	}
	for _, want := range []string{
		"skipped lane: pi/m2: 5 percent, under its ask line 10\n",
		"quota: claude/m1 has 0 percent left; falling back in roster order to codex/m3\n",
	} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	}
}

// TestGivenLaneFallbackAllUnderAsks: a given lane with no quota left whose
// every other roster lane is under its ask line names the given lane first in
// the *UnderError, records one open decision and starts nothing (D-661 U2 a).
func TestGivenLaneFallbackAllUnderAsks(t *testing.T) {
	testenv.TempDir(t)
	var stderr bytes.Buffer
	roster := rosterLane("claude", "m1") + rosterLane("pi", "m2") + rosterLane("codex", "m3")
	_, f, repo := rosterRepo(t, "", roster, &stderr)
	a := quotaApp(t, f, &stderr, newQuotaRead(map[string]int{"claude/m1": 0, "pi/m2": 5, "codex/m3": 5}, nil))

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Ask", Prompt: "work", Harness: "claude", Model: "m1"})
	var under *quota.UnderError
	if !errors.As(err, &under) {
		t.Fatalf("Run error = %v, want a *quota.UnderError", err)
	}
	start := "quota: no lane at or above its ask line: claude/m1: 0 percent left; pi/m2: 5 percent, under its ask line 10; codex/m3: 5 percent, under its ask line 10"
	if !strings.HasPrefix(err.Error(), start) {
		t.Errorf("Run error = %q, want it to start with %q", err, start)
	}
	if !strings.Contains(err.Error(), "waiting on D-1") {
		t.Errorf("Run error = %q, want the ask step naming D-1", err)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
	ds, err := openLedger(t, repo).Decisions()
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 1 || !ds[0].Open || !strings.HasPrefix(ds[0].Question, `quota: run "Ask":`) {
		t.Fatalf("decisions = %+v, want one open quota question of this run", ds)
	}
}
