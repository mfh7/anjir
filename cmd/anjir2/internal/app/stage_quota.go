package app

import (
	"context"
	"fmt"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// stageQuota is the flow's StageQuota: before each reviewer round it judges
// the round's lane by the continue's rule, read with the run's reviewer seat
// home, the home the round's pane launches with. Nil when no reader is set.
func (a *App) stageQuota(repo string, l *ledger.Ledger, p config.Project) func(context.Context, string, string, flow.Lane) error {
	if a.quotaReader(p) == nil {
		return nil
	}
	return func(ctx context.Context, id, stage string, lane flow.Lane) error {
		stored, err := storedRequest(l, id)
		if err != nil {
			return err
		}
		home, err := reviewerClaudeHome(l, storedReviewerSeat(p, stored))
		if err != nil {
			return err
		}
		r := a.quotaReader(p)
		if d, ok := r.(*defaultQuota); ok {
			// A fresh reader per check: the launch's memo would keep its own
			// reading for every later round.
			r = d.fresh()
		}
		if home != "" {
			if hr, ok := r.(quota.HomeReader); ok {
				r = homeReader{r: hr, home: home}
			}
		}
		judged := config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort}
		verdict, reading, readErr := quota.Judge(ctx, r, judged)
		switch verdict {
		case quota.Unchecked:
			return nil
		case quota.Unreadable:
			if !a.warnedUnreadable[laneName(lane)] {
				fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", laneName(lane), readErr)
			}
			a.markUnreadable(lane)
			return nil
		case quota.Readable:
			line := a.askLine(p, lane.Model)
			if reading.Percent >= line {
				return nil
			}
			cause := fmt.Errorf("the %s round's lane %s has %d percent left, under its ask line %d", stage, laneName(lane), reading.Percent, line)
			ue := &quota.UnderError{Lanes: []quota.Under{{Lane: judged, Reading: reading, Line: line}}}
			return a.askQuotaAs(repo, l, continueQuotaPrefix(id)+" the "+stage+" round:", cause, ue, "continue "+id+" again")
		case quota.Refused:
			return fmt.Errorf("the %s round's lane %s: %s; log in, then continue again", stage, laneName(lane), quota.RefusedText(quota.RefusedStatus(readErr)))
		}
		// The harness command and the quota login are loaded once per process, so a
		// run never sees an account switch made after its start.
		return fmt.Errorf("the %s round's lane %s has %w; continue after its reset; this run keeps the account it started with, and after an account switch only a new anjir2 command uses the new one", stage, laneName(lane), flow.ErrLaneEmpty)
	}
}
