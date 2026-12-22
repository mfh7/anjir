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

// writeMergeHead writes content to repo's MERGE_HEAD, the file a merge leaves
// in the git directory, and returns its path.
func writeMergeHead(t *testing.T, repo, content string) string {
	t.Helper()
	path := filepath.Join(repo, ".git", "MERGE_HEAD")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRunMergeHeadBeforeDirty: a merge request on a checkout that is merging
// and cannot be adopted (an entry run cannot carry, another sha, a MERGE_HEAD
// of several lines) is refused before the dirty list, and MERGE_HEAD stays for
// the user to abort. A request without MergeSHA keeps the old dirty line, byte
// for byte, and a caller's AdoptMerge never skips the dirty check.
func TestRunMergeHeadBeforeDirty(t *testing.T) {
	mergeReq := func(sha string) flow.Request {
		return flow.Request{Title: "Dirty", Prompt: "work", Harness: "pi", MergeSHA: sha}
	}

	t.Run("dirty mid-merge", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "f1.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		sha := git(t, repo, "rev-parse", "HEAD")
		content := sha + "\n"
		path := writeMergeHead(t, repo, content)

		_, err := a.Run(context.Background(), repo, mergeReq(sha))
		if err == nil {
			t.Fatal("Run on a mid-merge checkout succeeded")
		}
		for _, want := range []string{"?? f1.txt", "stage or revert", "anjir2 run --merge " + sha} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q lacks %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "is not clean") {
			t.Errorf("error %q is the dirty line, want the adopt refusal", err)
		}
		if got, readErr := os.ReadFile(path); readErr != nil || string(got) != content {
			t.Errorf("MERGE_HEAD = %q, %v; want %q in place", got, readErr, content)
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})

	t.Run("multi-line MERGE_HEAD", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		sha := git(t, repo, "rev-parse", "HEAD")
		content := sha + "\n" + sha + "\n"
		path := writeMergeHead(t, repo, content)
		_, err := a.Run(context.Background(), repo, mergeReq(sha))
		if err == nil {
			t.Fatal("Run on an octopus-shaped MERGE_HEAD succeeded")
		}
		for _, want := range []string{"cannot adopt", "git merge --abort"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q lacks %q", err, want)
			}
		}
		if got, readErr := os.ReadFile(path); readErr != nil || string(got) != content {
			t.Errorf("MERGE_HEAD = %q, %v; want %q in place", got, readErr, content)
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})

	t.Run("mid-merge on another sha", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "f1.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		head := git(t, repo, "rev-parse", "HEAD")
		other := git(t, repo, "rev-parse", "HEAD~1")
		content := other + "\n"
		path := writeMergeHead(t, repo, content)

		_, err := a.Run(context.Background(), repo, mergeReq(head))
		if err == nil {
			t.Fatal("Run on a checkout mid-merge on another sha succeeded")
		}
		for _, want := range []string{"is mid-merge on " + other, "not on the --merge commit " + head, "--merge MERGE_HEAD"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q lacks %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "is not clean") {
			t.Errorf("error %q is the dirty line, want the mismatch refusal", err)
		}
		if got, readErr := os.ReadFile(path); readErr != nil || string(got) != content {
			t.Errorf("MERGE_HEAD = %q, %v; want %q in place", got, readErr, content)
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})

	t.Run("caller adopt flag", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "f1.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		head := git(t, repo, "rev-parse", "HEAD")
		for _, sha := range []string{"", head} {
			req := mergeReq(sha)
			req.AdoptMerge = true
			_, err := a.Run(context.Background(), repo, req)
			if err == nil || !strings.Contains(err.Error(), "is not clean") {
				t.Fatalf("Run with AdoptMerge and MergeSHA %q = %v, want the dirty refusal", sha, err)
			}
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})

	t.Run("read error", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		sha := git(t, repo, "rev-parse", "HEAD")
		path := filepath.Join(repo, ".git", "MERGE_HEAD")
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
		_, err := a.Run(context.Background(), repo, mergeReq(sha))
		if err == nil || !strings.Contains(err.Error(), "read MERGE_HEAD") {
			t.Fatalf("Run error = %v, want the MERGE_HEAD read error", err)
		}
		if info, statErr := os.Stat(path); statErr != nil || !info.IsDir() {
			t.Errorf("MERGE_HEAD = %v, %v; want the directory in place", info, statErr)
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})

	t.Run("no merge request", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		if err := os.WriteFile(filepath.Join(repo, "f1.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, first := a.Run(context.Background(), repo, flow.Request{Title: "Dirty", Prompt: "work", Harness: "pi"})
		if first == nil {
			t.Fatal("Run on a dirty repo succeeded")
		}
		writeMergeHead(t, repo, git(t, repo, "rev-parse", "HEAD")+"\n")
		_, second := a.Run(context.Background(), repo, flow.Request{Title: "Dirty", Prompt: "work", Harness: "pi"})
		if second == nil {
			t.Fatal("Run on a dirty repo with MERGE_HEAD succeeded")
		}
		if first.Error() != second.Error() {
			t.Errorf("dirty line changed from %q to %q; want the same bytes", first, second)
		}
		if !strings.Contains(first.Error(), "is not clean") {
			t.Errorf("error %q is not the dirty line", first)
		}
	})

	t.Run("apply mode", func(t *testing.T) {
		isolateSessions(t)
		a, _, repo := readyRepo(t)
		p := filepath.Join(repo, ".anjir2", "project.toml")
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, append(data, []byte("\n[land]\nmode = \"apply\"\n")...), 0o644); err != nil {
			t.Fatal(err)
		}
		commitAll(t, repo, "apply mode")
		sha := git(t, repo, "rev-parse", "HEAD")

		_, err = a.Run(context.Background(), repo, mergeReq(sha))
		if err == nil {
			t.Fatal("Run of a merge in apply mode succeeded")
		}
		if want := "run: merge cannot run in apply mode, which commits nothing in the worktree"; err.Error() != want {
			t.Fatalf("error = %q, want %q before any lane question", err, want)
		}
		if tasks, listErr := a.List(repo); listErr != nil || len(tasks) != 0 {
			t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, listErr)
		}
	})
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

