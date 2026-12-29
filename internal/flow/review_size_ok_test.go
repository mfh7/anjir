package flow

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	approvalQuestion = "May T-1 go over the size cap?"
	approvalAnswer   = "Yes, up to 900 changed lines."
	approvalEntry    = "D-3 (by user, 2026-02-03): May T-1 go over the size cap?\nAnswer: Yes, up to 900 changed lines."
	laterEntry       = "D-5 (by delegate, 2026-02-04): Later choice?\nAnswer: Use the newer answer."
)

func sizeApprovalNote(id string) string {
	return id + " lets this task go over the project's cap of changed lines, as far as its answer allows. Within that, the total number of changed lines is not a finding. When another decision above also speaks about the size of this task, the one with the higher number counts."
}

func insertDecision(t *testing.T, db *sql.DB, id int64, at, question, answer, by string, open bool, answeredAt any) {
	t.Helper()
	if _, err := db.Exec(`INSERT INTO decisions (id, time, question, answer, decided_by, why, open, answered_at) VALUES (?, ?, ?, ?, ?, '', ?, ?)`,
		id, at, question, answer, by, open, answeredAt); err != nil {
		t.Fatal(err)
	}
}

func reviewerPromptText(t *testing.T, e env, verify bool) string {
	t.Helper()
	for _, argv := range e.herdr.argvs {
		p := launchPrompt(argv)
		if strings.Contains(p, reviewerMarker) && strings.Contains(p, verificationMarker) == verify {
			return p
		}
	}
	t.Fatalf("no reviewer prompt with verify=%v", verify)
	return ""
}

// approvalRun returns the review and verification prompts of a task whose
// stored SizeOK is sizeOK, with D-3 recorded as an answered size approval.
func approvalRun(t *testing.T, sizeOK string) (review, verify string) {
	t.Helper()
	e := newEnv(t)
	withOther(&e)
	db := decisionLedger(t, &e)
	insertDecision(t, db, 3, "2026-02-01T10:00:00Z", approvalQuestion, approvalAnswer, "user", false, "2026-02-03T11:00:00Z")
	r := reviewedReq()
	r.SizeOK = sizeOK
	n := promptRoutes(e, nil, false)
	id, err := Run(context.Background(), e.deps, e.repo, e.project, r)
	if err != nil || n.review != 1 || n.verify != 1 {
		t.Fatalf("Run: %v; launches review %d verify %d", err, n.review, n.verify)
	}
	wantStatus(t, e.led, id, "done")
	return reviewerPromptText(t, e, false), reviewerPromptText(t, e, true)
}

func decisionTask(t *testing.T, e env, r Request) string {
	t.Helper()
	id, _ := seedStopped(t, e, r)
	return id
}

func TestReviewPromptNamesSizeApproval(t *testing.T) {
	with, _ := approvalRun(t, "D-3")
	for _, want := range []string{approvalQuestion, approvalAnswer, sizeApprovalNote("D-3")} {
		if !strings.Contains(with, want) {
			t.Errorf("review prompt missing %q:\n%s", want, with)
		}
	}
	without, _ := approvalRun(t, "")
	for _, absent := range []string{approvalQuestion, approvalAnswer, sizeApprovalNote("D-3")} {
		if strings.Contains(without, absent) {
			t.Errorf("review prompt without SizeOK holds %q:\n%s", absent, without)
		}
	}
}

func TestVerifyPromptNamesSizeApproval(t *testing.T) {
	_, with := approvalRun(t, "D-3")
	for _, want := range []string{approvalQuestion, approvalAnswer, sizeApprovalNote("D-3")} {
		if !strings.Contains(with, want) {
			t.Errorf("verification prompt missing %q:\n%s", want, with)
		}
	}
	_, without := approvalRun(t, "")
	for _, absent := range []string{approvalQuestion, approvalAnswer, sizeApprovalNote("D-3")} {
		if strings.Contains(without, absent) {
			t.Errorf("verification prompt without SizeOK holds %q:\n%s", absent, without)
		}
	}
}

