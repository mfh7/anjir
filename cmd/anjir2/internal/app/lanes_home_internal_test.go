package app

import (
	"bytes"
	"context"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// homeTable is the quotaTable fake with a ReadHome method: it records the lane
// and the Claude home of every read, "-" for a plain Read, and then answers
// like the table.
type homeTable struct {
	*quotaTable
	lanes []string
	homes []string
}

func (h *homeTable) note(lane config.Lane, home string) {
	h.lanes = append(h.lanes, lane.Harness+"/"+lane.Model)
	h.homes = append(h.homes, home)
}

func (h *homeTable) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	h.note(lane, "-")
	return h.quotaTable.Read(ctx, lane)
}

func (h *homeTable) ReadHome(ctx context.Context, lane config.Lane, claudeHome string) (quota.Reading, bool, error) {
	h.note(lane, claudeHome)
	return h.quotaTable.Read(ctx, lane)
}

// TestLaneReaderBindsHome: a reader that can read a home is wrapped for a lane
// with one and passed as is for a lane without, and a reader without the method
// is passed as is either way.
func TestLaneReaderBindsHome(t *testing.T) {
	ctx := context.Background()
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"claude/m1": 60}, nil)}
	a := New(Opts{Quota: fake})
	p := config.Project{}

	if got := a.laneReader(p, ""); got != fake {
		t.Fatalf("laneReader with no home = %v, want the fake itself", got)
	}
	if _, _, err := a.laneReader(p, "/profiles/w").Read(ctx, config.Lane{Harness: "claude", Model: "m1"}); err != nil {
		t.Fatalf("read with a home: %v", err)
	}
	if len(fake.homes) != 1 || fake.homes[0] != "/profiles/w" {
		t.Fatalf("homes = %v, want one read with the home", fake.homes)
	}

	plain := newQuotaTable(map[string]int{"claude/m1": 60}, nil)
	a = New(Opts{Quota: plain})
	if got := a.laneReader(p, "/profiles/w"); got != quota.Reader(plain) {
		t.Fatalf("laneReader over a reader without HomeReader = %v, want the reader itself", got)
	}
}

// TestResolveRequestReadsWriterClaudeHome: the writer's lane and the fallback
// lane it picks are read with the seat's Claude home, and the reviewer lane is
// read with none.
func TestResolveRequestReadsWriterClaudeHome(t *testing.T) {
	e := newSpecResolveEnv(t)
	var stderr bytes.Buffer
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"claude/m1": 0, "claude/m2": 80, "codex/rev": 90}, nil)}
	e.a = New(Opts{Stderr: &stderr, Quota: fake})
	e.p.Roster = []config.Lane{{Harness: "claude", Model: "m2", Effort: "high"}}
	e.req.Harness, e.req.Model, e.req.Effort = "claude", "m1", "high"
	e.req.Tier = flow.TierReviewed
	e.req.TierReason = "set with --tier"
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev", Effort: "low"}
	if err := e.l.SetSetting("seat.code-writer.claude-home", "/profiles/w"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if got.WriterClaudeHome != "/profiles/w" {
		t.Fatalf("WriterClaudeHome = %q, want the seat's home", got.WriterClaudeHome)
	}
	if got.Harness != "claude" || got.Model != "m2" {
		t.Fatalf("writer = %s/%s, want the fallback lane claude/m2", got.Harness, got.Model)
	}
	first := map[string]string{}
	for i, lane := range fake.lanes {
		if lane == "codex/rev" && fake.homes[i] != "-" {
			t.Errorf("read of %s with home %q, want no home for a reviewer lane", lane, fake.homes[i])
		}
		if _, ok := first[lane]; !ok {
			first[lane] = fake.homes[i]
		}
	}
	for _, lane := range []string{"claude/m1", "claude/m2"} {
		if first[lane] != "/profiles/w" {
			t.Errorf("first read of %s = %q, want the writer's home", lane, first[lane])
		}
	}
}
