package app_test

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestShowFixRunKeepsTheTokenTotal: the flow now ends the writer's run when its
// report is consumed and opens a NEW code-writer run for a fix round. The run
// list shows that extra run honestly, and the task's token total is unchanged:
// tokens are measured per run window, and a call belongs to exactly one run, so
// a fix run never double counts the session data it covers.
func TestShowFixRunKeepsTheTokenTotal(t *testing.T) {
	home := isolateSessions(t)
	repo := initRepo(t)
	wtRoot := t.TempDir()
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
	workerRun, err := l.StartRun(id, "code-writer", "pi", "zai/glm-5.3-flash", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	at := func(d time.Duration) string { return now.Add(d).Format(time.RFC3339Nano) }
	f := finishedTask{repo: repo, wtRoot: wtRoot, id: id, homeDir: home, appl: a}
	// Two model calls of the same lane: the writer's first round and its fix.
	writeSession(t, f,
		piRecord("w1", at(-50*time.Minute), "glm-5.3-flash", 10, 0, 0),
		// Written exactly when the writer's report was consumed: the writer
		// run's end is the fix run's start, so both windows cover it and it
		// must still count once.
		piRecord("edge", at(-40*time.Minute), "glm-5.3-flash", 5, 0, 0),
		piRecord("f1", at(-20*time.Minute), "glm-5.3-flash", 15, 0, 0),
	)
	// Before the change the writer's run stayed open until the task landed and
	// its window covered both calls.
	setRunTimes(t, repo, workerRun, at(-time.Hour), at(-time.Minute))

	var before bytes.Buffer
	if err := a.Show(repo, id, &before); err != nil {
		t.Fatalf("Show before: %v", err)
	}
	if !strings.Contains(before.String(), "Tokens total: in 30 / out 0 (cached 0)") {
		t.Fatalf("total before the fix run is not 30:\n%s", before.String())
	}

	// After the change: the writer's run ended with its report, and the fix
	// round is a run of its own on the same pane and model.
	setRunTimes(t, repo, workerRun, at(-time.Hour), at(-40*time.Minute))
	l = openLedger(t, repo)
	fixRun, err := l.StartRun(id, "code-writer", "pi", "zai/glm-5.3-flash", "p1", "")
	if err != nil {
		t.Fatalf("StartRun: %v", err)
	}
	if err := l.EndRun(fixRun, "done", ""); err != nil {
		t.Fatalf("EndRun: %v", err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	setRunTimes(t, repo, fixRun, at(-40*time.Minute), at(-time.Minute))

	var after bytes.Buffer
	if err := a.Show(repo, id, &after); err != nil {
		t.Fatalf("Show after: %v", err)
	}
	if got, want := tokenLineCount(after.String()), 2; got != want {
		t.Fatalf("run lines after the fix = %d, want %d (the extra fix run is listed):\n%s", got, want, after.String())
	}
	if !strings.Contains(after.String(), "Tokens total: in 30 / out 0 (cached 0)") {
		t.Fatalf("the fix run changed the task total:\n%s", after.String())
	}
	// Each call is counted once, in the run whose window holds it.
	lines := strings.Split(after.String(), "\n")
	var got []string
	for i, line := range lines {
		if strings.HasPrefix(line, "  tokens: ") {
			got = append(got, line)
		}
		_ = i
	}
	if len(got) != 2 || got[0] != "  tokens: in 15 / out 0 (cached 0)" || got[1] != "  tokens: in 15 / out 0 (cached 0)" {
		t.Fatalf("run token lines = %q, want 15 for each run (the boundary call counted once):\n%s", got, after.String())
	}
	if n := strings.Count(after.String(), "- code-writer pi / zai/glm-5.3-flash:"); n != 2 {
		t.Fatalf("code-writer run lines = %d, want the writer and the fix run:\n%s", n, after.String())
	}
}

// tokenLineCount counts the token lines of a Show output, one per run.
func tokenLineCount(out string) int {
	n := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "  tokens: ") {
			n++
		}
	}
	return n
}
