package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// fakeFree replaces freeBytes for one test: the worktrees dir has worktreesFree
// bytes, TMPDIR has tmpFree, and any other path has plenty.
func fakeFree(t *testing.T, worktrees string, worktreesFree, tmpFree uint64) {
	t.Helper()
	old := freeBytes
	freeBytes = func(path string) (uint64, error) {
		switch path {
		case worktrees:
			return worktreesFree, nil
		case os.TempDir():
			return tmpFree, nil
		}
		return 100 * diskGiB, nil
	}
	t.Cleanup(func() { freeBytes = old })
}

const diskGiB = 1 << 30

// diskProject writes .anjir2/project.toml in a fresh folder with the floor and
// the worktrees dir, and returns the folder.
func diskProject(t *testing.T, floor int, worktrees string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	content := fmt.Sprintf("test_cmd = \"true\"\nworktrees_dir = %q\nmin_free_disk_gb = %d\n", worktrees, floor)
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestRunRefusesBelowTheFloorBeforeAnyRecord: a run with the worktrees dir below
// the floor is refused in one line that names both paths and their free space,
// and nothing is recorded: no ledger is created.
func TestRunRefusesBelowTheFloorBeforeAnyRecord(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	wt := filepath.Join(t.TempDir(), "worktrees")
	repo := diskProject(t, 5, wt)
	fakeFree(t, wt, 2*diskGiB, 50*diskGiB)

	_, err := New(Opts{}).Run(context.Background(), repo, flow.Request{Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run below the floor succeeded")
	}
	msg := err.Error()
	if strings.Contains(msg, "\n") {
		t.Fatalf("refusal is more than one line: %q", msg)
	}
	for _, want := range []string{wt, os.TempDir(), "2.0 GiB", "min_free_disk_gb"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("refusal %q does not name %q", msg, want)
		}
	}
	if _, err := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(err) {
		t.Fatalf("a refused run created the ledger (stat: %v)", err)
	}
}

// TestRunGoesPastTheGuardAboveTheFloor: above the floor the guard does not
// refuse; the run goes on to its next check (this folder is not a git repo, so
// the error is about git, not the disk).
func TestRunGoesPastTheGuardAboveTheFloor(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "")
	wt := filepath.Join(t.TempDir(), "worktrees")
	repo := diskProject(t, 5, wt)
	fakeFree(t, wt, 50*diskGiB, 50*diskGiB)

	_, err := New(Opts{}).Run(context.Background(), repo, flow.Request{Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err != nil && strings.Contains(err.Error(), "free disk") {
		t.Fatalf("Run above the floor refused for the disk: %v", err)
	}
}

// TestRefusalNamesTheLargestOwners: the refusal lists the three largest
// folders of the worktrees root with sizes, joined by "; " on the same one
// line even when a folder name holds a newline, and points at anjir2 gc
// (GitHub #45 stage 2).
func TestRefusalNamesTheLargestOwners(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not allow a newline in a folder name")
	}
	root := t.TempDir()
	wt := filepath.Join(root, "worktrees")
	repo := diskProject(t, 5, wt)
	for name, n := range map[string]int{"proj-b": 3 << 20, "proj-a": 2 << 20, "proj-c": 1 << 20, "proj-d": 1024, "proj-\nlf": 4 << 20} {
		if err := os.MkdirAll(filepath.Join(root, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name, "f.bin"), make([]byte, n), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fakeFree(t, wt, 2*diskGiB, 50*diskGiB)

	_, err := New(Opts{}).Run(context.Background(), repo, flow.Request{Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run below the floor succeeded")
	}
	msg := err.Error()
	if strings.Contains(msg, "\n") {
		t.Fatalf("refusal is more than one line: %q", msg)
	}
	for _, want := range []string{"largest under " + root, "4.0 MiB", "3.0 MiB", "2.0 MiB", "; ", "anjir2 gc"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("refusal %q does not name %q", msg, want)
		}
	}
	if strings.Contains(msg, "proj-c") || strings.Contains(msg, "proj-d") {
		t.Fatalf("refusal lists more than three owners: %q", msg)
	}
	if !(strings.Index(msg, "proj- lf") < strings.Index(msg, "proj-b") && strings.Index(msg, "proj-b") < strings.Index(msg, "proj-a")) {
		t.Fatalf("refusal does not order owners by size: %q", msg)
	}
}

// TestCheckFreeDiskRules: zero turns the guard off, an unreadable path never
// refuses, and one low path is enough to refuse.
func TestCheckFreeDiskRules(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "worktrees")
	p := config.Project{WorktreesDir: wt, MinFreeDiskGB: 5}

	fakeFree(t, wt, 0, 0)
	if err := checkFreeDisk(config.Project{WorktreesDir: wt, MinFreeDiskGB: 0}); err != nil {
		t.Fatalf("floor 0 refused: %v", err)
	}
	if err := checkFreeDisk(p); err == nil {
		t.Fatal("both paths below the floor: no refusal")
	}

	fakeFree(t, wt, 50*diskGiB, 2*diskGiB)
	if err := checkFreeDisk(p); err == nil || !strings.Contains(err.Error(), os.TempDir()) {
		t.Fatalf("TMPDIR below the floor: err = %v, want a refusal naming TMPDIR", err)
	}

	old := freeBytes
	freeBytes = func(string) (uint64, error) { return 0, errors.New("unknown platform") }
	t.Cleanup(func() { freeBytes = old })
	if err := checkFreeDisk(p); err != nil {
		t.Fatalf("an unreadable path refused: %v", err)
	}
}
