package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestCmdOccupancyTable(t *testing.T) {
	isolateGitConfig(t)
	dir := initRepo(t)
	writeProject(t, dir, "go test ./...", filepath.Join(dir, "worktrees"))

	// Build a ledger with test data
	dbPath := filepath.Join(dir, ".anjir2", "ledger.db")
	l, err := ledger.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// Create a task
	taskID, err := l.NewTask("task 1", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(taskID, "done"); err != nil {
		t.Fatal(err)
	}

	// Create a run
	_, err = l.StartRun(taskID, "code-writer", "pi", "qwen3.5-397b-a17b", "1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(1, "done", ""); err != nil {
		t.Fatal(err)
	}

	l.Close()

	// Change to the test repo directory
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldDir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err = cmdOccupancy(context.Background(), []string{})
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	// Read output
	outBuf := make([]byte, 1024)
	n, _ := r.Read(outBuf)
	output := string(outBuf[:n])

	if !strings.Contains(output, "SEAT") {
		t.Errorf("expected SEAT header, got: %s", output)
	}
	if !strings.Contains(output, "code-writer") {
		t.Errorf("expected code-writer in output, got: %s", output)
	}
	if !strings.Contains(output, "qwen3.5-397b-a17b") {
		t.Errorf("expected qwen3.5-397b-a17b in output, got: %s", output)
	}
}

func TestCmdOccupancyJSON(t *testing.T) {
	isolateGitConfig(t)
	dir := initRepo(t)
	writeProject(t, dir, "go test ./...", filepath.Join(dir, "worktrees"))

	// Build a ledger with test data
	dbPath := filepath.Join(dir, ".anjir2", "ledger.db")
	l, err := ledger.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// Create a task
	taskID, err := l.NewTask("task 1", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(taskID, "done"); err != nil {
		t.Fatal(err)
	}

	// Create a run
	_, err = l.StartRun(taskID, "code-writer", "pi", "qwen3.5-397b-a17b", "1", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndRun(1, "done", ""); err != nil {
		t.Fatal(err)
	}

	l.Close()

	// Change to the test repo directory
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldDir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err = cmdOccupancy(context.Background(), []string{"--json"})
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	// Read output
	outBuf := make([]byte, 4096)
	n, _ := r.Read(outBuf)
	output := string(outBuf[:n])

	// Parse as JSON to validate
	var rows []interface{}
	if err := json.Unmarshal([]byte(output), &rows); err != nil {
		t.Fatalf("expected valid JSON, got error: %v, output: %s", err, output)
	}

	if len(rows) == 0 {
		t.Errorf("expected non-empty JSON array, got: %s", output)
	}
}

func TestCmdOccupancyEmpty(t *testing.T) {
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

	// Change to the test repo directory
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldDir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Capture output
	oldStdout := os.Stdout
	r, w, _ := os.Pipe()
	os.Stdout = w

	err = cmdOccupancy(context.Background(), []string{})
	w.Close()
	os.Stdout = oldStdout

	if err != nil {
		t.Fatal(err)
	}

	// Read output
	outBuf := make([]byte, 1024)
	n, _ := r.Read(outBuf)
	output := string(outBuf[:n])

	if !strings.Contains(output, "no runs yet") {
		t.Errorf("expected 'no runs yet', got: %s", output)
	}
}

func TestCmdOccupancyBadFlag(t *testing.T) {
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

	// Change to the test repo directory
	oldDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(oldDir)
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}

	// Test with unknown flag
	err = cmdOccupancy(context.Background(), []string{"--unknown"})
	if err == nil {
		t.Fatal("expected error for unknown flag")
	}
	if err.Error() != usageOccupancy {
		t.Errorf("expected usage error, got: %v", err)
	}
}
