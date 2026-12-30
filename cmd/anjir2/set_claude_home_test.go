package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestCmdSetReviewerClaudeHome: the command stores a reviewer seat's Claude
// home and reads it back, and its help names the reviewer key and says which
// seats have one.
func TestCmdSetReviewerClaudeHome(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	// The ledger follows the home, so the test's own home keeps this one out of
	// the user's.
	testenv.Home(t, t.TempDir())
	t.Chdir(repo)
	path := filepath.Join(t.TempDir(), "claude-anjir2")
	if err := cmdSet(t.Context(), []string{"seat.doc-reviewer.claude-home", path}); err != nil {
		t.Fatalf("cmdSet: %v", err)
	}
	out := captureStdout(t, func() {
		if err := cmdGet(t.Context(), []string{"seat.doc-reviewer.claude-home"}); err != nil {
			t.Fatalf("cmdGet: %v", err)
		}
	})
	if strings.TrimSpace(out) != path {
		t.Fatalf("cmdGet printed %q, want %q", out, path)
	}
	for _, want := range []string{"seat.<reviewer seat>.claude-home", "only a seat that writes or reviews"} {
		if !strings.Contains(usage, want) {
			t.Errorf("usage lacks %q:\n%s", want, usage)
		}
	}
}
