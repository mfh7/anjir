package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// gitSHA returns the full sha of HEAD in dir.
func gitSHA(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git rev-parse HEAD: %v", err)
	}
	return strings.TrimSpace(string(out))
}

// TestCmdCloseLanded: the command refuses --landed without a value, with
// --cause and without a reason, and marks a stopped task done on a hand-landed
// commit; both usage texts name the new form.
func TestCmdCloseLanded(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, "landed.txt"), []byte("landed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "landed.txt")
	git(t, repo, "commit", "-m", "T-1: landed by hand")
	full := gitSHA(t, repo)
	short := full[:12]

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.NewTask("hand landed", "one-shot", "t/hand")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	t.Chdir(repo)
	ctx := context.Background()

	if err := cmdClose(ctx, []string{id, "why", "--landed"}); err == nil || err.Error() != "--landed needs a value; "+closeUsage {
		t.Fatalf("--landed without a value: error = %v, want the usage", err)
	}
	if err := cmdClose(ctx, []string{id, "--cause", "scope", "--landed", short, "why"}); err == nil || err.Error() != "--landed and --cause do not go together; "+closeUsage {
		t.Fatalf("--landed with --cause: error = %v, want the refusal", err)
	}
	if err := cmdClose(ctx, []string{id, "--landed", short}); err == nil || err.Error() != closeUsage {
		t.Fatalf("--landed without a reason: error = %v, want the usage", err)
	}

	if err := cmdClose(ctx, []string{id, "--landed", short, "landed", "by", "hand"}); err != nil {
		t.Fatalf("cmdClose --landed: %v", err)
	}

	l, err = ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil {
		t.Fatal(err)
	}
	if task.Status != "done" {
		t.Fatalf("status = %q, want done", task.Status)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	want := "landed t/hand into main as " + full + " (by hand): landed by hand"
	var lines []string
	for _, e := range events {
		if e.Kind == "merge" {
			lines = append(lines, e.Line)
		}
	}
	if len(lines) != 1 || lines[0] != want {
		t.Fatalf("merge events = %q, want one %q", lines, want)
	}

	wantUsage := `close T-n --landed <sha> "<reason>"`
	if !strings.Contains(closeUsage, wantUsage) {
		t.Errorf("closeUsage lacks %q:\n%s", wantUsage, closeUsage)
	}
	if !strings.Contains(usage, wantUsage) {
		t.Errorf("usage lacks %q", wantUsage)
	}
}
