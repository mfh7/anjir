package app_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writerCase is one resolution of the code-writer lane: the request's harness
// flag, the ledger settings set before the run, the project config lines, and
// the lane the writer run must get.
type writerCase struct {
	name     string
	flag     string
	settings [][2]string
	config   string
	harness  string
	model    string
}

// TestWriterLaneResolutionOrder checks that for each field the first non-empty
// source wins: the flag, the seat key, the old worker key, the project's seat
// override, then the roster.
func TestWriterLaneResolutionOrder(t *testing.T) {
	testenv.TempDir(t)
	override := func(h string) string { return "\n[seats.code-writer]\nharness = \"" + h + "\"\n" }
	cases := []writerCase{
		{
			name:     "flag beats settings, override and roster",
			flag:     "pi",
			settings: [][2]string{{"seat.code-writer.harness", "claude"}, {"worker.harness", "claude"}},
			config:   override("claude") + rosterLane("claude", "m1"),
			harness:  "pi",
		},
		{
			name:     "seat key beats the old worker key and the override",
			settings: [][2]string{{"seat.code-writer.harness", "pi"}, {"worker.harness", "claude"}},
			config:   override("claude") + rosterLane("claude", "m1"),
			harness:  "pi",
		},
		{
			name:     "old worker key beats the override",
			settings: [][2]string{{"worker.harness", "pi"}},
			config:   override("claude") + rosterLane("claude", "m1"),
			harness:  "pi",
		},
		{
			name:    "override beats the roster",
			config:  "\n[seats.code-writer]\nharness = \"pi\"\nmodel = \"m9\"\n" + rosterLane("claude", "m1"),
			harness: "pi",
			model:   "m9",
		},
		{
			name:    "roster when nothing else is set",
			config:  rosterLane("pi", "m2"),
			harness: "pi",
			model:   "m2",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, f, repo := rosterRepo(t, "", c.config, io.Discard)
			for _, kv := range c.settings {
				if err := a.Set(repo, kv[0], kv[1]); err != nil {
					t.Fatalf("Set %s: %v", kv[0], err)
				}
			}
			f.onRun = workerCommitsAndReports(t, a, repo)
			id, err := a.Run(context.Background(), repo, flow.Request{Title: "Lane", Prompt: "work", Harness: c.flag})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			runs, err := openLedger(t, repo).Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 1 || runs[0].Role != "code-writer" || runs[0].Harness != c.harness || runs[0].Model != c.model {
				t.Fatalf("runs = %+v, want code-writer on %s/%s", runs, c.harness, c.model)
			}
		})
	}
}

// TestReviewerLaneResolutionOrder checks the code-reviewer lane the same way:
// the seat key, then the old reviewer key, then the override, then the roster.
func TestReviewerLaneResolutionOrder(t *testing.T) {
	testenv.TempDir(t)
	cases := []struct {
		name     string
		settings [][2]string
		config   string
		harness  string
		model    string
	}{
		{
			name:     "seat key beats the old reviewer key",
			settings: [][2]string{{"seat.code-reviewer.harness", "claude"}, {"reviewer.harness", "codex"}},
			harness:  "claude",
		},
		{
			name:     "old reviewer key when no seat key",
			settings: [][2]string{{"reviewer.harness", "claude"}},
			harness:  "claude",
		},
		{
			name:    "override beats the roster",
			config:  "\n[seats.code-reviewer]\nharness = \"claude\"\nmodel = \"m7\"\n" + rosterLane("codex", "m1"),
			harness: "claude",
			model:   "m7",
		},
		{
			name:    "roster when nothing else is set",
			config:  rosterLane("claude", "m1"),
			harness: "claude",
			model:   "m1",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, f, repo := rosterRepo(t, "", c.config, io.Discard)
			for _, kv := range c.settings {
				if err := a.Set(repo, kv[0], kv[1]); err != nil {
					t.Fatalf("Set %s: %v", kv[0], err)
				}
			}
			f.onRun = reviewerAgent(t, a, repo)
			passBrief(t, repo, "work")
			id, err := a.Run(context.Background(), repo, flow.Request{
				Title: "Reviewer lane", Prompt: "work", Harness: "pi", Model: "m2",
				Tier: flow.TierReviewed, TierReason: "security",
			})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			runs, err := openLedger(t, repo).Runs(id)
			if err != nil {
				t.Fatal(err)
			}
			if len(runs) != 2 || runs[0].Role != "code-writer" || runs[1].Role != "code-reviewer" || runs[1].Harness != c.harness || runs[1].Model != c.model {
				t.Fatalf("runs = %+v, want the writer and code-reviewer on %s/%s, and no brief round (no brief-reviewer lane here)", runs, c.harness, c.model)
			}
		})
	}
}

// reviewerAgent acts like the agents of a reviewed run: the writer commits and
// reports, and the reviewer answers OK.
func reviewerAgent(t *testing.T, a *app.App, repo string) func(cwd, cmd string) {
	work := workerCommitsAndReports(t, a, repo)
	return func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}
}

// TestSeatProfilesOpenTheRunPrompts checks that the project's seat profiles
// reach the launch commands and open them, before the request.
func TestSeatProfilesOpenTheRunPrompts(t *testing.T) {
	testenv.TempDir(t)
	const writer = "WRITER-PROFILE: keep the diff narrow"
	const reviewer = "REVIEWER-PROFILE: judge against the spec"
	a, f, repo := rosterRepo(t, "", "\n[seats.code-writer]\nprofile = \""+writer+"\"\n\n[seats.code-reviewer]\nprofile = \""+reviewer+"\"\nharness = \"claude\"\n", io.Discard)
	var workerCmd, reviewerCmd string
	work := workerCommitsAndReports(t, a, repo)
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			workerCmd = cmd
			work(cwd, cmd)
			return
		}
		reviewerCmd = cmd
		m := reportRef.FindStringSubmatch(cmd)
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}
	passBrief(t, repo, "do the request")
	if _, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Profiles", Prompt: "do the request", Harness: "pi", Model: "m2",
		Tier: flow.TierReviewed, TierReason: "security",
	}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if i, j := strings.Index(workerCmd, writer), strings.Index(workerCmd, "do the request"); i < 0 || j < 0 || i > j {
		t.Errorf("worker command does not open with the writer profile before the request: %s", workerCmd)
	}
	if i, j := strings.Index(reviewerCmd, reviewer), strings.Index(reviewerCmd, "read-only reviewer"); i < 0 || j < 0 || i > j {
		t.Errorf("reviewer command does not open with the reviewer profile before the read-only rule: %s", reviewerCmd)
	}
}
