package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestFlagLaneTakesRosterEffort: a reviewer lane given by flags with no effort
// takes the effort of the roster lane with the same harness and model.
func TestFlagLaneTakesRosterEffort(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+rosterLane("pi", "m3")+"effort = \"zz-roster-effort\"\n", &stderr)
	work := workerCommitsAndReports(t, a, repo)
	var reviewerCmd string
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		reviewerCmd = cmd
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	passBrief(t, repo, "work")
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Effort", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
		Reviewer: flow.Lane{Harness: "pi", Model: "m3"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(reviewerCmd, "zz-roster-effort") {
		t.Errorf("reviewer command lacks the roster effort: %s", reviewerCmd)
	}
}

// TestFlagEffortWinsOverRoster: an explicit reviewer effort still wins over the
// roster lane's effort.
func TestFlagEffortWinsOverRoster(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+rosterLane("pi", "m3")+"effort = \"zz-roster-effort\"\n", &stderr)
	work := workerCommitsAndReports(t, a, repo)
	var reviewerCmd string
	f.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			work(cwd, cmd)
			return
		}
		reviewerCmd = cmd
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "VERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	passBrief(t, repo, "work")
	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Effort", Prompt: "work", Tier: flow.TierReviewed, TierReason: "security",
		Reviewer: flow.Lane{Harness: "pi", Model: "m3", Effort: "zz-flag-effort"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(reviewerCmd, "zz-flag-effort") {
		t.Errorf("reviewer command lacks the flag effort: %s", reviewerCmd)
	}
	if strings.Contains(reviewerCmd, "zz-roster-effort") {
		t.Errorf("reviewer command carries the roster effort over the flag: %s", reviewerCmd)
	}
}

// TestFlagWriterLaneTakesRosterEffort: the same rule fills the writer lane
// given by flags.
func TestFlagWriterLaneTakesRosterEffort(t *testing.T) {
	testenv.TempDir(t)
	isolateSessions(t)
	var stderr bytes.Buffer
	a, f, repo := rosterRepo(t, "", rosterLane("pi", "m2")+"effort = \"zz-roster-effort\"\n", &stderr)
	work := workerCommitsAndReports(t, a, repo)
	var writerCmd string
	f.onRun = func(cwd, cmd string) {
		writerCmd = cmd
		work(cwd, cmd)
	}

	_, err := a.Run(context.Background(), repo, flow.Request{
		Title: "Effort", Prompt: "work", Harness: "pi", Model: "m2",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(writerCmd, "zz-roster-effort") {
		t.Errorf("writer command lacks the roster effort: %s", writerCmd)
	}
}

// TestContinueReviewerLaneTakesRosterEffort: a reviewer lane override on a
// continue with no effort takes the roster lane's effort.
func TestContinueReviewerLaneTakesRosterEffort(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	worktrees := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg := fmt.Sprintf(`test_cmd = "true"
worktrees_dir = %q

[[roster]]
harness = "pi"
model = "m3"
effort = "zz-roster-effort"
`, worktrees)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	bootstrap := app.New(app.Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")

	worktree := filepath.Join(worktrees, "T-1")
	git(t, repo, "worktree", "add", "-b", "t/1-roster-effort", worktree, "main")
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "marker.txt")
	git(t, worktree, "commit", "-m", "worker: marker")

	l := openLedger(t, repo)
	id, err := l.NewTask("Roster effort", "reviewed", "t/1-roster-effort")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	stored := flow.Request{
		Title: "Roster effort", Prompt: "add marker", Harness: "pi", Model: "test/model",
		Tier: flow.TierReviewed, ReviewerSeat: "code-reviewer",
		Reviewer: flow.Lane{Harness: "pi", Model: "old-rev"},
	}
	encoded, err := json.Marshal(stored)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	sha := git(t, worktree, "rev-parse", "HEAD")
	checkpoint := fmt.Sprintf(`{"stage":"tested","sha":%q,"harness":"pi","model":"test/model","fix_used":false}`, sha)
	if err := l.AddEvent(id, "checkpoint", checkpoint); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	l.Close()

	if _, err := app.New(app.Opts{}).AddDecision(repo, "which reviewer?", "review on pi/m3", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	fake := &resumeHerdr{fakeHerdr: &fakeHerdr{t: t, repo: repo}, alive: true}
	a := app.New(app.Opts{Herdr: fake, HerdrBin: noRealHerdr, Decision: "D-1"})
	var reviewerCmd string
	fake.onRun = func(cwd, cmd string) {
		if !strings.Contains(cmd, "read-only reviewer") {
			return
		}
		reviewerCmd = cmd
		m := reportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("reviewer command has no report instruction: %s", cmd)
		}
		if err := a.ReportWithRole(repo, m[1], "reviewer", "looks good\nVERDICT: OK"); err != nil {
			t.Fatalf("reviewer report: %v", err)
		}
	}

	var out bytes.Buffer
	override := flow.Lane{Harness: "pi", Model: "m3"}
	if err := a.Continue(context.Background(), repo, id, false, override, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if !strings.Contains(reviewerCmd, "zz-roster-effort") {
		t.Errorf("reviewer command lacks the roster effort: %s", reviewerCmd)
	}
}
