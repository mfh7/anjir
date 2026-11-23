package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// quotaYesDecisionDeps runs the decision commands on the real app against dir,
// with the --quota-yes mark wired as cmdDecision wires it.
func quotaYesDecisionDeps(dir string) decisionDeps {
	a := app.New(app.Opts{Herdr: failingHerdr{}})
	return decisionDeps{
		repo:         func() (string, error) { return dir, nil },
		add:          a.AddDecision,
		addOpen:      a.AddOpenDecision,
		answer:       a.AnswerDecision,
		markQuotaYes: a.MarkQuotaYes,
		list:         a.Decisions,
	}
}

// decisionQuotaYesLedger opens the temp repository's ledger.
func decisionQuotaYesLedger(t *testing.T, dir string) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(dir, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestDecisionAnswerQuotaYes: --quota-yes stores the user's words verbatim and
// marks them as the yes for --quota-ok; the mark-only form marks an answer
// already stored, and every other shape or decider is refused before the ledger
// is touched.
func TestDecisionAnswerQuotaYes(t *testing.T) {
	const words = "itu kuota segitu untuk deepseek masih sangat banyak"
	dir := t.TempDir()
	d := quotaYesDecisionDeps(dir)
	l := decisionQuotaYesLedger(t, dir)
	if _, err := runDecisionWith(t, d, "add", "Launch?", "--open"); err != nil {
		t.Fatal(err)
	}

	out, err := runDecisionWith(t, d, "answer", "D-1", words, "--by", "user", "--quota-yes")
	if err != nil {
		t.Fatalf("answer --quota-yes: %v", err)
	}
	if want := "answered decision D-1\nmarked decision D-1 as the user's yes for --quota-ok\n"; out != want {
		t.Errorf("printed %q, want %q", out, want)
	}
	ds, err := l.Decisions()
	if err != nil || len(ds) != 1 || ds[0].Answer != words || ds[0].DecidedBy != "user" || ds[0].Open {
		t.Fatalf("decisions = %+v, %v; want the open one answered with the user's words verbatim", ds, err)
	}
	if v, ok, err := l.Setting("quota-yes.D-1"); err != nil || !ok || v != "user" {
		t.Errorf("quota-yes.D-1 = %q, %v, %v; want %q", v, ok, err, "user")
	}

	// The mark-only form keeps the words already stored.
	out, err = runDecisionWith(t, d, "answer", "D-1", "--by", "user", "--quota-yes")
	if err != nil {
		t.Fatalf("mark only: %v", err)
	}
	if want := "marked decision D-1 as the user's yes for --quota-ok\n"; out != want {
		t.Errorf("printed %q, want %q", out, want)
	}
	if ds, err := l.Decisions(); err != nil || len(ds) != 1 || ds[0].Answer != words {
		t.Errorf("decisions after the mark only = %+v, %v; want the answer kept", ds, err)
	}

	if _, err := runDecisionWith(t, d, "answer", "D-1", "yes", "--by", "architect", "--quota-yes"); err == nil || err.Error() != "--quota-yes needs --by user" {
		t.Errorf("--by architect error = %v, want --quota-yes needs --by user", err)
	}

	// An open decision has no answer to mark.
	if _, err := runDecisionWith(t, d, "add", "Second?", "--open"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-2", "--by", "user", "--quota-yes"); err == nil || err.Error() != "D-2 is not answered yet" {
		t.Errorf("open decision error = %v, want D-2 is not answered yet", err)
	}
	if _, ok, err := l.Setting("quota-yes.D-2"); err != nil || ok {
		t.Errorf("quota-yes.D-2 = %v, %v; want no setting", ok, err)
	}

	// A decision another seat answered carries no yes of the user.
	if _, err := runDecisionWith(t, d, "add", "Third?", "yes", "--by", "delegate"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-3", "--by", "user", "--quota-yes"); err == nil || err.Error() != "D-3 was answered by delegate; --quota-yes marks only the user's own answer" {
		t.Errorf("delegate decision error = %v, want the delegate text", err)
	}
	if _, ok, err := l.Setting("quota-yes.D-3"); err != nil || ok {
		t.Errorf("quota-yes.D-3 = %v, %v; want no setting", ok, err)
	}

	// One positional without --quota-yes is still the usage error.
	if _, err := runDecisionWith(t, d, "answer", "D-3", "--by", "user"); err == nil || err.Error() != usageDecisionAnswer {
		t.Errorf("one positional error = %v, want the usage line", err)
	}

	for name, text := range map[string]string{"decision usage": usageDecisionAnswer, "main usage": usage} {
		if !strings.Contains(text, "[--quota-yes]") {
			t.Errorf("%s lacks [--quota-yes]: %q", name, text)
		}
	}
}
