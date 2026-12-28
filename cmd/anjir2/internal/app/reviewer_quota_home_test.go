package app

import (
	"context"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// homesOf lists the Claude home of every read of lane, "-" for a plain read.
func homesOf(f *homeTable, lane string) []string {
	var out []string
	for i, got := range f.lanes {
		if got == lane {
			out = append(out, f.homes[i])
		}
	}
	return out
}

// storedQuotaTask stores r as the request of a new one-shot task.
func storedQuotaTask(t *testing.T, l *ledger.Ledger, r flow.Request) string {
	t.Helper()
	id, err := l.NewTask("Continue", flow.TierOneShot, "t/continue")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(r)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	if err := l.SetTaskRequest(id, string(encoded), ""); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	return id
}

// TestReviewerLaneQuotaReadsSeatHome: the reviewer lane of a resolved run is
// read with its seat's Claude home.
func TestReviewerLaneQuotaReadsSeatHome(t *testing.T) {
	e := newSpecResolveEnv(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"pi/m1": 80, "codex/rev": 80}, nil)}
	e.a = New(Opts{Stderr: io.Discard, Quota: fake})
	e.req.Tier = flow.TierReviewed
	e.req.TierReason = "set with --tier"
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev", Effort: "low"}
	if err := e.l.SetSetting("seat.code-reviewer.claude-home", "/profiles/r"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	if _, err := e.resolve(t); err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	if got := homesOf(fake, "codex/rev"); len(got) == 0 || got[0] != "/profiles/r" {
		t.Fatalf("reads of codex/rev = %v, want the reviewer seat's home", got)
	}
}

// TestBriefLaneQuotaReadsSeatHome: the brief-reviewer seat's lane is read with
// the run's reviewer seat's Claude home.
func TestBriefLaneQuotaReadsSeatHome(t *testing.T) {
	e := newBriefLaneEnv(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"claude/m1": 80}, nil)}
	e.a = New(Opts{Stderr: io.Discard, Quota: fake})
	e.p.Seats = map[string]config.SeatOverride{"brief-reviewer": {Harness: "claude", Model: "m1"}}
	if err := e.l.SetSetting("seat.code-reviewer.claude-home", "/profiles/r"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	req := flow.Request{Title: "One", Prompt: "work", Harness: "pi", Model: "m2"}

	if _, err := e.a.briefLane(context.Background(), e.l, e.p, req); err != nil {
		t.Fatalf("briefLane: %v", err)
	}
	got := homesOf(fake, "claude/m1")
	if len(got) == 0 {
		t.Fatal("briefLane read the brief lane without a home")
	}
	for _, home := range got {
		if home != "/profiles/r" {
			t.Fatalf("reads of claude/m1 = %v, want every read with the reviewer seat's home", got)
		}
	}
}

// TestReviewerAltsQuotaReadsSeatHome: the reviewer alternatives, the seat's own
// lane and the roster lanes, are judged with the reviewer seat's Claude home.
func TestReviewerAltsQuotaReadsSeatHome(t *testing.T) {
	e := newSpecResolveEnv(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"claude/seat0": 80, "codex/m3": 80}, nil)}
	e.a = New(Opts{Stderr: io.Discard, Quota: fake})
	e.p.Seats = map[string]config.SeatOverride{"code-reviewer": {Harness: "claude", Model: "seat0"}}
	e.p.Roster = []config.Lane{{Harness: "codex", Model: "m3", Effort: "high"}}
	if err := e.l.SetSetting("seat.code-reviewer.claude-home", "/profiles/r"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}

	worker := flow.Lane{Harness: "pi", Model: "w1"}
	if _, err := e.a.reviewerAlts(context.Background(), e.l, e.p, worker, flow.Lane{Harness: "pi", Model: "rev"}, "code-reviewer"); err != nil {
		t.Fatalf("reviewerAlts: %v", err)
	}
	for _, lane := range []string{"claude/seat0", "codex/m3"} {
		got := homesOf(fake, lane)
		if len(got) == 0 || got[0] != "/profiles/r" {
			t.Fatalf("reads of %s = %v, want the reviewer seat's home", lane, got)
		}
	}
}

