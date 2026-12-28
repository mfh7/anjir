package app

import (
	"context"
	"errors"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// laneQuotaReader is a quota reader with a fixed answer per "harness/model"
// lane: a percent, or a read that fails. A lane in neither table reads 0
// percent.
type laneQuotaReader struct {
	percent map[string]int
	fail    map[string]bool
}

func (r laneQuotaReader) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	id := lane.Harness + "/" + lane.Model
	if r.fail[id] {
		return quota.Reading{}, true, errors.New("boom")
	}
	return quota.Reading{Percent: r.percent[id]}, true, nil
}

// TestFlowDepsLaneQuotaUsesReader: flowDeps wires the fresh lane read through
// the configured reader. Only a readable lane reports a percent; a 0 percent
// lane and a failed read report no read, and with no reader at all the field is
// nil, so a stored block holds for its TTL.
func TestFlowDepsLaneQuotaUsesReader(t *testing.T) {
	repo := t.TempDir()
	l := mustLedger(t, repo)
	id := storedQuotaTask(t, l, flow.Request{Title: "Lane", Prompt: "work", ReviewerSeat: "code-reviewer"})
	r := laneQuotaReader{
		percent: map[string]int{"alpha/m-a": 40},
		fail:    map[string]bool{"gamma/m-c": true},
	}
	d, err := New(Opts{Quota: r}).flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if d.LaneQuota == nil {
		t.Fatal("LaneQuota is nil; want the injected reader's fresh read")
	}
	cases := []struct {
		lane    flow.Lane
		percent int
		ok      bool
	}{
		{lane: flow.Lane{Harness: "alpha", Model: "m-a"}, percent: 40, ok: true},
		{lane: flow.Lane{Harness: "beta", Model: "m-b"}, percent: 0, ok: false},
		{lane: flow.Lane{Harness: "gamma", Model: "m-c"}, percent: 0, ok: false},
	}
	ctx := context.Background()
	for _, c := range cases {
		percent, ok := d.LaneQuota(ctx, id, c.lane)
		if percent != c.percent || ok != c.ok {
			t.Errorf("LaneQuota(%s) = %d, %v; want %d, %v",
				c.lane.Harness+"/"+c.lane.Model, percent, ok, c.percent, c.ok)
		}
	}

	none, err := New(Opts{}).flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps with no reader: %v", err)
	}
	if none.LaneQuota != nil {
		t.Fatal("LaneQuota is set with no reader; want nil so a stored block holds")
	}
}
