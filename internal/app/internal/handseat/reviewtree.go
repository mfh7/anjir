package handseat

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// ReviewTreeEventPrefix starts the dispatch line that records a review
// worktree made for a done task.
const ReviewTreeEventPrefix = "seat open: review worktree "

// ReviewBranch is the temporary branch of a done task's review worktree.
func ReviewBranch(task string) string {
	return "anjir2-review/" + task
}

// landedSHA returns the 40-hex commit after " as " in a merge event line, or
// the empty string when the line has no such commit.
func landedSHA(line string) string {
	_, after, ok := strings.Cut(line, " as ")
	if !ok {
		return ""
	}
	fields := strings.Fields(after)
	if len(fields) == 0 {
		return ""
	}
	sha := strings.TrimSuffix(fields[0], ";")
	if len(sha) != 40 {
		return ""
	}
	for _, r := range sha {
		if !('0' <= r && r <= '9' || 'a' <= r && r <= 'f' || 'A' <= r && r <= 'F') {
			return ""
		}
	}
	return sha
}

// reviewTreeLine is the dispatch line that records a review worktree.
func reviewTreeLine(dir, sha string) string {
	return fmt.Sprintf("%s%s at %s (base %s^)", ReviewTreeEventPrefix, dir, sha, sha)
}

// addReviewTree records the intent, then adds the review worktree. An add
// error that leaves the directory in place is another open's tree, reused.
func addReviewTree(d Deps, in Input, sha string) error {
	if d.Git == nil {
		return errors.New("seat open: no git reader")
	}
	if err := d.Ledger.AddEvent(in.Task.ID, "dispatch", reviewTreeLine(in.Worktree, sha)); err != nil {
		return fmt.Errorf("seat open: record the review worktree: %w", err)
	}
	if err := d.Git.AddLandWorktree(in.Repo, in.Worktree, ReviewBranch(in.Task.ID), sha); err != nil {
		if info, statErr := os.Stat(in.Worktree); statErr != nil || !info.IsDir() {
			removeReviewTree(d, in, 0)
			return fmt.Errorf("seat open: add the review worktree: %w", err)
		}
	}
	return nil
}

// removeReviewTree removes a review worktree after a failed open, unless
// another run of the task still uses it.
func removeReviewTree(d Deps, in Input, runID int64) {
	if otherRunRunning(d.Ledger, in.Task.ID, runID) {
		warnf(d, "warning: another run of %s still uses the review worktree %s; leaving it\n", in.Task.ID, in.Worktree)
		return
	}
	if err := d.Git.RemoveLandWorktree(in.Repo, in.Worktree, ReviewBranch(in.Task.ID)); err != nil {
		warnf(d, "warning: remove the review worktree %s: %v\n", in.Worktree, err)
	}
}

// otherRunRunning reports whether a run of task is running, other than except.
func otherRunRunning(l *ledger.Ledger, task string, except int64) bool {
	runs, err := l.Runs(task)
	if err != nil {
		return false
	}
	for _, run := range runs {
		if run.Status == "running" && run.ID != except {
			return true
		}
	}
	return false
}
