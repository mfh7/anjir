package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/scratch"
)

// sweepRuleSize is the dry-run rule of the size pass.
const sweepRuleSize = "size"

const sizeMinAge = time.Hour

// sizeCandidate is a stopped task's T-n folder with its size, entry time and
// task number.
type sizeCandidate struct {
	id    string
	size  uint64
	entry time.Time
	num   int64
	ok    bool
}

// sweepSize runs one pass over the temporary folders of every ledger task:
// over max_scratch_gb it takes stopped tasks' T-n folders oldest first until
// the total is at or below the limit. No size or removal is kept between ticks.
func (s *scratchSweeper) sweepSize(ctx context.Context, now time.Time) error {
	if err := scratch.CheckRoot(s.repo); err != nil {
		return err
	}
	tasks, err := s.l.Tasks()
	if err != nil {
		return fmt.Errorf("list tasks: %w", err)
	}
	var total uint64
	var errs []error
	var candidates []sizeCandidate
	for _, t := range tasks {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			return errors.Join(errs...)
		}
		dir := scratch.Dir(s.repo, t.ID)
		review := scratch.RoundDir(s.repo, t.ID)
		var dirSize uint64
		var dirNewest time.Time
		var dirErr error
		dirPresent := scratchExists(dir)
		reviewPresent := scratchExists(review)
		if dirPresent {
			dirSize, dirNewest, dirErr = measureScratch(dir)
			total += dirSize
			if dirErr != nil {
				errs = append(errs, dirErr)
			}
		}
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			return errors.Join(errs...)
		}
		if reviewPresent {
			rSize, _, rErr := measureScratch(review)
			total += rSize
			if rErr != nil {
				errs = append(errs, rErr)
			}
		}
		if t.Status != "stopped" || !dirPresent || reviewPresent || dirErr != nil {
			continue
		}
		entry := dirNewest
		if t.FinishedAt.Valid {
			if finished, err := time.Parse(time.RFC3339, t.FinishedAt.String); err == nil && finished.After(entry) {
				entry = finished
			}
		}
		num, ok := scratchTaskNumber(t.ID)
		candidates = append(candidates, sizeCandidate{id: t.ID, size: dirSize, entry: entry, num: num, ok: ok})
	}
	if err := ctx.Err(); err != nil {
		errs = append(errs, err)
		return errors.Join(errs...)
	}
	limit := uint64(s.maxGB) << 30
	if total <= limit {
		return errors.Join(errs...)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if !candidates[i].entry.Equal(candidates[j].entry) {
			return candidates[i].entry.Before(candidates[j].entry)
		}
		if candidates[i].ok && candidates[j].ok && candidates[i].num != candidates[j].num {
			return candidates[i].num < candidates[j].num
		}
		if candidates[i].ok != candidates[j].ok {
			return candidates[i].ok
		}
		return candidates[i].id < candidates[j].id
	})
	for _, c := range candidates {
		if err := ctx.Err(); err != nil {
			errs = append(errs, err)
			return errors.Join(errs...)
		}
		moved, err := s.judgeAge(ctx, c.id, now, s.sizeTake())
		if err != nil {
			errs = append(errs, err)
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			if !errors.Is(err, ctxErr) {
				errs = append(errs, ctxErr)
			}
			return errors.Join(errs...)
		}
		if moved {
			if c.size >= total {
				total = 0
			} else {
				total -= c.size
			}
		}
		if total <= limit {
			break
		}
	}
	if total > limit {
		errs = append(errs, fmt.Errorf("temporary folders hold %s, over max_scratch_gb %d, and no stopped task's folder can be removed", spaceText(total), s.maxGB))
	}
	return errors.Join(errs...)
}

// sizeTake is the rule of max_scratch_gb: a stopped task's T-n folder at least
// an hour old.
func (s *scratchSweeper) sizeTake() sweepTake {
	return sweepTake{
		minAge: sizeMinAge,
		removed: func(id string, size uint64) string {
			return fmt.Sprintf("scratch: removed %s (%s), the repository's temporary folders were over max_scratch_gb %d", id, spaceText(size), s.maxGB)
		},
		would: func(id string, size uint64) string {
			return fmt.Sprintf("scratch: would remove %s (%s), the repository's temporary folders were over max_scratch_gb %d", id, spaceText(size), s.maxGB)
		},
		dryRule: sweepRuleSize,
	}
}

// scratchTaskNumber returns n of a task id "T-n". The bool is false for any
// other form.
func scratchTaskNumber(id string) (int64, bool) {
	if !strings.HasPrefix(id, "T-") {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(id, "T-"), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}
