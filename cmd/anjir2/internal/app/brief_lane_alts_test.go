package app_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

const briefOK = "looks good\nVERDICT: OK"

// briefAltsRepo is a committed repository whose project has four roster lanes
// and a reviewer seat, with an App on the fake herdr.
func briefAltsRepo(t *testing.T, decision string) (*app.App, *fakeHerdr, string) {
	t.Helper()
	isolateSessions(t)
	repo := initRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`test_cmd = "true"
worktrees_dir = %q

[[roster]]
harness = "pi"
model = "m2"

[[roster]]
harness = "codex"
model = "rev"

[[roster]]
harness = "omp"
model = "alt-a"

[[roster]]
harness = "pi"
model = "alt-b"

[seats.brief-reviewer]
harness = "codex"
model = "rev"
lanes = [{ harness = "pi", model = "openai/gpt-6.2-sol" }, { harness = "claude", model = "opus" }, { harness = "pi", model = "zai/glm-5.3" }]
`, filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := app.New(app.Opts{}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := app.New(app.Opts{}).Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")
	f := &fakeHerdr{t: t, repo: repo}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Decision: decision, SkipOverrideGuard: true,
		NoBoard: true, NoWatchdog: true, NoNotify: true, Stderr: io.Discard,
		LookPath: func(string) (string, error) { return "/bin/true", nil }})
	return a, f, repo
}

// briefAndWorker answers the brief round with verdict and lets the writer
// commit and report.
func briefAndWorker(t *testing.T, a *app.App, repo, verdict string) func(cwd, cmd string) {
	t.Helper()
	work := workerCommitsAndReports(t, a, repo)
	return func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("brief reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", verdict); err != nil {
			t.Fatalf("brief reviewer report: %v", err)
		}
	}
}

// briefStored reads the request a task stored.
func briefStored(t *testing.T, repo, id string) flow.Request {
	t.Helper()
	l := openLedger(t, repo)
	encoded, _, ok, err := l.TaskRequest(id)
	if err != nil || !ok {
		t.Fatalf("TaskRequest(%s) = %q, %v, %v; want a stored request", id, encoded, ok, err)
	}
	var r flow.Request
	if err := json.Unmarshal([]byte(encoded), &r); err != nil {
		t.Fatalf("stored request of %s is not JSON: %v", id, err)
	}
	return r
}

// TestOneShotBriefLaneGetsAlternatives: a one-shot's brief lane, from the
// brief-reviewer seat or from the reviewer flags, gets the rest of that seat's
// lanes as its brief alternatives, never the roster.
func TestOneShotBriefLaneGetsAlternatives(t *testing.T) {
	brief := flow.Lane{Harness: "codex", Model: "rev"}
	wantAlts := []flow.Lane{{Harness: "pi", Model: "openai/gpt-6.2-sol"}, {Harness: "claude", Model: "opus"}, {Harness: "pi", Model: "zai/glm-5.3"}}
	cases := []struct {
		name     string
		decision string
		req      flow.Request
	}{
		{
			name: "brief-reviewer seat",
			req:  flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2"},
		},
		{
			name:     "reviewer flags",
			decision: "D-1",
			req: flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2",
				Reviewer: brief},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, f, repo := briefAltsRepo(t, c.decision)
			f.onRun = briefAndWorker(t, a, repo, briefOK)

			id, err := a.Run(context.Background(), repo, c.req)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			stored := briefStored(t, repo, id)
			if stored.BriefReviewer != brief {
				t.Fatalf("BriefReviewer = %+v, want %+v", stored.BriefReviewer, brief)
			}
			if stored.Reviewer != (flow.Lane{}) {
				t.Fatalf("Reviewer = %+v, want none on a one-shot", stored.Reviewer)
			}
			if !slices.Equal(stored.BriefAlts, wantAlts) || len(stored.ReviewerAlts) != 0 {
				t.Fatalf("BriefAlts = %+v, ReviewerAlts = %+v; want %+v and none", stored.BriefAlts, stored.ReviewerAlts, wantAlts)
			}
		})
	}
}

// TestContinueOverrideRebuildsBriefAlts: a continue that changes a one-shot
// brief lane stores the brief-reviewer seat's order without the new lane's
// model as BriefAlts, and leaves the stored ReviewerAlts as they were.
func TestContinueOverrideRebuildsBriefAlts(t *testing.T) {
	a, f, repo := briefAltsRepo(t, "")
	worktree := filepath.Join(t.TempDir(), "wt", "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-brief", worktree, "main")

	l := openLedger(t, repo)
	id, err := l.NewTask("Brief", flow.TierOneShot, "t/1-brief")
	if err != nil {
		t.Fatal(err)
	}
	stored, err := json.Marshal(flow.Request{
		Title: "Brief", Prompt: "work", Harness: "pi", Model: "m2",
		Tier: flow.TierOneShot, ReviewerSeat: "code-reviewer",
		BriefReviewer: flow.Lane{Harness: "codex", Model: "rev"},
		ReviewerAlts:  []flow.Lane{{Harness: "omp", Model: "alt-a"}, {Harness: "pi", Model: "alt-b"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(stored), worktree); err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(id, "brief-reviewer", "codex", "rev", "pane-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(runID, "stopped", "provider blocked: usage_limit_reached"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	l.Close()

	if _, err := a.AddDecision(repo, "which reviewer?", "review on omp with alt-a", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	f.onRun = briefAndWorker(t, a, repo, briefOK)
	override := flow.Lane{Harness: "omp", Model: "alt-a"}
	cont := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, Decision: "D-1", SkipOverrideGuard: true,
		NoBoard: true, NoWatchdog: true, NoNotify: true, Stderr: io.Discard,
		LookPath: func(cmd string) (string, error) { return "/bin/" + cmd, nil }})
	if err := cont.Continue(context.Background(), repo, id, false, override, io.Discard); err != nil {
		t.Fatalf("Continue: %v", err)
	}

	got := briefStored(t, repo, id)
	wantBrief := []flow.Lane{{Harness: "pi", Model: "openai/gpt-6.2-sol"}, {Harness: "claude", Model: "opus"}, {Harness: "pi", Model: "zai/glm-5.3"}}
	wantReviewer := []flow.Lane{{Harness: "omp", Model: "alt-a"}, {Harness: "pi", Model: "alt-b"}}
	if got.BriefReviewer != override || got.Reviewer != (flow.Lane{}) {
		t.Fatalf("stored reviewer = %+v, brief = %+v; want the brief lane %+v only", got.Reviewer, got.BriefReviewer, override)
	}
	if !slices.Equal(got.BriefAlts, wantBrief) {
		t.Fatalf("BriefAlts = %+v, want the brief-reviewer seat's order %+v", got.BriefAlts, wantBrief)
	}
	if !slices.Equal(got.ReviewerAlts, wantReviewer) {
		t.Fatalf("ReviewerAlts = %+v, want the stored %+v unchanged", got.ReviewerAlts, wantReviewer)
	}
}
