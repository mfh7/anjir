package main

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestCmdCloseRejectsMissingArguments(t *testing.T) {
	// No arguments
	if err := cmdClose(context.Background(), []string{}); err == nil {
		t.Error("cmdClose with no args should fail")
	} else if !strings.Contains(err.Error(), "usage") {
		t.Errorf("error = %q, want usage message", err)
	}

	// Only task ID, no reason
	if err := cmdClose(context.Background(), []string{"T-1"}); err == nil {
		t.Error("cmdClose with only task ID should fail")
	} else if !strings.Contains(err.Error(), "usage") {
		t.Errorf("error = %q, want usage message", err)
	}
}

func TestCloseArgsSeparatesEmptyCause(t *testing.T) {
	cause, hasCause, rest, err := closeArgs([]string{"T-1", "--cause", "", "why"})
	if err != nil {
		t.Fatalf("closeArgs: %v", err)
	}
	if !hasCause || cause != "" {
		t.Fatalf("cause = %q, hasCause = %v; want a supplied empty cause", cause, hasCause)
	}
	if got := strings.Join(rest, " "); got != "T-1 why" {
		t.Fatalf("rest = %q, want T-1 why", got)
	}
	if _, hasCause, _, err := closeArgs([]string{"T-1", "why"}); err != nil || hasCause {
		t.Fatalf("no --cause: hasCause = %v, err = %v", hasCause, err)
	}
}

// TestCmdCloseParsesCloseT1Reason tests that the close command accepts the
// expected arguments format. The actual close logic is tested in the ledger
// and app layers; this test verifies the command parses arguments correctly.
func TestCmdCloseParsesCloseT1Reason(t *testing.T) {
	// Test that the command requires a repository (fails with repository error,
	// not argument parsing error, when given valid arguments)
	err := cmdClose(context.Background(), []string{"T-1", "test reason"})
	if err == nil {
		t.Error("cmdClose with valid args outside a repo should fail")
	}
	// Should fail with repository error, not usage error
	if err != nil && strings.Contains(err.Error(), "usage") {
		t.Errorf("error = %q, want repository error, not usage", err)
	}
}

// TestCmdClosePreservesQuotesInReason tests that quote characters in the
// reason are preserved (shell removes quoting syntax, not the command).
func TestCmdClosePreservesQuotesInReason(t *testing.T) {
	// Test that the command accepts a reason with quotes
	err := cmdClose(context.Background(), []string{"T-1", `"quoted reason"`})
	if err == nil {
		t.Error("cmdClose with valid args outside a repo should fail")
	}
	// Should fail with repository error, not usage or empty reason error
	if err != nil && (strings.Contains(err.Error(), "usage") || strings.Contains(err.Error(), "empty")) {
		t.Errorf("error = %q, want repository error", err)
	}
}

// TestCmdCloseStoresAndShowsQuoteCharacters tests the full CLI flow: close a
// task with a reason containing literal quotes, verify show output displays
// them, and verify the close event stores them unchanged.
func TestCmdCloseStoresAndShowsQuoteCharacters(t *testing.T) {
	repo := t.TempDir()

	// Initialize a git repository
	if err := exec.Command("git", "init", repo).Run(); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", repo, "config", "user.email", "test@test.com").Run(); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command("git", "-C", repo, "config", "user.name", "Test").Run(); err != nil {
		t.Fatal(err)
	}

	// Create .anjir2 directory and project.toml
	anjirDir := filepath.Join(repo, ".anjir2")
	if err := exec.Command("mkdir", "-p", anjirDir).Run(); err != nil {
		t.Fatal(err)
	}
	projectToml := filepath.Join(anjirDir, "project.toml")
	if err := exec.Command("sh", "-c", "echo 'test_cmd = \"go test ./...\"' > "+projectToml).Run(); err != nil {
		t.Fatal(err)
	}

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}

	// Create a task and stop it so it can be closed
	id, err := l.NewTask("test task", "one-shot", "rig/T-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// Change to the repo directory so repoRoot() finds it
	origDir := t.TempDir()
	t.Chdir(repo)

	// Close the task with a reason containing literal quotes
	reason := `"quoted reason"`
	err = cmdClose(context.Background(), []string{id, reason})
	if err != nil {
		t.Fatalf("cmdClose failed: %v", err)
	}

	// Verify the show command displays the reason with quotes
	var showOut bytes.Buffer
	if err := app.New(app.Opts{}).Show(repo, id, &showOut); err != nil {
		t.Fatalf("app.Show failed: %v", err)
	}
	showOutput := showOut.String()
	if !strings.Contains(showOutput, `Closed: "quoted reason"`) {
		t.Errorf("show output lacks quoted reason:\n%s", showOutput)
	}

	// Verify the close event in the ledger stores the reason unchanged
	l2, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()

	events, err := l2.Events(id)
	if err != nil {
		t.Fatal(err)
	}

	var closeEvent *ledger.Event
	for _, e := range events {
		if e.Kind == "close" {
			closeEvent = &e
			break
		}
	}
	if closeEvent == nil {
		t.Fatal("no close event found")
	}
	if closeEvent.Line != reason {
		t.Errorf("close event line = %q, want %q", closeEvent.Line, reason)
	}

	// Restore original directory
	t.Chdir(origDir)
}