func TestSizeApprovalBesideNotedDecisions(t *testing.T) {
	t.Run("approval before a later noted decision", func(t *testing.T) {
		e := newEnv(t)
		db := decisionLedger(t, &e)
		insertDecision(t, db, 3, "2026-02-01T10:00:00Z", approvalQuestion, approvalAnswer, "user", false, "2026-02-03T11:00:00Z")
		insertDecision(t, db, 5, "2026-02-04T10:00:00Z", "Later choice?", "Use the newer answer.", "delegate", false, nil)
		r := reviewedReq()
		r.SizeOK = "D-3"
		id := decisionTask(t, e, r)
		if err := e.led.AddEvent(id, "review-decision", ledger.ReviewDecisionLine([]int64{5}, "architect")); err != nil {
			t.Fatal(err)
		}
		got, err := e.deps.reviewDecisions(id)
		if err != nil {
			t.Fatal(err)
		}
		want := decisionBlockHead + "\n\n" + approvalEntry + "\n\n" + laterEntry + "\n\n" + sizeApprovalNote("D-3")
		if got != want {
			t.Fatalf("reviewDecisions:\n%q\nwant:\n%q", got, want)
		}
	})

	t.Run("approval noted as well", func(t *testing.T) {
		e := newEnv(t)
		db := decisionLedger(t, &e)
		insertDecision(t, db, 3, "2026-02-01T10:00:00Z", approvalQuestion, approvalAnswer, "user", false, "2026-02-03T11:00:00Z")
		r := reviewedReq()
		r.SizeOK = "D-3"
		id := decisionTask(t, e, r)
		if err := e.led.AddEvent(id, "review-decision", ledger.ReviewDecisionLine([]int64{3}, "architect")); err != nil {
			t.Fatal(err)
		}
		got, err := e.deps.reviewDecisions(id)
		if err != nil {
			t.Fatal(err)
		}
		want := decisionBlockHead + "\n\n" + approvalEntry + "\n\n" + sizeApprovalNote("D-3")
		if got != want {
			t.Fatalf("reviewDecisions:\n%q\nwant:\n%q", got, want)
		}
	})

	for _, tc := range []struct {
		name, sizeOK string
	}{
		{"unknown number", "D-99"},
		{"open number", "D-4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			db := decisionLedger(t, &e)
			insertDecision(t, db, 4, "2026-02-02T10:00:00Z", "Open size question?", "", "", true, nil)
			insertDecision(t, db, 5, "2026-02-04T10:00:00Z", "Later choice?", "Use the newer answer.", "delegate", false, nil)
			r := reviewedReq()
			r.SizeOK = tc.sizeOK
			id := decisionTask(t, e, r)
			if err := e.led.AddEvent(id, "review-decision", ledger.ReviewDecisionLine([]int64{5}, "architect")); err != nil {
				t.Fatal(err)
			}
			got, err := e.deps.reviewDecisions(id)
			if err != nil {
				t.Fatalf("reviewDecisions error = %v, want no error", err)
			}
			want := decisionBlockHead + "\n\n" + laterEntry
			if got != want {
				t.Fatalf("reviewDecisions:\n%q\nwant:\n%q", got, want)
			}
		})
	}

	for _, tc := range []struct {
		name, sizeOK string
	}{
		{"unknown number without noted decisions", "D-99"},
		{"open number without noted decisions", "D-4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			db := decisionLedger(t, &e)
			insertDecision(t, db, 4, "2026-02-02T10:00:00Z", "Open size question?", "", "", true, nil)
			r := reviewedReq()
			r.SizeOK = tc.sizeOK
			id := decisionTask(t, e, r)
			got, err := e.deps.reviewDecisions(id)
			if err != nil {
				t.Fatalf("reviewDecisions error = %v, want no error", err)
			}
			if got != "" {
				t.Fatalf("reviewDecisions = %q, want \"\"", got)
			}
		})
	}

	t.Run("stored request cannot be decoded", func(t *testing.T) {
		e := newEnv(t)
		decisionLedger(t, &e)
		id, err := e.led.NewTask("Bad request", TierReviewed, "t/1-bad")
		if err != nil {
			t.Fatal(err)
		}
		if err := e.led.SetTaskRequest(id, "not json", "dir"); err != nil {
			t.Fatal(err)
		}
		got, err := e.deps.reviewDecisions(id)
		if err == nil {
			t.Fatalf("reviewDecisions = %q, nil; want a decode error", got)
		}
	})
}
