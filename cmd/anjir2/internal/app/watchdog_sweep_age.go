package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// The dry-run rules the memory of dry-noted tasks is keyed by.
const (
	sweepRuleListed = "listed"
	sweepRuleAge    = "age"
)

// listingDue reports whether the sweeper may list the ledger again: on the
// first tick, or once both queues are empty and the interval has passed.
func (s *scratchSweeper) listingDue(now time.Time) bool {
	if !s.listed {
		return true
	}
	if len(s.queue) > 0 || len(s.ageQueue) > 0 {
		return false
	}
	return now.Sub(s.lastList) >= scratchSweepInterval
}

// step judges one task: from the first queue when it holds one, otherwise from
// the age queue.
func (s *scratchSweeper) step(ctx context.Context, now time.Time) error {
	if len(s.queue) > 0 {
		id := s.queue[0]
		s.queue = s.queue[1:]
		return s.judge(ctx, id, now)
	}
	if len(s.ageQueue) == 0 {
		return nil
	}
	id := s.ageQueue[0]
	s.ageQueue = s.ageQueue[1:]
	_, err := s.judgeAge(ctx, id, now, s.ageTake())
	return err
}

// addListed appends new ids behind the tasks still waiting, without duplicates.
func (s *scratchSweeper) addListed(ids []string) {
	s.queue = appendNew(s.queue, ids)
}

// addAge appends every stopped task with T-n to the age queue when the age
// rule is on.
func (s *scratchSweeper) addAge(tasks []ledger.Task) {
	if s.ageDays <= 0 {
		return
	}
	var ids []string
	for _, t := range tasks {
		if t.Status == "stopped" && scratchExists(scratch.Dir(s.repo, t.ID)) {
			ids = append(ids, t.ID)
		}
	}
	s.ageQueue = appendNew(s.ageQueue, ids)
}

// appendNew appends ids behind queue without duplicates.
func appendNew(queue, ids []string) []string {
	seen := make(map[string]bool, len(queue))
	for _, id := range queue {
		seen[id] = true
	}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		queue = append(queue, id)
	}
	return queue
}

// sweepTake is one rule judgeAge applies to a stopped task: the minimum age,
// the removed and would-remove event lines, and the dry-run key.
type sweepTake struct {
	minAge  time.Duration
	removed func(id string, size uint64) string
	would   func(id string, size uint64) string
	dryRule string
}

// ageTake is the rule of stopped_scratch_days.
func (s *scratchSweeper) ageTake() sweepTake {
	return sweepTake{
		minAge: time.Duration(s.ageDays) * 24 * time.Hour,
		removed: func(id string, size uint64) string {
			return fmt.Sprintf("scratch: removed %s (%s), the task was stopped and its folders were unchanged for %d days or more", id, spaceText(size), s.ageDays)
		},
		would: func(id string, size uint64) string {
			return fmt.Sprintf("scratch: would remove %s (%s), the task was stopped and its folders were unchanged for %d days or more", id, spaceText(size), s.ageDays)
		},
		dryRule: sweepRuleAge,
	}
}

// judgeAge removes the scratch folder of a stopped task once its newest entry
// and its stop time are both at least take.minAge old. It judges only T-n, and
// only when T-n.review is not there. It reports whether it moved the folder,
// or in a dry run would move it, also when that line was already written.
func (s *scratchSweeper) judgeAge(ctx context.Context, id string, now time.Time, take sweepTake) (bool, error) {
	if err := scratch.CheckRoot(s.repo); err != nil {
		return false, err
	}
	dir := scratch.Dir(s.repo, id)
	if !scratchExists(dir) || scratchExists(scratch.RoundDir(s.repo, id)) {
		return false, nil
	}
	size, newest, err := measureScratch(dir)
	if err != nil {
		return false, err
	}
	keepProcess, err := s.checkProcess(ctx, id)
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		errs = append(errs, ctxErr)
		return false, errors.Join(errs...)
	}
	t, err := s.l.Task(id)
	if err != nil {
		errs = append(errs, err)
		return false, errors.Join(errs...)
	}
	if t.Status != "stopped" {
		return false, errors.Join(errs...)
	}
	if !t.FinishedAt.Valid {
		errs = append(errs, fmt.Errorf("task %s has no finished_at", id))
		return false, errors.Join(errs...)
	}
	finished, err := time.Parse(time.RFC3339, t.FinishedAt.String)
	if err != nil {
		errs = append(errs, fmt.Errorf("parse finished_at of %s: %w", id, err))
		return false, errors.Join(errs...)
	}
	runs, err := s.l.Runs(id)
	if err != nil {
		errs = append(errs, err)
		return false, errors.Join(errs...)
	}
	if keepProcess || s.keepPanes || anyRunRunning(runs) {
		return false, errors.Join(errs...)
	}
	start := newest
	if finished.After(start) {
		start = finished
	}
	if now.Sub(start) < take.minAge {
		return false, errors.Join(errs...)
	}
	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
		return false, errors.Join(errs...)
	}
	if s.dryRun {
		if err := s.noteTakeDryRun(id, size, take); err != nil {
			errs = append(errs, err)
		}
		return true, errors.Join(errs...)
	}
	ok, err := scratch.Discard(s.repo, id)
	if err != nil {
		errs = append(errs, err)
		return false, errors.Join(errs...)
	}
	if !ok {
		return false, errors.Join(errs...)
	}
	if err := s.l.AddEvent(id, "watchdog", take.removed(id, size)); err != nil {
		errs = append(errs, err)
	}
	s.startDelete()
	return true, errors.Join(errs...)
}

// noteTakeDryRun writes the one dry-run event of a take rule removal of task id.
func (s *scratchSweeper) noteTakeDryRun(id string, size uint64, take sweepTake) error {
	key := take.dryRule + "\x00" + id
	if s.dryNoted[key] {
		return nil
	}
	line := take.would(id, size)
	if err := s.l.AddEvent(id, "watchdog", line); err != nil {
		return err
	}
	s.dryNoted[key] = true
	return nil
}

// noteDryRun writes the one dry-run event of a task and process, naming every
// folder the sweep would move.
func (s *scratchSweeper) noteDryRun(id, status string, folders []sweepFolder, taken []int) error {
	key := sweepRuleListed + "\x00" + id
	if s.dryNoted[key] {
		return nil
	}
	parts := make([]string, 0, len(taken))
	for _, i := range taken {
		f := folders[i]
		parts = append(parts, fmt.Sprintf("%s (%s)", f.name, spaceText(f.size)))
	}
	line := fmt.Sprintf("scratch: would remove %s, left behind after the task was %s", strings.Join(parts, ", "), status)
	if err := s.l.AddEvent(id, "watchdog", line); err != nil {
		return err
	}
	s.dryNoted[key] = true
	return nil
}
