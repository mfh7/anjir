package flow

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// quotaFor is a fresh lane read that answers the given percent per
// "harness/model" lane; a lane it does not list, or one listed with 0, is no
// read, so the stored block holds.
func quotaFor(percent map[string]int) func(context.Context, string, Lane) (int, bool) {
	return func(_ context.Context, _ string, l Lane) (int, bool) {
		p := percent[laneID(l)]
		if p <= 0 {
			return 0, false
		}
		return p, true
	}
}

// TestLaneBlockClearedByFreshQuota: a primary inside its block TTL starts when
// a fresh quota read of its lane is readable, and the round says so in one lane
// event instead of the skip line.
func TestLaneBlockClearedByFreshQuota(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	e.deps.LaneQuota = quotaFor(map[string]int{"alpha/m-a": 40})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the cleared lane %v", bl.launched, want)
	}
	want := []string{"lane review alpha/m-a block of " + blockAt(at) + " cleared: quota reads 40 percent left"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the cleared line only %q", got, want)
	}
}

// TestLaneBlockHeldWithoutReading: with no lane read, or a read that is not
// readable (unreadable, unchecked and 0 percent all arrive as false), a stored
// block inside its TTL still skips the lane as before.
func TestLaneBlockHeldWithoutReading(t *testing.T) {
	cases := []struct {
		name string
		q    func(context.Context, string, Lane) (int, bool)
	}{
		{name: "no reader", q: nil},
		{name: "a read that is not readable", q: func(context.Context, string, Lane) (int, bool) { return 0, false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			bl := &blockLanes{}
			e := blockEnv(t, bl)
			at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
			e.deps.LaneQuota = c.q

			id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			wantStatus(t, e.led, id, "done")
			if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
				t.Fatalf("launched = %v, want only the next lane %v", bl.launched, want)
			}
			want := []string{
				"lane review alpha/m-a skipped: provider blocked at " + blockAt(at) + " (usage_limit_reached)",
				"lane review alpha/m-a -> beta/m-b: provider blocked (usage_limit_reached)",
			}
			if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
				t.Fatalf("lane events = %q, want %q", got, want)
			}
		})
	}
}

// TestNamedLaneBlockClearedNoInsideLine: a named lane whose block a fresh quota
// read clears writes the cleared line and no "started inside" line, because
// there is no block left to start inside.
func TestNamedLaneBlockClearedNoInsideLine(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	at, _ := seedLaneBlock(t, e, laneA, "usage_limit_reached")
	e.deps.LaneQuota = quotaFor(map[string]int{"alpha/m-a": 40})
	r := blockReq()
	r.ReviewerNamed, r.ReviewerNamedBy = "alpha/m-a", "D-7"

	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the named lane to start %v", bl.launched, want)
	}
	want := []string{"lane review alpha/m-a block of " + blockAt(at) + " cleared: quota reads 40 percent left"}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want the cleared line and no started-inside line %q", got, want)
	}
}

// TestLaneBlockClearedAltInCapPick: an alternative whose block a fresh quota
// read clears weighs as a free lane in the cap pick, and the round still writes
// one cleared line for it, not two.
func TestLaneBlockClearedAltInCapPick(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	e.project.Models = map[string]config.ModelOverride{"m-a": {MaxChangedLines: 100}}
	e.git.changedLines = 512
	at, _ := seedLaneBlock(t, e, laneB, "usage_limit_reached")
	e.deps.LaneQuota = quotaFor(map[string]int{"beta/m-b": 40})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB, laneC))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"beta/m-b"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the cleared alternative %v", bl.launched, want)
	}
	want := []string{
		"lane review alpha/m-a -> beta/m-b: 512 changed lines over cap 100",
		"lane review beta/m-b block of " + blockAt(at) + " cleared: quota reads 40 percent left",
	}
	if got := eventLines(t, e.led, id, "lane"); !slices.Equal(got, want) {
		t.Fatalf("lane events = %q, want one cleared line %q", got, want)
	}
}

// TestLaneQuotaNotReadOutsideTTL: only a lane whose block is inside its TTL is
// read; a block past the TTL and a lane with no block are never read.
func TestLaneQuotaNotReadOutsideTTL(t *testing.T) {
	bl := &blockLanes{}
	e := blockEnv(t, bl)
	stubLaneBlock(t, laneA, time.Now().Add(-laneBlockTTL-time.Minute))
	var reads []string
	e.deps.LaneQuota = func(_ context.Context, _ string, l Lane) (int, bool) {
		reads = append(reads, laneID(l))
		return 40, true
	}

	id, err := Run(context.Background(), e.deps, e.repo, e.project, blockReq(laneB))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	wantStatus(t, e.led, id, "done")
	if want := []string{"alpha/m-a"}; !slices.Equal(bl.launched, want) {
		t.Fatalf("launched = %v, want the lane past its TTL %v", bl.launched, want)
	}
	if len(reads) != 0 {
		t.Fatalf("quota reads = %v, want none: no lane's block is inside its TTL", reads)
	}
	if got := eventLines(t, e.led, id, "lane"); len(got) != 0 {
		t.Fatalf("lane events = %q, want none", got)
	}
}
