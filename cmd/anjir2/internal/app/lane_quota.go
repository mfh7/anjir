package app

import (
	"context"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// laneQuota returns the quota read the flow uses to clear a stored provider
// block, or nil when no reader is configured: a stored block then holds for
// its TTL. Only a readable lane clears a block; an empty, unreadable or
// unchecked lane and a stale rollout reading leave it in place. A fresh reader
// has an empty memo, but its built-in Claude read can still reuse a shared
// answer older than the block, which counts as readable. A task whose reviewer
// home cannot be read clears none either.
func (a *App) laneQuota(l *ledger.Ledger, p config.Project) func(context.Context, string, flow.Lane) (int, bool) {
	if a.quotaReader(p) == nil {
		return nil
	}
	return func(ctx context.Context, id string, lane flow.Lane) (int, bool) {
		r, err := a.roundReader(l, p, id)
		if err != nil {
			return 0, false
		}
		verdict, reading, _ := quota.Judge(ctx, r, lane)
		if verdict != quota.Readable || reading.Stale {
			return 0, false
		}
		return reading.Percent, true
	}
}

// laneReturn is laneQuota for a lane a review round may go back to: a lane
// under its ask line stays left, so a return never asks a question.
func (a *App) laneReturn(l *ledger.Ledger, p config.Project) func(context.Context, string, flow.Lane) (int, bool) {
	read := a.laneQuota(l, p)
	if read == nil {
		return nil
	}
	return func(ctx context.Context, id string, lane flow.Lane) (int, bool) {
		percent, ok := read(ctx, id, lane)
		return percent, ok && percent >= a.askLine(p, lane.Model)
	}
}
