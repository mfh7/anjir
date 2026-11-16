package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestDecisionsNoLedgerIsEmptyAndCreatesNothing: a repository without a ledger
// answers an empty list and no ledger file is created.
func TestDecisionsNoLedgerIsEmptyAndCreatesNothing(t *testing.T) {
	repo := t.TempDir()
	got, err := app.New(app.Opts{}).Decisions(repo)
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Decisions = %v (nil %v), %v; want an empty list", got, got == nil, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); err == nil {
		t.Fatal("Decisions created a ledger file")
	}
}

// TestAddDecisionThenDecisions: a decision added through the app is listed,
// with its fields, and a refused decision writes nothing.
func TestAddDecisionThenDecisions(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})

	id, err := a.AddDecision(repo, "Which harness for docs?", "pi", "user", "cheap")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if _, err := a.AddDecision(repo, "Q", "A", "manager", ""); err == nil {
		t.Fatal("AddDecision by manager: no error")
	}

	got, err := a.Decisions(repo)
	if err != nil || len(got) != 1 {
		t.Fatalf("Decisions = %+v, %v; want one", got, err)
	}
	d := got[0]
	if d.ID != id || d.Question != "Which harness for docs?" || d.Answer != "pi" || d.DecidedBy != "user" || d.Why != "cheap" {
		t.Errorf("decision = %+v, want the added one (id %d)", d, id)
	}
}
