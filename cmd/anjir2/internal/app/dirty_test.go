package app_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// initHint is the line Init prints on a dirty repository, after the exclude
// file is written.
const initHint = "anjir2: commit or stash these changes before the first run; run needs a clean repository\n"

func TestInitPrintsHintOnDirtyRepo(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, "work.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	if _, err := app.New(app.Opts{Stderr: &stderr}).Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if stderr.String() != initHint {
		t.Fatalf("Init stderr = %q, want %q", stderr.String(), initHint)
	}
}

func TestInitPrintsNothingOnCleanRepo(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	var first bytes.Buffer
	if _, err := app.New(app.Opts{Stderr: &first}).Init(repo, nil); err != nil {
		t.Fatalf("first Init: %v", err)
	}
	if first.Len() != 0 {
		t.Fatalf("Init on a clean repo printed %q", first.String())
	}

	// A second Init on the same clean repository changes nothing and says
	// nothing.
	var stderr bytes.Buffer
	if _, err := app.New(app.Opts{Stderr: &stderr}).Init(repo, nil); err != nil {
		t.Fatalf("second Init: %v", err)
	}
	if stderr.Len() != 0 {
		t.Fatalf("Init on a clean repo printed %q", stderr.String())
	}
}

func TestRunDirtyRepoErrorListsFiles(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	for i := 1; i <= 7; i++ {
		if err := os.WriteFile(filepath.Join(repo, fmt.Sprintf("f%d.txt", i)), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Dirty", Prompt: "work", Harness: "pi"})
	if err == nil {
		t.Fatal("Run on a dirty repo succeeded")
	}
	msg := err.Error()
	for _, want := range []string{"is not clean", "f1.txt", "f5.txt", "and 2 more", "commit or stash these changes", "run needs a clean repository"} {
		if !strings.Contains(msg, want) {
			t.Errorf("error %q lacks %q", msg, want)
		}
	}
	if strings.Contains(msg, "f6.txt") {
		t.Errorf("error %q lists more than the first five files", msg)
	}
	if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, err)
	}
}

func TestRunDirtyRepoExactlyFiveFilesHasNoMore(t *testing.T) {
	isolateSessions(t)
	a, _, repo := readyRepo(t)
	for i := 1; i <= 5; i++ {
		if err := os.WriteFile(filepath.Join(repo, fmt.Sprintf("g%d.txt", i)), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	_, err := a.Run(context.Background(), repo, flow.Request{Title: "Dirty", Prompt: "work", Harness: "pi"})
	if err == nil || strings.Contains(err.Error(), "more") {
		t.Fatalf("Run error = %v, want the five files and no 'more'", err)
	}
}
