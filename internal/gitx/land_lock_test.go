package gitx

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// shortLandWaits makes the index.lock retries fast and restores the real waits
// when the test ends.
func shortLandWaits(t *testing.T, waits ...time.Duration) {
	t.Helper()
	old := landLockWaits
	landLockWaits = waits
	t.Cleanup(func() { landLockWaits = old })
}

func setLandHook(t *testing.T, fn func(stage string)) {
	t.Helper()
	old := landHook
	landHook = fn
	t.Cleanup(func() { landHook = old })
}

// landRepo returns a repo with a worktree on branch ticket that changes
// file.txt, ready to land.
func landRepo(t *testing.T) (repoDir, worktree string) {
	t.Helper()
	repoDir = repo(t)
	worktree = filepath.Join(t.TempDir(), "wt")
	if err := AddWorktree(repoDir, worktree, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "file.txt"), []byte("changed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, worktree, "add", "file.txt")
	git(t, worktree, "commit", "-m", "change")
	return repoDir, worktree
}

func TestLandRetriesTransientIndexLock(t *testing.T) {
	shortLandWaits(t, 100*time.Millisecond, 200*time.Millisecond, 300*time.Millisecond, 400*time.Millisecond, 500*time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(r, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		time.Sleep(150 * time.Millisecond)
		_ = os.Remove(lock)
		close(done)
	}()
	if err := LandVerified(r, "ticket", "main", "T-1: land", verified); err != nil {
		t.Fatalf("LandVerified: %v", err)
	}
	<-done
	if got := git(t, r, "log", "-1", "--pretty=%s"); got != "T-1: land" {
		t.Fatalf("land commit subject = %q", got)
	}
}

func TestLandIndexLockGivesUpWithoutReset(t *testing.T) {
	shortLandWaits(t, time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	indexBefore, err := os.ReadFile(filepath.Join(r, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(r, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "land: git index.lock held (5 tries)") {
		t.Fatalf("Land error = %v, want the 5-tries index.lock error", err)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: a reset ran", got, headBefore)
	}
	indexAfter, err := os.ReadFile(filepath.Join(r, ".git", "index"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(indexBefore, indexAfter) {
		t.Fatal("the index changed: a reset ran")
	}
}

func TestLandStopsWhenCheckoutChangesDuringRetry(t *testing.T) {
	shortLandWaits(t, time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	lock := filepath.Join(r, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	setLandHook(t, func(stage string) {
		if stage != landAfterWait {
			return
		}
		if err := os.Remove(lock); err != nil {
			t.Fatalf("remove index.lock: %v", err)
		}
		if err := os.WriteFile(filepath.Join(r, "staged.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatalf("write staged.txt: %v", err)
		}
		git(t, r, "add", "staged.txt")
	})
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "land requires a clean repository") {
		t.Fatalf("Land error = %v, want the clean-repository error", err)
	}
	if got := git(t, r, "diff", "--cached", "--name-only"); !strings.Contains(got, "staged.txt") {
		t.Fatalf("staged files = %q, want staged.txt still staged", got)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: a reset ran", got, headBefore)
	}
}

func TestLandConflictStillAborts(t *testing.T) {
	shortLandWaits(t, time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond)
	r, wt := landRepo(t)
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "file.txt")
	git(t, wt, "commit", "-m", "branch change")
	if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "file.txt")
	git(t, r, "commit", "-m", "main change")
	base := git(t, r, "rev-parse", "HEAD")
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "squash merge conflict or failure") {
		t.Fatalf("Land error = %v, want the conflict error", err)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != base {
		t.Fatalf("HEAD = %s, want %s: the abort and reset path did not run", got, base)
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("Clean = %v, %v; want a clean repo after the abort", clean, err)
	}
}

func TestLandVerifiedRefusesMovedBranchDuringRetry(t *testing.T) {
	shortLandWaits(t, time.Millisecond)
	r, wt := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	lock := filepath.Join(r, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	setLandHook(t, func(stage string) {
		if stage != landAfterWait {
			return
		}
		if err := os.Remove(lock); err != nil {
			t.Fatalf("remove index.lock: %v", err)
		}
		if err := os.WriteFile(filepath.Join(wt, "after-verified.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatalf("write after-verified.txt: %v", err)
		}
		git(t, wt, "add", "after-verified.txt")
		git(t, wt, "commit", "-m", "after verified")
	})
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "verified sha") {
		t.Fatalf("LandVerified error = %v, want the verified-sha refusal", err)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: unverified work landed", got, headBefore)
	}
	if clean, err := Clean(r); err != nil || !clean {
		t.Fatalf("Clean = %v, %v; want a clean main checkout", clean, err)
	}
}

func TestLandCommitRetryStopsOnStagedChange(t *testing.T) {
	shortLandWaits(t, time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	lock := filepath.Join(r, ".git", "index.lock")
	locked := false
	setLandHook(t, func(stage string) {
		switch stage {
		case landBeforeCommit:
			if locked {
				return
			}
			locked = true
			if err := os.WriteFile(lock, nil, 0o644); err != nil {
				t.Fatalf("write index.lock: %v", err)
			}
		case landAfterWait:
			if err := os.Remove(lock); err != nil {
				t.Fatalf("remove index.lock: %v", err)
			}
			if err := os.WriteFile(filepath.Join(r, "unrelated.txt"), []byte("x\n"), 0o644); err != nil {
				t.Fatalf("write unrelated.txt: %v", err)
			}
			git(t, r, "add", "unrelated.txt")
		}
	})
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "land requires a clean repository") {
		t.Fatalf("LandVerified error = %v, want the clean-repository error", err)
	}
	if got := git(t, r, "diff", "--cached", "--name-only"); !strings.Contains(got, "unrelated.txt") {
		t.Fatalf("staged files = %q, want unrelated.txt still staged", got)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: a reset ran or the commit landed", got, headBefore)
	}
}

func TestLandUndoesCommitWithForeignChange(t *testing.T) {
	shortLandWaits(t, time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	setLandHook(t, func(stage string) {
		if stage != landBeforeCommit {
			return
		}
		if err := os.WriteFile(filepath.Join(r, "unrelated.txt"), []byte("x\n"), 0o644); err != nil {
			t.Fatalf("write unrelated.txt: %v", err)
		}
		git(t, r, "add", "unrelated.txt")
	})
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "unrelated.txt") {
		t.Fatalf("LandVerified error = %v, want the foreign-change error naming unrelated.txt", err)
	}
	if !strings.Contains(err.Error(), "the commit was undone") {
		t.Fatalf("LandVerified error = %v, want the undone-commit notice", err)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: the foreign commit stayed", got, headBefore)
	}
	staged := git(t, r, "diff", "--cached", "--name-only")
	for _, name := range []string{"unrelated.txt", "file.txt"} {
		if !strings.Contains(staged, name) {
			t.Fatalf("staged files = %q, want %s still staged", staged, name)
		}
	}
	if got := git(t, r, "diff", "--name-only"); got != "" {
		t.Fatalf("unstaged changes = %q, want nothing outside the index", got)
	}
}

func TestLandCommitRetryStopsOnSameFileChange(t *testing.T) {
	shortLandWaits(t, time.Millisecond)
	r, _ := landRepo(t)
	verified, err := Head(r, "ticket")
	if err != nil {
		t.Fatal(err)
	}
	headBefore := git(t, r, "rev-parse", "HEAD")
	lock := filepath.Join(r, ".git", "index.lock")
	locked := false
	setLandHook(t, func(stage string) {
		switch stage {
		case landBeforeCommit:
			if locked {
				return
			}
			locked = true
			if err := os.WriteFile(lock, nil, 0o644); err != nil {
				t.Fatalf("write index.lock: %v", err)
			}
		case landAfterWait:
			if err := os.Remove(lock); err != nil {
				t.Fatalf("remove index.lock: %v", err)
			}
			if err := os.WriteFile(filepath.Join(r, "file.txt"), []byte("UNVERIFIED replacement\n"), 0o644); err != nil {
				t.Fatalf("write file.txt: %v", err)
			}
			git(t, r, "add", "file.txt")
		}
	})
	err = LandVerified(r, "ticket", "main", "T-1: land", verified)
	if err == nil || !strings.Contains(err.Error(), "land requires a clean repository") {
		t.Fatalf("LandVerified error = %v, want the clean-repository error", err)
	}
	if got := git(t, r, "rev-parse", "HEAD"); got != headBefore {
		t.Fatalf("HEAD = %s, want %s: the retry committed the restaged file", got, headBefore)
	}
	if got := git(t, r, "show", ":file.txt"); got != "UNVERIFIED replacement" {
		t.Fatalf("staged file.txt = %q, want the restaged content left in place", got)
	}
}

func TestMergeConflictOnlyForRealConflicts(t *testing.T) {
	if !mergeConflict(errors.New("CONFLICT (content): Merge conflict in file.txt")) {
		t.Fatal("a CONFLICT line is not read as a conflict")
	}
	if !mergeConflict(errors.New("Automatic merge failed; fix conflicts and then commit the result.")) {
		t.Fatal("an automatic merge failure is not read as a conflict")
	}
	if mergeConflict(errors.New("fatal: bad object 1234")) {
		t.Fatal("a bad object is read as a conflict")
	}
}
