package ledger

import (
	"path/filepath"
	"testing"
)

// TestDecisionOptionStoredWithDecision: a letter is stored with its decision or
// neither is, and the calls without a letter store no setting. The keys are
// spelled out: stored ledgers hold them.
func TestDecisionOptionStoredWithDecision(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	id, err := l.AddOpenDecisionOption("go? (a) yes, (b) no", "", "a")
	if err != nil {
		t.Fatal(err)
	}
	if v, ok, err := l.Setting("decision.yes-option.D-1"); err != nil || !ok || v != "a" {
		t.Errorf("yes option = %q, %v, %v; want a", v, ok, err)
	}
	if err := l.AnswerDecisionOption(id, "land", "user", "a"); err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecisionOption(id, "no", "user", "b"); err == nil {
		t.Error("a second answer was accepted")
	}
	if v, ok, err := l.Setting("decision.choice.D-1"); err != nil || !ok || v != "a" {
		t.Errorf("choice = %q, %v, %v; want a", v, ok, err)
	}
	plain, err := l.AddOpenDecision("plain?", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(plain, "yes", "user"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"decision.yes-option.D-2", "decision.choice.D-2"} {
		if v, ok, err := l.Setting(key); err != nil || ok {
			t.Errorf("%s = %q, %v, %v; want no setting", key, v, ok, err)
		}
	}
	open, err := l.AddOpenDecisionOption("again? (a) yes, (b) no", "", "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.db.Exec("DROP TABLE settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddOpenDecisionOption("third? (a) yes, (b) no", "", "a"); err == nil {
		t.Error("a question was recorded without its yes option")
	}
	if err := l.AnswerDecisionOption(open, "a", "user", "a"); err == nil {
		t.Error("an answer was recorded without its choice")
	}
	ds, err := l.Decisions()
	if err != nil || len(ds) != 3 || !ds[2].Open || ds[2].Answer != "" {
		t.Errorf("decisions = %+v, %v; want three, the last open", ds, err)
	}
}
