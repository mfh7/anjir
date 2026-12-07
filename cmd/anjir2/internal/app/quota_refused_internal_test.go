package app

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// refusedLogin is the error the built-in reader gives for an HTTP status to a
// lane's own login.
func refusedLogin(status int) error {
	return &quota.LoginRefusedError{Status: status, Err: errors.New("openai via codex: HTTP 401")}
}

// TestRefusedLoginGates: every gate that judges one lane skips a lane whose own
// login was refused, with one line or refusal naming the lane and the status,
// and opens no quota question: a named lane falls back, a continue and a
// reviewer round stop, and a reviewer or brief alternative is dropped.
func TestRefusedLoginGates(t *testing.T) {
	p := config.Project{TestCmd: "true"}
	ctx := context.Background()

	t.Run("named lane", func(t *testing.T) {
		var stderr bytes.Buffer
		a := New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/next": 80}, map[string]error{"codex/own": refusedLogin(401)})})
		got, fellBack, err := a.givenLane(ctx, nil, p, flow.Lane{Harness: "codex", Model: "own"}, []config.Lane{{Harness: "pi", Model: "next"}}, "")
		if err != nil || !fellBack || got.Model != "next" {
			t.Fatalf("givenLane = %+v, %v, %v; want the fallback pi/next", got, fellBack, err)
		}
		if want := "quota: codex/own: not logged in (HTTP 401); falling back in roster order to pi/next\n"; stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
		_, _, err = a.givenLane(ctx, nil, p, flow.Lane{Harness: "codex", Model: "own"}, nil, "")
		var ue *quota.UnderError
		if !errors.As(err, &ue) || !ue.AllEmpty() || !strings.Contains(err.Error(), "codex/own: not logged in (HTTP 401)") {
			t.Fatalf("givenLane with no fallback: %v, want an all-empty refusal naming the status", err)
		}
	})

	t.Run("continue", func(t *testing.T) {
		l := boardTestLedger(t)
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: newQuotaTable(nil, map[string]error{"codex/own": refusedLogin(403)})})
		id := storedQuotaTask(t, l, flow.Request{Title: "Refused", Prompt: "work", Tier: flow.TierOneShot, Harness: "codex", Model: "own"})
		err := a.continueQuota("", l, p, id)(ctx, flow.Lane{Harness: "codex", Model: "own"}, flow.NextWriter)
		if err == nil || !strings.Contains(err.Error(), "quota: codex/own: not logged in (HTTP 403); the continue at") {
			t.Fatalf("continue: %v, want the refusal naming the status", err)
		}
		if got := openOfPrefix(t, l, continueQuotaPrefix(id)); len(got) != 0 {
			t.Errorf("open decisions = %+v, want none", got)
		}
	})

	t.Run("stage round", func(t *testing.T) {
		l := boardTestLedger(t)
		a := New(Opts{Stderr: &bytes.Buffer{}, Quota: &homeTable{quotaTable: newQuotaTable(nil, map[string]error{"codex/rev": refusedLogin(401)})}})
		id := storedQuotaTask(t, l, flow.Request{
			Title: "Stage", Prompt: "work", Tier: flow.TierReviewed,
			Reviewer: flow.Lane{Harness: "codex", Model: "rev"}, ReviewerSeat: "code-reviewer",
		})
		err := a.stageQuota("", l, p)(ctx, id, "review", flow.Lane{Harness: "codex", Model: "rev"})
		if err == nil || err.Error() != "the review round's lane codex/rev: not logged in (HTTP 401); log in, then continue again" {
			t.Fatalf("round: %v, want the refusal naming the status", err)
		}
		if got := openOfPrefix(t, l, continueQuotaPrefix(id)); len(got) != 0 {
			t.Errorf("open decisions = %+v, want none", got)
		}
	})

	t.Run("reviewer alternative", func(t *testing.T) {
		e := newSpecResolveEnv(t)
		var stderr bytes.Buffer
		e.a = New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/next": 80}, map[string]error{"codex/own": refusedLogin(401)})})
		e.p.Roster = []config.Lane{{Harness: "codex", Model: "own"}, {Harness: "pi", Model: "next"}}
		alts, err := e.a.reviewerAlts(ctx, e.l, e.p, flow.Lane{Harness: "claude", Model: "w1"}, flow.Lane{Harness: "claude", Model: "rev"}, "code-reviewer")
		if err != nil {
			t.Fatalf("reviewerAlts: %v", err)
		}
		if len(alts) != 1 || alts[0].Model != "next" {
			t.Fatalf("alts = %+v, want only pi/next", alts)
		}
		if want := "quota: dropped reviewer alternative codex/own: not logged in (HTTP 401)\n"; !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})

	t.Run("brief alternative", func(t *testing.T) {
		var stderr bytes.Buffer
		a := New(Opts{Stderr: &stderr, Quota: newQuotaTable(map[string]int{"pi/next": 80}, map[string]error{"codex/own": refusedLogin(403), "omp/odd": errors.New("boom")})})
		order := []config.Lane{{Harness: "codex", Model: "own"}, {Harness: "omp", Model: "odd"}, {Harness: "pi", Model: "next"}, {Harness: "claude", Model: "brief"}}
		alts := a.briefAlts(ctx, p, order, flow.Lane{Harness: "claude", Model: "brief"}, "")
		want := []flow.Lane{{Harness: "omp", Model: "odd"}, {Harness: "pi", Model: "next"}}
		if len(alts) != len(want) || alts[0] != want[0] || alts[1] != want[1] {
			t.Fatalf("alts = %+v, want %+v: the refused lane is dropped, the unreadable one kept", alts, want)
		}
		if want := "quota: dropped reviewer alternative codex/own: not logged in (HTTP 403)\n"; stderr.String() != want {
			t.Errorf("stderr = %q, want %q", stderr.String(), want)
		}
	})

	t.Run("texts", func(t *testing.T) {
		u := quota.Under{Lane: config.Lane{Harness: "codex", Model: "own"}, Status: 403}
		if got := underReason(u); got != "not logged in (HTTP 403)" {
			t.Errorf("underReason = %q", got)
		}
		if got := quotaLaneLine(u); got != "codex/own not logged in (HTTP 403)" {
			t.Errorf("quotaLaneLine = %q", got)
		}
	})
}
