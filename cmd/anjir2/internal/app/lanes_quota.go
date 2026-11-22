package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// errQuotaEmpty marks a lane with no quota left: it cannot run, and a fallback
// lane takes its place.
var errQuotaEmpty = errors.New("0 percent left")

// quotaReader is the reader every lane read goes through: Opts.Quota when it is
// set, else the project's quota_cmd, else the per-user built-in reader, else
// nil when no check is configured.
func (a *App) quotaReader(p config.Project) quota.Reader {
	if a.opts.Quota != nil {
		return a.opts.Quota
	}
	if strings.TrimSpace(p.QuotaCmd) != "" {
		return quota.Checker{Cmd: p.QuotaCmd}
	}
	return a.opts.BuiltinQuota
}

// askBelow is the ask line a pick judges a lane by: the project's quota_ask for
// the lane's model, which is 10 unless [models."<model>"] sets it (D-391,
// D-398).
func (a *App) askBelow(p config.Project) func(model string) int {
	return p.QuotaAsk
}

// givenLane checks a lane that a flag, a ledger setting or the seat file named,
// before the launch. A lane that is readable is kept even under its ask line:
// the ask step is QCHK2b. A read that fails warns and keeps the lane, so a
// broken check never refuses a launch (D-395 a). A lane with no quota left
// falls back to the first candidate that is not the same lane, in roster order
// (D-391 a, D-405 b); with no candidate left the launch is refused. The bool
// reports a fallback lane.
func (a *App) givenLane(ctx context.Context, p config.Project, lane flow.Lane, candidates []config.Lane) (flow.Lane, bool, error) {
	verdict, _, readErr := quota.Judge(ctx, a.quotaReader(p), config.Lane{Harness: lane.Harness, Model: lane.Model, Effort: lane.Effort})
	switch verdict {
	case quota.Unchecked, quota.Readable:
		return lane, false, nil
	case quota.Unreadable:
		fmt.Fprintf(a.stderr(), "warning: %s: quota unreadable, launching anyway: %v\n", laneName(lane), readErr)
		return lane, false, nil
	}
	rest := make([]config.Lane, 0, len(candidates))
	for _, c := range candidates {
		if c.Harness == lane.Harness && c.Model == lane.Model {
			continue
		}
		rest = append(rest, c)
	}
	rest = a.dropOffLanes(p, rest)
	if len(rest) == 0 {
		return lane, false, fmt.Errorf("quota: %s has %w and no roster lane to fall back to", laneName(lane), errQuotaEmpty)
	}
	picked, err := a.pickLane(ctx, p, rest)
	if err != nil {
		return lane, false, err
	}
	fmt.Fprintf(a.stderr(), "quota: %s has %v; falling back in roster order to %s\n", laneName(lane), errQuotaEmpty, laneName(picked))
	return flow.Lane{Harness: picked.Harness, Model: picked.Model, Effort: picked.Effort}, true, nil
}