// TestRunRefusesOffBaseBranch: a squash-mode run whose main checkout is not on
// base_branch is refused before a task is recorded; a run on that branch, a
// held run and an apply-mode run pass the check and stop at a later one.
func TestRunRefusesOffBaseBranch(t *testing.T) {
	for _, tc := range []struct {
		name, base, land        string
		hold, refused, detached bool
	}{
		{name: "other branch", base: "stage-a", refused: true},
		{name: "detached HEAD", base: "stage-a", refused: true, detached: true},
		{name: "same branch", base: "stage-b"},
		{name: "held run", base: "stage-a", hold: true},
		{name: "apply mode", base: "stage-a", land: "\n[land]\nmode = \"apply\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateSessions(t)
			a, _, repo := readyRepo(t)
			path := filepath.Join(repo, ".anjir2", "project.toml")
			old, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			text := "base_branch = \"" + tc.base + "\"\n" + strings.ReplaceAll(string(old), "base_branch = \"\"\n", "") + tc.land
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, repo, "checkout", "-q", "-b", "stage-b")
			on := `on "stage-b"`
			if tc.detached {
				git(t, repo, "checkout", "-q", "--detach")
				on = "on no branch ("
			}

			// A size decision that does not exist stops every other case right
			// after the check, so no flow starts.
			b := app.New(app.Opts{SkipOverrideGuard: true, SizeOK: "D-99"})
			_, err = b.Run(context.Background(), repo, flow.Request{Title: "Stage work", Prompt: "work", Harness: "pi", Hold: tc.hold})
			const fix = "; switch the checkout or change base_branch in .anjir2/project.toml before the run"
			if tc.refused {
				want := `run: a task lands on base_branch "stage-a", but the main checkout is ` + on
				if err == nil || !strings.HasPrefix(err.Error(), want) || !strings.HasSuffix(err.Error(), fix) {
					t.Fatalf("Run = %v, want %q ... %q", err, want, fix)
				}
			} else if err == nil || !strings.Contains(err.Error(), "D-99") {
				t.Fatalf("Run = %v, want the later size refusal", err)
			}
			if tasks, err := a.List(repo); err != nil || len(tasks) != 0 {
				t.Fatalf("tasks after a refused run = %+v, %v; want none", tasks, err)
			}
		})
	}
}
