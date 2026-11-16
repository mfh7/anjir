package app_test

import (
	"database/sql"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestOccupancy(t *testing.T) {
	isolateGitConfig(t)
	dir := initRepo(t)
	writeProject(t, dir, "go test ./...", filepath.Join(dir, "worktrees"))

	// Build a ledger with test data
	dbPath := filepath.Join(dir, ".anjir2", "ledger.db")
	l, err := ledger.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// Create tasks
	task1ID, err := l.NewTask("task 1", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(task1ID, "done"); err != nil {
		t.Fatal(err)
	}

	task2ID, err := l.NewTask("task 2", "reviewed", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(task2ID, "done"); err != nil {
		t.Fatal(err)
	}

	task3ID, err := l.NewTask("task 3", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	// task3 stays "working"

	// Create runs for T-1
	_, err = l.StartRun(task1ID, "code-writer", "pi", "qwen3.5-397b-a17b", "1", "")
	if err != nil {
		t.Fatal(err)
	}
	// End the run
	if err := l.EndRun(1, "done", ""); err != nil {
		t.Fatal(err)
	}

	// Create runs for T-2 (reviewed tier: writer and reviewer)
	_, err = l.StartRun(task2ID, "code-writer", "claude", "claude-sonnet-4-20260514", "2", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(2, "done", ""); err != nil {
		t.Fatal(err)
	}

	_, err = l.StartRun(task2ID, "code-reviewer", "pi", "qwen3.5-397b-a17b", "3", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(3, "done", ""); err != nil {
		t.Fatal(err)
	}

	// Create a run for T-3 (still working)
	_, err = l.StartRun(task3ID, "code-writer", "pi", "qwen3.5-397b-a17b", "4", "")
	if err != nil {
		t.Fatal(err)
	}
	// Don't end this run - it stays "running"

	// Add events for T-2 with a verdict
	if err := l.AddEvent(task2ID, "verdict", "VERDICT: OK"); err != nil {
		t.Fatal(err)
	}

	l.Close()

	// Now test the Occupancy method
	a := app.New(app.Opts{})
	rows, err := a.Occupancy(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) == 0 {
		t.Fatal("expected rows, got none")
	}

	// Check that we have the expected rows
	// Should have: (code-writer, qwen3.5-397b-a17b), (code-writer, claude-sonnet-4-20260514), (code-reviewer, qwen3.5-397b-a17b)
	foundWriterQwen := false
	foundWriterClaude := false
	foundReviewerQwen := false

	for _, row := range rows {
		if row.Seat == "code-writer" && row.Model == "qwen3.5-397b-a17b" {
			foundWriterQwen = true
			if row.Runs != 2 { // T-1 and T-3
				t.Errorf("code-writer qwen: expected 2 runs, got %d", row.Runs)
			}
			if row.Done != 1 { // only T-1 is done
				t.Errorf("code-writer qwen: expected 1 done, got %d", row.Done)
			}
		}
		if row.Seat == "code-writer" && row.Model == "claude-sonnet-4-20260514" {
			foundWriterClaude = true
			if row.Runs != 1 {
				t.Errorf("code-writer claude: expected 1 run, got %d", row.Runs)
			}
		}
		if row.Seat == "code-reviewer" && row.Model == "qwen3.5-397b-a17b" {
			foundReviewerQwen = true
			if row.Runs != 1 {
				t.Errorf("code-reviewer qwen: expected 1 run, got %d", row.Runs)
			}
			if row.Verdicts["ok"] != 1 {
				t.Errorf("code-reviewer qwen: expected 1 ok verdict, got %d", row.Verdicts["ok"])
			}
		}
	}

	if !foundWriterQwen {
		t.Error("expected code-writer qwen3.5-397b-a17b row")
	}
	if !foundWriterClaude {
		t.Error("expected code-writer claude-sonnet-4-20260514 row")
	}
	if !foundReviewerQwen {
		t.Error("expected code-reviewer qwen3.5-397b-a17b row")
	}
}

func TestOccupancyEmpty(t *testing.T) {
	isolateGitConfig(t)
	dir := initRepo(t)
	writeProject(t, dir, "go test ./...", filepath.Join(dir, "worktrees"))

	// Create an empty ledger
	dbPath := filepath.Join(dir, ".anjir2", "ledger.db")
	l, err := ledger.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	l.Close()

	a := app.New(app.Opts{})
	rows, err := a.Occupancy(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(rows) != 0 {
		t.Errorf("expected 0 rows for empty ledger, got %d", len(rows))
	}
}

// sqlNullString is a helper to create sql.NullString values
func sqlNullString(s string) sql.NullString {
	return sql.NullString{String: s, Valid: true}
}
