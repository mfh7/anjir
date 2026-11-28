package app

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestOverrideSeat: lane flags for a seat outside the writer and reviewer roles
// need a decision that names that seat; the role seats keep today's check.
func TestOverrideSeat(t *testing.T) {
	l, err := ledger.Open(t.TempDir() + "/ledger.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	for _, answer := range []string{
		"code-writer on pi opus, reviewer pi sol", // D-1: names no doc seat
		"doc-writer on pi opus",                   // D-2
		"doc-reviewer on pi sol",                  // D-3
		"doc-writers on pi opus",                  // D-4: a longer token
		"legacy-doc-writer: pi opus",              // D-5: another seat, hyphen before
		"doc-writer-2: pi opus",                   // D-6: another seat, hyphen after
		"doc-writer: pi opus",                     // D-7: colon after
		"lane (doc-writer) on pi opus",            // D-8: brackets around
	} {
		if _, err := l.AddDecision("lane?", answer, "user", ""); err != nil {
			t.Fatal(err)
		}
	}
	p := config.Project{}
	doc := flow.Request{Seat: "doc-writer", Model: "opus"}
	docRev := flow.Request{Seat: "doc-writer", Reviewer: flow.Lane{Model: "sol"}}
	code := flow.Request{Model: "opus", Reviewer: flow.Lane{Model: "sol"}}
	tests := []struct {
		name string
		req  flow.Request
		id   int64
		want string // "" means no refusal
	}{
		{"doc writer flags, decision about another seat", doc, 1, "does not name seat doc-writer"},
		{"doc writer flags, decision names the seat", doc, 2, ""},
		{"longer token is not the seat", doc, 4, "does not name seat doc-writer"},
		{"hyphen before is another seat", doc, 5, "does not name seat doc-writer"},
		{"hyphen after is another seat", doc, 6, "does not name seat doc-writer"},
		{"colon after names the seat", doc, 7, ""},
		{"brackets around name the seat", doc, 8, ""},
		{"doc reviewer flags need doc-reviewer", docRev, 2, "does not name seat doc-reviewer"},
		{"doc reviewer flags, decision names it", docRev, 3, ""},
		{"role seats keep today's check", code, 1, ""},
		{"one-shot reviewer flags name the role reviewer", flow.Request{Tier: flow.TierOneShot, Reviewer: flow.Lane{Model: "sol"}}, 1, ""},
		{"no decision", doc, 0, ""},
		{"scope matching no seat falls to the writer role", flow.Request{Model: "opus", Scope: []string{"cmd/x.go"}}, 1, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := checkRunSeats(l, p, tc.req, tc.id)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("checkRunSeats = %v, want no refusal", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("checkRunSeats = %v, want %q", err, tc.want)
			}
		})
	}
	if err := checkOverrideSeat(l, p, 99, "doc-writer", config.RoleWriter); err == nil || !strings.Contains(err.Error(), "D-99 does not exist") {
		t.Errorf("unknown decision = %v, want does not exist", err)
	}
	if err := checkOverrideSeat(l, p, 1, "code-reviewer", config.RoleReviewer); err != nil {
		t.Errorf("reviewer role seat = %v, want no refusal", err)
	}
}

// TestRunRefusesDecisionAboutAnotherSeat: run refuses a doc seat's lane flag
// whose decision is about another seat, before any task is recorded.
func TestRunRefusesDecisionAboutAnotherSeat(t *testing.T) {
	_, repo, id, err := runOverride(t, flow.Request{Seat: "doc-writer", Model: "test/model-x"}, "D-1", func(l *ledger.Ledger) {
		if _, err := l.AddDecision("writer models for code runs", "code-writer: test/model-x", "user", ""); err != nil {
			t.Fatal(err)
		}
	})
	if err == nil || !strings.Contains(err.Error(), "does not name seat doc-writer") {
		t.Fatalf("Run error = %v, want the seat refusal", err)
	}
	if id != "" || taskCount(t, repo) != 0 {
		t.Errorf("refused run left a task")
	}
}

// TestContinueDecisionNamesSeat: a continue's reviewer lane for a doc-writer
// task needs a decision that names doc-reviewer, the task's reviewer seat.
func TestContinueDecisionNamesSeat(t *testing.T) {
	l := boardTestLedger(t)
	a := New(Opts{Stderr: io.Discard, Quota: newQuotaTable(map[string]int{"pi/rev": 80}, nil), Decision: "D-1"})
	if _, err := l.AddDecision("continue the reviewer", "review on pi rev", "user", ""); err != nil {
		t.Fatal(err)
	}
	id := storedQuotaTask(t, l, flow.Request{Title: "Continue", Prompt: "work", Harness: "pi", Model: "m1",
		Tier: flow.TierOneShot, Seat: "doc-writer"})
	_, err := a.continueOptions(context.Background(), l, config.Project{}, id, flow.Lane{Harness: "pi", Model: "rev"})
	if err == nil || !strings.Contains(err.Error(), "does not name seat doc-reviewer") {
		t.Fatalf("continueOptions = %v, want the seat refusal", err)
	}
}
