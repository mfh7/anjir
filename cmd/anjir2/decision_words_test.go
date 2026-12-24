package main

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestDecisionAnswerNoOption: --no-option closes a lettered question with the
// words verbatim and no letter; the listing says so. A bare shown letter, a
// question without letters and a second answer are refused and record nothing.
func TestDecisionAnswerNoOption(t *testing.T) {
	const words = "tunggu semua selesai, satu PR saja"
	repo, d := letteredRepo(t, "Merge now? (a) yes, (b) no, a problem was found")
	for _, letter := range []string{"a", "(b)"} {
		if out, err := runDecisionWith(t, d, "answer", "D-1", letter, "--by", "user", "--no-option"); err == nil || !strings.Contains(err.Error(), "not --no-option") || out != "" {
			t.Errorf("answer %q --no-option = %q, %v; want a refusal", letter, out, err)
		}
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open {
		t.Fatalf("decisions after the refusals = %+v; want D-1 open", ds)
	}
	if out, err := runDecisionWith(t, d, "answer", "D-1", words, "--by", "user", "--no-option"); err != nil || out != "answered decision D-1\n" {
		t.Fatalf("answer --no-option = %q, %v", out, err)
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || ds[0].Open || ds[0].Answer != words || ds[0].DecidedBy != "user" {
		t.Errorf("decisions = %+v; want the words verbatim by user", ds)
	}
	if v, ok := settingIn(t, repo, ledger.ChoiceKey(1)); ok {
		t.Errorf("decision.choice.D-1 = %q; want none", v)
	}
	if out, err := runDecisionWith(t, d, "ls"); err != nil || !strings.Contains(out, "  yes-option: a\n  option: none\n") {
		t.Errorf("ls = %q, %v; want option: none", out, err)
	}
	if out, err := runDecisionWith(t, d, "ls", "--open"); err != nil || strings.Contains(out, "Merge now?") {
		t.Errorf("ls --open = %q, %v; want no D-1", out, err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-1", "again", "--by", "user", "--no-option"); err == nil {
		t.Error("a second answer passed")
	}
	if _, err := runDecisionWith(t, d, "add", "Plain question?", "--open"); err != nil {
		t.Fatal(err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-2", words, "--by", "user", "--no-option"); err == nil || !strings.Contains(err.Error(), "asks no lettered options") {
		t.Errorf("answer of a plain question = %v; want a refusal", err)
	}
	if _, err := runDecisionWith(t, d, "answer", "D-9", words, "--by", "user", "--no-option"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Errorf("answer of D-9 = %v; want does not exist", err)
	}
}

// TestDecisionAnswerNoOptionUsage: --no-option goes with neither --option nor
// --quota-yes and needs an answer.
func TestDecisionAnswerNoOptionUsage(t *testing.T) {
	repo, d := letteredRepo(t, "Ship? (a) yes, (b) no")
	for _, args := range [][]string{
		{"answer", "D-1", "later", "--by", "user", "--no-option", "--option", "b"},
		{"answer", "D-1", "later", "--by", "user", "--no-option", "--quota-yes"},
		{"answer", "D-1", "--by", "user", "--no-option"},
	} {
		if _, err := runDecisionWith(t, d, args...); err == nil || err.Error() != usageDecisionAnswer {
			t.Errorf("%v = %v; want the usage", args, err)
		}
	}
	if ds := decisionsIn(t, repo); len(ds) != 1 || !ds[0].Open {
		t.Errorf("decisions = %+v; want D-1 open", ds)
	}
}