// TestContinueQuotaReadsStageSeatHome: a writer stage reads the stored writer
// home the pane launches with, not the setting of today, and a reviewer stage
// reads the reviewer seat's setting. An empty stored writer home reads with no
// home at all.
func TestContinueQuotaReadsStageSeatHome(t *testing.T) {
	l := boardTestLedger(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"pi/w": 80, "codex/rev": 80}, nil)}
	a := New(Opts{Stderr: io.Discard, Quota: fake})
	p := config.Project{}
	for key, value := range map[string]string{
		"seat.code-writer.claude-home":   "/profiles/w-new",
		"seat.code-reviewer.claude-home": "/profiles/r",
	} {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatalf("SetSetting %s: %v", key, err)
		}
	}
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Continue", Prompt: "work", Harness: "pi", Model: "w",
		Tier: flow.TierOneShot, Seat: "code-writer", ReviewerSeat: "code-reviewer",
		WriterClaudeHome: "/profiles/w-stored",
	})
	check := a.continueQuota("", l, p, id)
	ctx := context.Background()
	writerLane := flow.Lane{Harness: "pi", Model: "w"}

	if err := check(ctx, writerLane, flow.NextGate); err != nil {
		t.Fatalf("NextGate: %v", err)
	}
	if got := homesOf(fake, "pi/w"); len(got) != 1 || got[0] != "/profiles/w-stored" {
		t.Fatalf("NextGate reads of pi/w = %v, want the stored writer home", got)
	}
	for i, home := range fake.homes {
		if home == "/profiles/w-new" {
			t.Fatalf("the read of %s used the writer setting, not the stored home", fake.lanes[i])
		}
	}
	if err := check(ctx, flow.Lane{Harness: "codex", Model: "rev"}, flow.NextReview); err != nil {
		t.Fatalf("NextReview: %v", err)
	}
	if got := homesOf(fake, "codex/rev"); len(got) != 1 || got[0] != "/profiles/r" {
		t.Fatalf("NextReview reads of codex/rev = %v, want the reviewer seat's home", got)
	}

	// A stored request from before the home was recorded launches with none.
	id = storedQuotaTask(t, l, flow.Request{
		Title: "Continue", Prompt: "work", Harness: "pi", Model: "w",
		Tier: flow.TierOneShot, Seat: "code-writer", ReviewerSeat: "code-reviewer",
	})
	fake.lanes, fake.homes = nil, nil
	if err := a.continueQuota("", l, p, id)(ctx, writerLane, flow.NextGate); err != nil {
		t.Fatalf("NextGate with no stored home: %v", err)
	}
	if got := homesOf(fake, "pi/w"); len(got) != 1 || got[0] != "-" {
		t.Fatalf("NextGate reads of pi/w = %v, want no home", got)
	}
}

