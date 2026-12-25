package flow

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestReviewDecisionsWithDetails: an answered decision with details shows one
// Details line between the question and the answer, verbatim; a decision
// without details keeps the old shape with no Details line.
func TestReviewDecisionsWithDetails(t *testing.T) {
	e := newEnv(t)
	withOther(&e)
	decisionLedger(t, &e)
	const details = "ship today\nor hold\nthe release"
	first, err := e.led.AddOpenDecisionWithSpec(ledger.OpenDecisionSpec{
		Question: "Ship?", Details: details, YesOption: "a",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AnswerDecisionOption(first, "a", "user", "a"); err != nil {
		t.Fatal(err)
	}
	second, err := e.led.AddOpenDecision("Keep?", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AnswerDecision(second, "yes", "user"); err != nil {
		t.Fatal(err)
	}
	task, err := e.led.NewTask("Fix x", "reviewed", "rig/T-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.led.AddEvent(task, "review-decision", ledger.ReviewDecisionLine([]int64{first, second}, "architect")); err != nil {
		t.Fatal(err)
	}
	ds, err := e.led.Decisions()
	if err != nil || len(ds) != 2 {
		t.Fatalf("Decisions = %+v, %v; want two rows", ds, err)
	}
	date := ds[0].AnsweredAt.UTC().Format("2006-01-02")
	got, err := e.deps.reviewDecisions(task)
	if err != nil {
		t.Fatal(err)
	}
	want := decisionBlockHead +
		"\n\nD-1 (by user, " + date + "): Ship?\nDetails: " + details + "\nAnswer: a" +
		"\n\nD-2 (by user, " + date + "): Keep?\nAnswer: yes"
	if got != want {
		t.Fatalf("reviewDecisions =\n%q\nwant\n%q", got, want)
	}
	if n := strings.Count(got, "Details:"); n != 1 {
		t.Errorf("Details lines = %d, want 1", n)
	}
}
