package app

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// failoverPick is the flow's FailoverPick: the first entry of the writer seat's
// failover list that may take over from stopped. It asks no question: a lane
// under its ask line is passed over, and one whose quota cannot be read is
// taken with a warning.
func (a *App) failoverPick(l *ledger.Ledger, p config.Project) func(context.Context, flow.Request, flow.Lane) (flow.Failover, error) {
	return func(ctx context.Context, r flow.Request, stopped flow.Lane) (flow.Failover, error) {
		name := r.Seat
		if name == "" {
			name = p.Role(config.RoleWriter)
		}
		seat, _ := p.Seat(name)
		if len(seat.Failover) == 0 {
			return flow.Failover{}, nil
		}
		home, err := writerClaudeHome(l, p, name)
		if err != nil {
			return flow.Failover{}, err
		}
		reader := a.freshReader(p, home)
		var passed []string
		for _, e := range seat.Failover {
			lane := flow.Lane{Harness: e.Harness, Model: e.Model, Effort: e.Effort}
			reason := failoverRefusal(p, r, stopped, lane)
			if reason == "" {
				reason = a.harnessMissing(lane.Harness)
			}
			if reason == "" {
				reason = a.failoverQuota(ctx, p, reader, lane)
			}
			if reason == "" {
				return flow.Failover{Lane: lane, ClaudeHome: home, Passed: passed}, nil
			}
			passed = append(passed, laneName(lane)+" passed over: "+reason)
		}
		return flow.Failover{Passed: passed}, nil
	}
}

// failoverRefusal refuses a lane by the task and the project, whatever its quota.
// The author and every reviewer of a task stay on different models.
func failoverRefusal(p config.Project, r flow.Request, stopped, lane flow.Lane) string {
	if lane.Harness == stopped.Harness && lane.Model == stopped.Model {
		return "the lane that stopped"
	}
	for _, rev := range slices.Concat([]flow.Lane{r.Reviewer}, r.ReviewerAlts, r.ReviewerBefore) {
		if rev != (flow.Lane{}) && lanekeys.SameModel(lane, rev) {
			return "the model of reviewer " + laneName(rev)
		}
	}
	if window, off := p.ModelOff(lane.Model, time.Now()); off {
		return "not during " + window
	}
	return ""
}

// failoverQuota is why lane's quota refuses it, or "".
func (a *App) failoverQuota(ctx context.Context, p config.Project, reader quota.Reader, lane flow.Lane) string {
	verdict, reading, err := quota.Judge(ctx, reader, config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort})
	switch verdict {
	case quota.Unreadable:
		if !a.warnedUnreadable[laneName(lane)] {
			fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", laneName(lane), err)
		}
		a.markUnreadable(lane)
	case quota.Empty:
		return errQuotaEmpty.Error()
	case quota.Refused:
		return quota.RefusedText(quota.RefusedStatus(err))
	case quota.Readable:
		if line := a.askLine(p, lane.Model); reading.Percent < line {
			return fmt.Sprintf("%d percent left, under its ask line %d", reading.Percent, line)
		}
	}
	return ""
}
