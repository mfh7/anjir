package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// makeHalfEntry writes a half-made .git/worktrees/half entry with an empty
// commondir, as another git process leaves it while creating a worktree. The
// HEAD is read before the directory exists: git can prune an entry whose
// directory has no files yet.
func makeHalfEntry(t *testing.T, r string) string {
	t.Helper()
	head := git(t, r, "rev-parse", "HEAD")
	dir := filepath.Join(r, ".git", "worktrees", "half")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	files := []struct {
		name string
		body string
	}{
		{"locked", "locked\n"},
		{"gitdir", dir + "\n"},
		{"HEAD", head + "\n"},
		{"commondir", ""},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// worktreeLines returns the paths git prints in porcelain worktree list
// output, in order.
func worktreeLines(out string) []string {
	var paths []string
	for line := range strings.SplitSeq(out, "\n") {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, path)
		}
	}
	return paths
}

// TestWorktreesListsMainFirst: Worktrees lists the main worktree first and
// the linked worktree next, from either directory, and outside a repository
// the error is not ErrWorktreeBusy.
func TestWorktreesListsMainFirst(t *testing.T) {
	r := repo(t)
	wt := filepath.Join(t.TempDir(), "linked")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	want := worktreeLines(git(t, r, "worktree", "list", "--porcelain"))
	for _, tc := range []struct {
		name, dir string
	}{
		{"from the main worktree", r},
		{"from the linked worktree", wt},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Worktrees(context.Background(), tc.dir)
			if err != nil {
				t.Fatalf("Worktrees: %v", err)
			}
			if len(got) != len(want) {
				t.Fatalf("Worktrees = %v, want %v", got, want)
			}
			for i := range want {
				if got[i] != want[i] {
					t.Errorf("Worktrees[%d] = %q, want %q", i, got[i], want[i])
				}
			}
			if len(got) < 2 {
				t.Fatalf("Worktrees = %v, want the main and the linked worktree", got)
			}
		})
	}

	t.Run("outside a repository", func(t *testing.T) {
		_, err := Worktrees(context.Background(), t.TempDir())
		if err == nil {
			t.Fatal("Worktrees outside a repository: want error, got nil")
		}
		if errors.Is(err, ErrWorktreeBusy) {
			t.Errorf("Worktrees outside a repository = %v, want an error that is not ErrWorktreeBusy", err)
		}
	})
}

// TestWorktreesWaitsForHalfEntry: a half-made worktree entry is waited out,
// and one that stays gives ErrWorktreeBusy with git's own message.
func TestWorktreesWaitsForHalfEntry(t *testing.T) {
	t.Run("completed entry", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond)
		r := repo(t)
		half := makeHalfEntry(t, r)
		setWorktreeBusyHook(t, func() { completeHalfWorktreeEntry(t, half) })

		paths, err := Worktrees(context.Background(), r)
		if err != nil {
			t.Fatalf("Worktrees: %v", err)
		}
		want, err := filepath.EvalSymlinks(r)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) == 0 {
			t.Fatalf("Worktrees = %v, want the main worktree %s first", paths, r)
		}
		got, err := filepath.EvalSymlinks(paths[0])
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("Worktrees = %v, want the main worktree %s first", paths, r)
		}
	})

	t.Run("entry that stays", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond, time.Millisecond)
		r := repo(t)
		makeHalfEntry(t, r)

		_, err := Worktrees(context.Background(), r)
		if !errors.Is(err, ErrWorktreeBusy) {
			t.Fatalf("Worktrees = %v, want ErrWorktreeBusy", err)
		}
		if !strings.Contains(err.Error(), "commondir") {
			t.Errorf("Worktrees error = %q, want git's commondir message", err)
		}
	})
}

// TestWorktreesStopsWhenContextEnds: a context that ends during a wait returns
// its error at once, and a cancelled context returns context.Canceled without
// another git call.
func TestWorktreesStopsWhenContextEnds(t *testing.T) {
	t.Run("deadline during a wait", func(t *testing.T) {
		shortWorktreeBusyWaits(t, 5*time.Second)
		r := repo(t)
		makeHalfEntry(t, r)
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := Worktrees(ctx, r)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Worktrees = %v, want context.DeadlineExceeded", err)
		}
		if elapsed := time.Since(start); elapsed >= 3*time.Second {
			t.Errorf("Worktrees took %v, want under 3 s", elapsed)
		}
	})

	t.Run("cancelled during a wait", func(t *testing.T) {
		shortWorktreeBusyWaits(t, time.Millisecond, time.Millisecond, time.Millisecond)
		r := repo(t)
		makeHalfEntry(t, r)
		ctx, cancel := context.WithCancel(context.Background())
		hooks := 0
		setWorktreeBusyHook(t, func() {
			hooks++
			cancel()
		})

		_, err := Worktrees(ctx, r)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Worktrees = %v, want context.Canceled", err)
		}
		if hooks != 1 {
			t.Errorf("hooks after the cancel = %d, want 1 (no further git call)", hooks)
		}
	})

	t.Run("cancelled before the call", func(t *testing.T) {
		r := repo(t)
		makeHalfEntry(t, r)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		_, err := Worktrees(ctx, r)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Worktrees = %v, want context.Canceled", err)
		}
	})

	t.Run("deadline during a call", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows cannot start a shell script by name")
		}
		bin := t.TempDir()
		fake := "#!/bin/sh\nsleep 6\necho \"worktree /not-used\"\n"
		if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()

		start := time.Now()
		_, err := Worktrees(ctx, t.TempDir())
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Worktrees = %v, want context.DeadlineExceeded", err)
		}
		if elapsed := time.Since(start); elapsed >= 3*time.Second {
			t.Errorf("Worktrees took %v, want under 3 s", elapsed)
		}
	})
}

// TestWorktreesKeepsTheListOfAFinishedGit: a git that exits 0 while a child
// still holds its stdout keeps its worktree list, without an error.
func TestWorktreesKeepsTheListOfAFinishedGit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot start a shell script by name")
	}
	bin := t.TempDir()
	fake := "#!/bin/sh\necho \"worktree /kept\"\nsleep 4 &\nexit 0\n"
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte(fake), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	paths, err := Worktrees(context.Background(), t.TempDir())
	if err != nil {
		t.Fatalf("Worktrees: %v", err)
	}
	if len(paths) != 1 || paths[0] != "/kept" {
		t.Fatalf("Worktrees = %v, want [/kept]", paths)
	}
	if elapsed := time.Since(start); elapsed >= 3*time.Second {
		t.Errorf("Worktrees took %v, want under 3 s", elapsed)
	}
}
