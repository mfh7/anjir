package e2e_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// stallApp is newApp with a 50 ms stall bound, and a Claude Code config
// directory in which the fake creates the worktree's session directory. The
// guard then reads an empty session directory: no activity, so the worker
// looks stalled as soon as its foreground command hangs.
func stallApp(t *testing.T, f *fakeHerdr) *app.App {
	t.Helper()
	f.claudeDir = t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", f.claudeDir)
	return app.New(app.Opts{
		LookPath:          noHarness,
		SkipOverrideGuard: true,
		Herdr:             f,
		HerdrBin:          "/nonexistent/anjir2-tests-must-not-run-herdr",
		HarnessOverrides:  filepath.Join(t.TempDir(), "no-overrides.toml"),
		StallAfter:        50 * time.Millisecond,
	})
}

// TestStalledWorkerIsInterruptedAndLands runs a worker whose foreground
// sleep never returns. The guard sends Escape, which kills the sleep, then the
// stall prompt; the worker files its report and the change lands.
func TestStalledWorkerIsInterruptedAndLands(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done", hang: true, recovers: true}

	id, err := stallApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if f.interrupts != 1 {
		t.Fatalf("Escape sent %d times, want exactly once", f.interrupts)
	}
	if len(f.prompts) != 1 || !strings.Contains(f.prompts[0], "your last command ran for a long time") {
		t.Fatalf("prompts = %q, want the stall prompt once", f.prompts)
	}
	if got := git(t, repo, "show", "main:feature.txt"); got != "done" {
		t.Errorf("feature.txt on main = %q, want done", got)
	}

	l := openLedger(t, repo)
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var watchdog []string
	for _, e := range events {
		if e.Kind == "watchdog" {
			watchdog = append(watchdog, e.Line)
		}
	}
	if len(watchdog) != 1 || !strings.HasPrefix(watchdog[0], "stalled 50ms: interrupted the agent") {
		t.Errorf("watchdog events = %q, want the one stall line", watchdog)
	}
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Errorf("task status = %q, want done", task.Status)
	}
}

// TestStalledWorkerThatStaysStuckStops runs the same hung worker, which never
// files a report after the interrupt. The second stall stops the task: the
// escalate line names the stall, the run ends with reason stalled, and nothing
// lands.
func TestStalledWorkerThatStaysStuckStops(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done", hang: true}

	id, err := stallApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
	})
	if err == nil {
		t.Fatal("Run succeeded; want the stuck worker stopped")
	}
	if f.interrupts != 1 {
		t.Fatalf("Escape sent %d times, want exactly once", f.interrupts)
	}
	l := openLedger(t, repo)
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "stopped" {
		t.Errorf("task status = %q, want stopped", task.Status)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var escalate, watchdog []string
	for _, e := range events {
		switch e.Kind {
		case "escalate":
			escalate = append(escalate, e.Line)
		case "watchdog":
			watchdog = append(watchdog, e.Line)
		}
	}
	if len(escalate) != 1 || !strings.Contains(escalate[0], "stalled: no activity") {
		t.Errorf("escalate = %q, want the stall named", escalate)
	}
	if len(watchdog) != 2 || watchdog[1] != "stalled twice: stopping" {
		t.Errorf("watchdog = %q, want the first stall then stalled twice", watchdog)
	}
	runs, err := l.Runs(id)
	if err != nil {
		t.Fatal(err)
	}
	if len(runs) != 1 || runs[0].Status != "stopped" || runs[0].Reason.String != "stalled" {
		t.Errorf("runs = %+v, want one run stopped with reason stalled", runs)
	}
	if !hasBranch(t, repo, "t/"+strings.TrimPrefix(id, "T-")+"-add-feature-txt") {
		t.Error("task branch gone; the worktree and branch must be kept")
	}
	if _, err := os.Stat(filepath.Join(f.cwd)); err != nil {
		t.Errorf("worktree %s not kept: %v", f.cwd, err)
	}
}
