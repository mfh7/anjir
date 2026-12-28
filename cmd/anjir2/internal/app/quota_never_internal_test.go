package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
)

// TestQuotaAskZeroNeverAsks: with the project's quota_ask = 0 no ask-line path
// asks at 5 percent, and a lane at 0 percent is still skipped or refused.
func TestQuotaAskZeroNeverAsks(t *testing.T) {
	zero := 0
	never := config.Project{TestCmd: "true", QuotaAskAll: &zero}
	ctx := context.Background()

	t.Run("roster pick", func(t *testing.T) {
		var stderr bytes.Buffer
		a := New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/low": 5, "pi/empty": 0, "pi/next": 80}, nil)})
		got, err := a.pickLane(ctx, nil, never, []config.Lane{{Harness: "pi", Model: "low"}, {Harness: "pi", Model: "next"}}, "")
		if err != nil || got.Model != "low" {
			t.Fatalf("pickLane = %+v, %v; want pi/low", got, err)
		}
		if stderr.Len() != 0 {
			t.Errorf("stderr = %q, want nothing", stderr.String())
		}
		got, err = a.pickLane(ctx, nil, never, []config.Lane{{Harness: "pi", Model: "empty"}, {Harness: "pi", Model: "next"}}, "")
		if err != nil || got.Model != "next" {
			t.Fatalf("pickLane past an empty lane = %+v, %v; want pi/next", got, err)
		}
	})

	t.Run("named lane", func(t *testing.T) {
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: newQuotaTable(map[string]int{"pi/low": 5, "pi/empty": 0, "pi/next": 80}, nil)})
		got, fellBack, err := a.givenLane(ctx, nil, never, flow.Lane{Harness: "pi", Model: "low"}, []config.Lane{{Harness: "pi", Model: "next"}}, "")
		if err != nil || fellBack || got.Model != "low" {
			t.Fatalf("givenLane = %+v, %v, %v; want pi/low kept", got, fellBack, err)
		}
		got, fellBack, err = a.givenLane(ctx, nil, never, flow.Lane{Harness: "pi", Model: "empty"}, []config.Lane{{Harness: "pi", Model: "next"}}, "")
		if err != nil || !fellBack || got.Model != "next" {
			t.Fatalf("givenLane at 0 = %+v, %v, %v; want the fallback pi/next", got, fellBack, err)
		}
	})

	t.Run("continue", func(t *testing.T) {
		l := boardTestLedger(t)
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: newQuotaTable(map[string]int{"pi/low": 5, "pi/empty": 0}, nil)})
		id := storedQuotaTask(t, l, flow.Request{Title: "Never", Prompt: "work", Tier: flow.TierOneShot, Harness: "pi", Model: "low"})
		check := a.continueQuota("", l, never, id)
		if err := check(ctx, flow.Lane{Harness: "pi", Model: "low"}, flow.NextWriter); err != nil {
			t.Fatalf("continue at 5: %v, want it to run", err)
		}
		if got := openOfPrefix(t, l, continueQuotaPrefix(id)); len(got) != 0 {
			t.Fatalf("continue at 5: open decisions = %+v, want none", got)
		}
		if err := check(ctx, flow.Lane{Harness: "pi", Model: "empty"}, flow.NextWriter); !errors.Is(err, errQuotaEmpty) {
			t.Fatalf("continue at 0: %v, want errQuotaEmpty", err)
		}
	})

	t.Run("continue at 0 with alternatives", func(t *testing.T) {
		l := boardTestLedger(t)
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: newQuotaTable(map[string]int{"pi/empty": 0}, nil)})
		alts := []flow.Lane{{Harness: "codex", Model: "next"}}
		for _, tc := range []struct {
			name    string
			req     flow.Request
			next    flow.ContinueNext
			refused bool
		}{
			{"review", flow.Request{ReviewerAlts: alts}, flow.NextReview, false},
			{"review with an earlier lane", flow.Request{ReviewerBefore: alts}, flow.NextReview, false},
			{"review with an earlier lane and a cap waiver", flow.Request{ReviewerBefore: alts, ReviewerOverCap: "D-9"}, flow.NextReview, true},
			{"brief", flow.Request{BriefAlts: alts}, flow.NextBrief, false},
			{"brief without its own alternatives", flow.Request{ReviewerAlts: alts}, flow.NextBrief, true},
			{"verification", flow.Request{ReviewerAlts: alts, BriefAlts: alts}, flow.NextVerify, true},
			{"verification with a lane of the same model", flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "empty"}, ReviewerAlts: []flow.Lane{{Harness: "pi-b", Model: "empty"}}}, flow.NextVerify, false},
			{"writer", flow.Request{ReviewerAlts: alts, BriefAlts: alts}, flow.NextWriter, true},
		} {
			id := storedQuotaTask(t, l, tc.req)
			err := a.continueQuota("", l, never, id)(ctx, flow.Lane{Harness: "pi", Model: "empty"}, tc.next)
			if got := errors.Is(err, errQuotaEmpty); got != tc.refused || (err != nil) != tc.refused {
				t.Errorf("%s: err = %v, want refused %v", tc.name, err, tc.refused)
			}
		}
	})

	t.Run("stage round", func(t *testing.T) {
		l := boardTestLedger(t)
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: &homeTable{quotaTable: newQuotaTable(map[string]int{"codex/low": 5, "codex/empty": 0}, nil)}})
		id := storedQuotaTask(t, l, flow.Request{
			Title: "Stage", Prompt: "work", Tier: flow.TierReviewed,
			Reviewer: flow.Lane{Harness: "codex", Model: "low"}, ReviewerSeat: "code-reviewer",
		})
		check := a.stageQuota("", l, never)
		if err := check(ctx, id, "review", flow.Lane{Harness: "codex", Model: "low"}); err != nil {
			t.Fatalf("round at 5: %v, want it to run", err)
		}
		if got := openOfPrefix(t, l, continueQuotaPrefix(id)); len(got) != 0 {
			t.Fatalf("round at 5: open decisions = %+v, want none", got)
		}
		if err := check(ctx, id, "review", flow.Lane{Harness: "codex", Model: "empty"}); !errors.Is(err, flow.ErrLaneEmpty) {
			t.Fatalf("round at 0: %v, want flow.ErrLaneEmpty", err)
		}
	})

	t.Run("reviewer alternative", func(t *testing.T) {
		e := newSpecResolveEnv(t)
		var stderr bytes.Buffer
		e.a = New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/low": 5, "pi/empty": 0}, nil)})
		e.p.QuotaAskAll = &zero
		e.p.Roster = []config.Lane{{Harness: "pi", Model: "low"}, {Harness: "pi", Model: "empty"}}
		alts, err := e.a.reviewerAlts(ctx, e.l, e.p, flow.Lane{Harness: "claude", Model: "w1"}, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
		if err != nil {
			t.Fatalf("reviewerAlts: %v", err)
		}
		if len(alts) != 2 || alts[0].Model != "low" || alts[1].Model != "empty" {
			t.Fatalf("alts = %+v, want pi/low and pi/empty", alts)
		}
		if strings.Contains(stderr.String(), "under its ask line") {
			t.Errorf("stderr = %q, want no ask-line drop", stderr.String())
		}
	})
}
