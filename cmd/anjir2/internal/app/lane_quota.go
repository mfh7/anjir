package app

import (
	"context"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// laneQuota returns the fresh quota read the flow uses to clear a stored
// provider block, or nil when no reader is configured: a stored block then
// holds for its TTL. Only a readable lane clears a block; an empty, unreadable
// or unchecked lane leaves it in place. Nothing is printed: the round's lane
// event is the record.
func (a *App) laneQuota(p config.Project) func(context.Context, flow.Lane) (int, bool) {
	r := a.quotaReader(p)
	if r == nil {
		return nil
	}
	return func(ctx context.Context, l flow.Lane) (int, bool) {
		verdict, reading, _ := quota.Judge(ctx, r, l)
		if verdict != quota.Readable {
			return 0, false
		}
		return reading.Percent, true
	}
}
