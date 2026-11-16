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

// TestShowOpenRunCountsUpToNow pins that a run still open is measured up to
// the present: a call inside its window counts, a call after now does not.
func TestShowOpenRunCountsUpToNow(t *testing.T) {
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
	id, err := l.NewTask("Open", "one-shot", "t/1-open")
	if err != nil {
		t.Fatal(err)
	}
	runID, err := l.StartRun(id, "worker", "pi", "test/model", "p1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "working"); err != nil {
		t.Fatal(err)
	}

	// Start the run two hours back, so a call an hour ago falls inside its
	// window and a call an hour ahead does not.
	ledgerFile := filepath.Join(repo, ".anjir2", "ledger.db")
	raw, err := sql.Open("sqlite", ledgerFile)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now().UTC().Add(-2 * time.Hour).Format(time.RFC3339)
	if _, err := raw.Exec("UPDATE runs SET started_at = ? WHERE id = ?", started, runID); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	dir := piSessionDirFor(home, filepath.Join(wtRoot, id))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	inside := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	ahead := time.Now().UTC().Add(time.Hour).Format(time.RFC3339)
	lines := []string{
		piRecord("in", inside, "model", 40, 4, 0),
		piRecord("ahead", ahead, "model", 9000, 9000, 0),
	}
	if err := os.WriteFile(filepath.Join(dir, "session.jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, id, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	if !strings.Contains(out.String(), "  tokens: in 40 / out 4 (cached 0)") {
		t.Errorf("open run lacks its tokens up to now:\n%s", out.String())
	}
	if strings.Contains(out.String(), "9000") {
		t.Errorf("open run counted a call after now:\n%s", out.String())
	}
}
