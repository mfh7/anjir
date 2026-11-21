package app_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// writeApplyProject writes .anjir2/project.toml in apply mode, with a fixed test
// command and a worktrees directory inside the test's temp space.
func writeApplyProject(t *testing.T, repo string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("test_cmd = %q\nworktrees_dir = %q\n\n[land]\nmode = %q\n", "true", filepath.Join(t.TempDir(), "wt"), "apply")
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Run in apply mode lets a dirty checkout through and fails later on, for the
// reason the test names: the dirty refusal is the one check it must not make.
func TestRunApplyModeDoesNotRefuseADirtyRepo(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	writeApplyProject(t, repo)
	if _, err := app.New(app.Opts{}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	a := app.New(app.Opts{})
	if err := a.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	commitAll(t, repo, "config")
	// The user keeps an untracked file in the checkout: apply mode starts on it.
	if err := os.WriteFile(filepath.Join(repo, "notes.txt"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := &fakeHerdr{t: t, repo: repo}
	a = app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr, SkipOverrideGuard: true})

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Apply", Prompt: "work", Harness: "no-such-harness"})
	if err == nil {
		t.Fatal("Run with an unknown harness succeeded")
	}
	for _, refused := range []string{"is not clean", "run needs a clean repository", "notes.txt"} {
		if strings.Contains(err.Error(), refused) {
			t.Fatalf("apply-mode run refused the dirty checkout: %v", err)
		}
	}
	if !strings.Contains(err.Error(), `unknown harness "no-such-harness"`) {
		t.Fatalf("Run failed for another reason than the one this test names: %v", err)
	}
}
