package app_test

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// setRunTimes overwrites a run's boundaries in the repository's ledger. An
// empty end leaves the run open.
func setRunTimes(t *testing.T, repo string, runID int64, start, end string) {
	t.Helper()
	raw, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	var endArg any
	if end != "" {
		endArg = end
	}
	if _, err := raw.Exec("UPDATE runs SET started_at = ?, ended_at = ? WHERE id = ?", start, endArg, runID); err != nil {
		t.Fatal(err)
	}
}

// writeSession writes one pi session file under the task's worktree lines.
func writeSession(t *testing.T, f finishedTask, lines ...string) {
	t.Helper()
	dir := piSessionDirFor(f.homeDir, filepath.Join(f.wtRoot, f.id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestShowCountsCallInLastFractionOfRun pins the sub-second boundary: a call
// written after the whole second the run ended in, but before the run's exact
// end, counts. A call after the end does not.
func TestShowCountsCallInLastFractionOfRun(t *testing.T) {
	f := newFinishedTask(t, "pi", "")
	setRunTimes(t, f.repo, f.run.ID, "2000-01-01T10:00:20.000000000Z", "2000-01-01T10:00:26.103482000Z")
	writeSession(t, f,
		piRecord("in", "2000-01-01T10:00:26.102852000Z", "model", 700, 0, 0),
		piRecord("after", "2000-01-01T10:00:26.200000000Z", "model", 9000, 0, 0),
	)

	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "  tokens: in 700 / out 0 (cached 0)") {
		t.Errorf("Show dropped the call written before the run's exact end:\n%s", out.String())
	}
	if strings.Contains(out.String(), "9000") {
		t.Errorf("Show counted a call after the run's exact end:\n%s", out.String())
	}
}

// TestShowLegacyWholeSecondEndCoversItsSecond pins rows written before run
// times had a fraction: the whole-second end stands for the end of that
// second, so a call inside it counts and a call in the next second does not.
func TestShowLegacyWholeSecondEndCoversItsSecond(t *testing.T) {
	f := newFinishedTask(t, "pi", "")
	setRunTimes(t, f.repo, f.run.ID, "2000-01-01T10:00:20Z", "2000-01-01T10:00:26Z")
	writeSession(t, f,
		piRecord("in", "2000-01-01T10:00:26.700000000Z", "model", 300, 0, 0),
		piRecord("next", "2000-01-01T10:00:27.000000000Z", "model", 9000, 0, 0),
	)

	var out bytes.Buffer
	if err := f.appl.Show(f.repo, f.id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "  tokens: in 300 / out 0 (cached 0)") {
		t.Errorf("legacy whole-second end dropped a call inside its second:\n%s", out.String())
	}
	if strings.Contains(out.String(), "9000") {
		t.Errorf("legacy whole-second end counted the next second:\n%s", out.String())
	}
}

// TestShowReviewedSameHarnessCountsEachModelOnce pins the reviewed tier: the
// worker's run stays open while a reviewer on the same harness but another
// model runs inside that window. Each run counts only its own model's calls,
// so the reviewer's call is not counted for the worker.
func TestShowReviewedSameHarnessCountsEachModelOnce(t *testing.T) {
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
	id, err := l.NewTask("Reviewed", "reviewed", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetBranch(id, "t/1-reviewed"); err != nil {
		t.Fatal(err)
	}
	workerRun, err := l.StartRun(id, "worker", "pi", "zai/glm-5.3-flash", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	reviewRun, err := l.StartRun(id, "reviewer", "pi", "openai/gpt-6.1-sol", "p2", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(reviewRun, "done", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(workerRun, "done", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }
	f := finishedTask{repo: repo, wtRoot: wtRoot, id: id, homeDir: home, appl: a}
	f.run.ID = workerRun
	setRunTimes(t, repo, workerRun, at(-time.Hour), at(-time.Minute))
	setRunTimes(t, repo, reviewRun, at(-30*time.Minute), at(-20*time.Minute))
	writeSession(t, f,
		piRecord("w1", at(-40*time.Minute), "glm-5.3-flash", 10, 0, 0),
		piRecord("r1", at(-25*time.Minute), "gpt-6.1-sol", 20, 0, 0),
	)

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	for run, want := range map[string]string{
		"- worker pi / zai/glm-5.3-flash:":    "  tokens: in 10 / out 0 (cached 0)",
		"- reviewer pi / openai/gpt-6.1-sol:": "  tokens: in 20 / out 0 (cached 0)",
	} {
		if got := tokensLineAfter(out.String(), run); got != want {
			t.Errorf("tokens under %q = %q, want %q:\n%s", run, got, want, out.String())
		}
	}
	if !strings.Contains(out.String(), "Tokens total: in 30 / out 0 (cached 0)") {
		t.Errorf("Show output lacks the total of 30:\n%s", out.String())
	}
}

// tokensLineAfter is the line after the run line that starts with prefix, or
// "" when there is none.
func tokensLineAfter(out, prefix string) string {
	lines := strings.Split(out, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, prefix) && i+1 < len(lines) {
			return lines[i+1]
		}
	}
	return ""
}

// TestShowCountsCallWrittenBeforeEndRun runs the real StartRun and EndRun: a
// call written after the run started, and before EndRun finished, must count.
// Whole-second run times dropped it, the bug this pins.
func TestShowCountsCallWrittenBeforeEndRun(t *testing.T) {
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
	id, err := l.NewTask("Fresh", "one-shot", "t/1-fresh")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(id, "worker", "pi", "test/model", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	written := time.Now().UTC()
	f := finishedTask{repo: repo, wtRoot: wtRoot, id: id, homeDir: home, appl: a}
	writeSession(t, f, piRecord("fresh", written.Format(time.RFC3339Nano), "model", 555, 0, 0))
	if err := l.EndRun(runID, "done", ""); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "  tokens: in 555 / out 0 (cached 0)") {
		t.Errorf("Show dropped a call written before EndRun finished:\n%s", out.String())
	}
}
