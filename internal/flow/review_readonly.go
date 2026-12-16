package flow

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/internal/gitx"
)

// changedRest ends the stop text of a worktree that changed during a review
// round: the flow names what changed but cannot say who wrote it.
const changedRest = "; the flow cannot tell the writer from the reviewer, and a review must be read-only"

// readOnlyBase is the state a review round started from, read once and shared
// by the lanes of one reviewLanes round.
type readOnlyBase struct {
	state gitx.WorktreeState
	taken bool
}

// roundStart reads the worktree state its round starts from. The first caller
// of the round reads and stores it; every later lane reuses it, so a lane that
// left the round without a check is never taken as the baseline.
func (d Deps) roundStart(s reviewStep) (gitx.WorktreeState, error) {
	if s.readOnly != nil && s.readOnly.taken {
		return s.readOnly.state, nil
	}
	state, err := d.Git.ReadWorktreeState(s.dir)
	if err != nil {
		return gitx.WorktreeState{}, err
	}
	if s.readOnly != nil {
		s.readOnly.state, s.readOnly.taken = state, true
	}
	return state, nil
}

// checkReadOnly decides whether the reviewer left the worktree as it found it.
// A start that was clean keeps the Clean check; a start that was dirty, as a
// merge task's worktree is, compares the state after the report with the start
// and names only what differs. It answers an empty reason when it passes.
func (d Deps) checkReadOnly(dir string, start gitx.WorktreeState) (reason string, cause error) {
	if !start.Dirty() {
		clean, err := d.Git.Clean(dir)
		if err != nil {
			return fmt.Sprintf("check the worktree after the review: %v", err), outside(err)
		}
		if !clean {
			err := errors.New(d.changedAfterReport(dir))
			return err.Error(), err
		}
		return "", nil
	}
	end, err := d.Git.ReadWorktreeState(dir)
	if err != nil {
		return fmt.Sprintf("check the worktree after the review: %v", err), outside(err)
	}
	if files := changedPaths(start, end); len(files) > 0 {
		err := errors.New(changedReason(files))
		return err.Error(), err
	}
	return "", nil
}

// changedPaths lists the paths that differ between two states: a path only one
// side lists, or one whose status columns, old path or disk mark differ. A path
// git listed twice is one key and so is named once. MERGE_HEAD is a pseudo-path
// and always comes last.
func changedPaths(a, b gitx.WorktreeState) []string {
	var files []string
	for path, state := range a.Paths {
		if other, ok := b.Paths[path]; !ok || other != state {
			files = append(files, path)
		}
	}
	for path := range b.Paths {
		if _, ok := a.Paths[path]; !ok {
			files = append(files, path)
		}
	}
	slices.Sort(files)
	if a.HasMergeHead != b.HasMergeHead || a.MergeHead != b.MergeHead {
		files = append(files, "MERGE_HEAD")
	}
	return files
}

// changedReason is the stop reason of a review round whose dirty worktree
// changed: it names the paths, up to checkoutNamedFiles of them, and not who
// wrote them.
func changedReason(files []string) string {
	if len(files) == 0 {
		return "the worktree changed after the report (no path listed)" + changedRest
	}
	named := files
	more := ""
	if len(named) > checkoutNamedFiles {
		more = fmt.Sprintf(", and %d more", len(named)-checkoutNamedFiles)
		named = named[:checkoutNamedFiles]
	}
	return "the worktree changed after the report (" + strings.Join(named, ", ") + more + ")" + changedRest
}

// noteKind is the event kind of the round's VERDICT line: its own kind, or
// "verdict" when it names none.
func (r reviewRound) noteKind() string {
	if r.verdictKind == "" {
		return "verdict"
	}
	return r.verdictKind
}

// keepBriefBlock records a blocking brief verdict on the read-only stop of a
// brief round, so --brief-fixed can answer the task. An OK verdict is not
// recorded because the round must run again, and every other round records
// nothing there.
func keepBriefBlock(s reviewStep, round reviewRound, v verdict) error {
	if round.stage != "brief" || v.ok {
		return nil
	}
	return s.note(round.noteKind(), round.verdictPrefix+v.line)
}
