package app

import (
	"context"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// quotaResetKey is the ledger setting that holds a lane's reset time, the time
// its limiting window is back: "quota.reset.<harness>/<model>", the lane form
// every skip and warning already prints. A model keeps its slashes, so a pi
// lane reads "quota.reset.pi/kenari/deepseek-v4-1-flash"; a lane with no model
// takes the harness alone.
func quotaResetKey(lane config.Lane) string {
	return "quota.reset." + laneName(flow.Lane{Harness: lane.Harness, Model: lane.Model})
}

// resetRecorder wraps a lane reader: a checked read that came back without an
// error and carries a reset time stores that time in the ledger, then the read
// goes back to its caller as it came. A read with no reset time, a failed read
// and an unchecked lane store nothing, so an older value stays; a store that
// fails is dropped, because a display value never refuses a launch.
type resetRecorder struct {
	r quota.Reader
	l *ledger.Ledger
}

func (q resetRecorder) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	reading, checked, err := q.r.Read(ctx, lane)
	if checked && err == nil && reading.HasReset {
		_ = q.l.SetSetting(quotaResetKey(lane), reading.Reset.UTC().Format(time.RFC3339))
	}
	return reading, checked, err
}

// launchReader is the reader a launch's lane reads go through: laneReader,
// wrapped in resetRecorder when there is a ledger to store a reset time in. A
// nil ledger stores nothing, and no reader at all stays nil, so the judge and
// the pick keep their own rule for an unchecked read.
func (a *App) launchReader(l *ledger.Ledger, p config.Project, claudeHome string) quota.Reader {
	r := a.laneReader(p, claudeHome)
	if l == nil || r == nil {
		return r
	}
	return resetRecorder{r: r, l: l}
}