// TestContinueReviewerSeatFallback: a stored request without a ReviewerSeat is
// read and launched for the reviewer of its writer seat, as the flow resolves
// it.
func TestContinueReviewerSeatFallback(t *testing.T) {
	l := boardTestLedger(t)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"pi/rev": 80}, nil)}
	a := New(Opts{Stderr: io.Discard, Quota: fake, Decision: "D-1"})
	p := config.Project{}
	if _, err := l.AddDecision("continue the reviewer", "doc-reviewer: review on pi rev", "user", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if err := l.SetSetting("seat.doc-reviewer.claude-home", "/profiles/d"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	id := storedQuotaTask(t, l, flow.Request{
		Title: "Continue", Prompt: "work", Harness: "pi", Model: "m1",
		Tier: flow.TierOneShot, Seat: "doc-writer",
	})
	ctx := context.Background()
	lane := flow.Lane{Harness: "pi", Model: "rev"}

	if err := a.continueQuota("", l, p, id)(ctx, lane, flow.NextReview); err != nil {
		t.Fatalf("continueQuota: %v", err)
	}
	if got := homesOf(fake, "pi/rev"); len(got) != 1 || got[0] != "/profiles/d" {
		t.Fatalf("continueQuota reads of pi/rev = %v, want the doc-reviewer home", got)
	}
	if _, err := a.continueOptions(ctx, l, p, id, lane); err != nil {
		t.Fatalf("continueOptions: %v", err)
	}
	if got := homesOf(fake, "pi/rev"); len(got) != 2 || got[1] != "/profiles/d" {
		t.Fatalf("reads of pi/rev = %v, want continueOptions to judge with the doc-reviewer home", got)
	}
}

// closeThenRead closes the ledger before it answers its lane with percent, so
// the only read left in a resolve, the reviewer home, is the one that fails.
type closeThenRead struct {
	l       *ledger.Ledger
	lane    string
	percent int
}

func (q *closeThenRead) Read(_ context.Context, lane config.Lane) (quota.Reading, bool, error) {
	if lane.Harness+"/"+lane.Model != q.lane {
		return quota.Reading{}, false, nil
	}
	_ = q.l.Close()
	return quota.Reading{Percent: q.percent}, true, nil
}

// TestReviewerHomeReadErrorRefusesResolve: a failed read of the reviewer's
// home refuses the run before anything is recorded.
func TestReviewerHomeReadErrorRefusesResolve(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.req.Tier = flow.TierReviewed
	e.req.Reviewer = flow.Lane{Harness: "codex", Model: "rev"}
	// The writer lane is read before the reviewer home; that read closes the
	// ledger, so the reviewer home read is the one that fails.
	e.a = New(Opts{Stderr: io.Discard, Quota: &closeThenRead{l: e.l, lane: "pi/m1", percent: 80}})

	_, err := e.resolve(t)
	if err == nil || !strings.Contains(err.Error(), "get setting") {
		t.Fatalf("resolveRequest error = %v, want the reviewer home read's error", err)
	}
}

// TestLaneQuotaReadsSeatHome: the reads that clear a provider block and that let
// a round go back to a lane use the Claude home the round's pane launches with.
// A task whose request cannot be read clears nothing and returns nowhere.
func TestLaneQuotaReadsSeatHome(t *testing.T) {
	repo := t.TempDir()
	l := mustLedger(t, repo)
	fake := &homeTable{quotaTable: newQuotaTable(map[string]int{"claude/m1": 80}, nil)}
	d, err := New(Opts{Stderr: io.Discard, Quota: fake}).flowDeps(l, repo, config.Project{}, nil)
	if err != nil {
		t.Fatalf("flowDeps: %v", err)
	}
	if err := l.SetSetting("seat.code-reviewer.claude-home", "/profiles/r"); err != nil {
		t.Fatalf("SetSetting: %v", err)
	}
	id := storedQuotaTask(t, l, flow.Request{Title: "Home", Prompt: "work", ReviewerSeat: "code-reviewer"})
	lane := flow.Lane{Harness: "claude", Model: "m1"}
	for _, tc := range []struct {
		name string
		read func(context.Context, string, flow.Lane) (int, bool)
	}{{"LaneQuota", d.LaneQuota}, {"LaneReturn", d.LaneReturn}} {
		t.Run(tc.name, func(t *testing.T) {
			fake.lanes, fake.homes = nil, nil
			if percent, ok := tc.read(context.Background(), id, lane); percent != 80 || !ok {
				t.Errorf("read = %d, %v; want 80, true", percent, ok)
			}
			if got := homesOf(fake, "claude/m1"); !slices.Equal(got, []string{"/profiles/r"}) {
				t.Errorf("homes read = %q, want the reviewer seat's", got)
			}
			if percent, ok := tc.read(context.Background(), "T-99", lane); ok {
				t.Errorf("read of an unknown task = %d, true; want no read", percent)
			}
		})
	}
}
