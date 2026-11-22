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

// TestGivenLaneFallbackAllUnderRefuses: a given lane with no quota left whose
// every other roster lane is under its ask line refuses the launch with the
// pick's error, before a task is recorded.
func TestGivenLaneFallbackAllUnderRefuses(t *testing.T) {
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
	if want := "quota: no lane at or above its ask line: pi/m2: 5 percent, under its ask line 10; codex/m3: 5 percent, under its ask line 10"; err.Error() != want {
		t.Errorf("Run error = %q, want %q", err, want)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks = %+v, %v; want none", tasks, err)
	}
}
