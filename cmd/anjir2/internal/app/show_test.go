package app_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isolateSessions points the harness session directories at a temporary home,
// so a test never reads the machine's real pi or Claude sessions.
func isolateSessions(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	return home
}

// piSessionDirFor is pi's session directory for a worktree path, named the
// way pi names it: the path without its leading slash, slashes as dashes,
// wrapped in two dashes.
func piSessionDirFor(home, cwd string) string {
	name := "--" + strings.ReplaceAll(strings.TrimPrefix(cwd, "/"), "/", "-") + "--"
	return filepath.Join(home, ".pi", "agent", "sessions", name)
}

// piRecord is one pi assistant record with the given id, timestamp and usage,
// made by model. The ledger names runs "test/model" and pi names the bare model.
func piRecord(id, ts, model string, in, out, cacheRead int64) string {
	return fmt.Sprintf(`{"type":"message","id":%q,"timestamp":%q,"message":{"role":"assistant","model":%q,"usage":{"input":%d,"output":%d,"cacheRead":%d,"cacheWrite":0}}}`,
		id, ts, model, in, out, cacheRead)
}

// finishedTask is a repository with a worktrees directory configured and one
// task that ran once with harness and then finished. The branch is recorded
// but never created, as after landing.
type finishedTask struct {
	repo    string
	wtRoot  string
	id      string
	run     ledger.Run
	appl    *app.App
	homeDir string
}

func newFinishedTask(t *testing.T, harness, stat string) finishedTask {
	t.Helper()
	home := isolateSessions(t)
	repo := initRepo(t)
	wtRoot := filepath.Join(t.TempDir(), "wt")
	writeProject(t, repo, "true", wtRoot)
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")

	l := openLedger(t, repo)
	id, err := l.NewTask("Measured", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetBranch(id, "t/1-measured"); err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(id, "worker", harness, "test/model", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatal(err)
	}
	if stat != "" {
		if err := l.SetDiffstat(id, stat); err != nil {
			t.Fatal(err)
		}
	}
	runs, err := l.Runs(id)
	if err != nil || len(runs) != 1 {
		t.Fatalf("runs = %d, %v", len(runs), err)
	}
	return finishedTask{repo: repo, wtRoot: wtRoot, id: id, run: runs[0], appl: a, homeDir: home}
}

// TestShowPrintsTokensAndStoredDiffstat pins that Show reads each run's tokens
// from the harness session files inside the run's window, and prints the
// diffstat stored before landing once the branch is gone.
func TestShowPrintsTokensAndStoredDiffstat(t *testing.T) {
	const stat = " marker.txt | 1 +\n 1 file changed, 1 insertion(+)"
	f := newFinishedTask(t, "pi", stat)

	dir := piSessionDirFor(f.homeDir, filepath.Join(f.wtRoot, f.id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := []string{
		piRecord("c1", f.run.StartedAt, "model", 1000, 200, 300),
		piRecord("c2", f.run.EndedAt.String, "model", 500, 100, 0),
		// Outside the run's window: must not count.
		piRecord("old", "2000-01-01T00:00:00Z", "model", 999999, 999999, 0),
	}
	if err := os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	for _, want := range []string{
		"- worker pi / test/model:",
		"  tokens: in 1500 / out 300 (cached 300)",
		"Tokens total: in 1500 / out 300 (cached 300)",
		"Diffstat:\n" + stat,
	} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("Show output lacks %q:\n%s", want, out.String())
		}
	}
}

// TestShowUnsupportedHarnessPrintsReason pins that a harness without usage
// support shows the error as the run's token line and Show still succeeds.
func TestShowUnsupportedHarnessPrintsReason(t *testing.T) {
	f := newFinishedTask(t, "codex", "")

	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show failed over usage: %v", err)
	}
	want := `  tokens unavailable: usage: harness "codex" is not supported yet`
	if !strings.Contains(out.String(), want) {
		t.Errorf("Show output lacks %q:\n%s", want, out.String())
	}
}

// TestShowPrintsReviewSection pins that `show` of a task that has a reviewer
// report in the inbox prints a REVIEW section with the report's path and body.
func TestShowPrintsReviewSection(t *testing.T) {
	f := newFinishedTask(t, "pi", "")

	// Write a reviewer report into the inbox for this task.
	inbox := filepath.Join(f.repo, ".anjir2", "inbox")
	taskFolder := filepath.Join(inbox, f.id)
	if err := os.MkdirAll(taskFolder, 0o755); err != nil {
		t.Fatal(err)
	}
	reportPath := filepath.Join(taskFolder, "1000.reviewer.txt")
	if err := os.WriteFile(reportPath, []byte("VERDICT: OK\nfindings here"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "REVIEW:") {
		t.Errorf("show output lacks the REVIEW heading:\n%s", text)
	}
	if !strings.Contains(text, reportPath) {
		t.Errorf("show output lacks the report path %q:\n%s", reportPath, text)
	}
	if !strings.Contains(text, "findings here") {
		t.Errorf("show output lacks the report body:\n%s", text)
	}
}

// TestShowNoReviewSectionWhenNoReports pins that `show` of a task with no
// reviewer reports in the inbox prints no REVIEW section.
func TestShowNoReviewSectionWhenNoReports(t *testing.T) {
	f := newFinishedTask(t, "pi", "")
	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if strings.Contains(out.String(), "REVIEW:") {
		t.Errorf("show output has a REVIEW section, want none:\n%s", out.String())
	}
}

// TestShowSpecParent: a done spec parent prints its tier, its status and the
// fact that it has no diff of its own, not a branch that is gone.
func TestShowSpecParent(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")
	l := openLedger(t, repo)
	id, err := l.NewTask("Build it", "spec", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	text := out.String()
	for _, want := range []string{"Tier: spec", "Status: done", "none: the spec tier lands its tickets"} {
		if !strings.Contains(text, want) {
			t.Errorf("show output = %q, want it to contain %q", text, want)
		}
	}
	if strings.Contains(text, "unavailable") {
		t.Errorf("show output = %q, want no unavailable diffstat", text)
	}
}

// TestShowLiveBranchAddsPackageLines: a task without a stored diffstat, whose
// branch still exists, gets the live diffstat and the package line block.
func TestShowLiveBranchAddsPackageLines(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")
	git(t, repo, "checkout", "-b", "t/1-live")
	if err := os.MkdirAll(filepath.Join(repo, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "pkg", "a.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	commitAll(t, repo, "add a package")
	git(t, repo, "checkout", "main")

	l := openLedger(t, repo)
	id, err := l.NewTask("Live", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetBranch(id, "t/1-live"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "pkg/a.go") {
		t.Errorf("show output lacks the live diffstat:\n%s", text)
	}
	if !strings.Contains(text, "Package lines (source files per directory, tests excluded, before -> after;") || !strings.Contains(text, "  pkg new -> 1\n") {
		t.Errorf("show output lacks the package line block:\n%s", text)
	}
}
