package ledger

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
)

func TestOpenDecisionAnswerFillsRow(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	id, err := l.AddOpenDecision("Which port?", "needed for serve")
	if err != nil {
		t.Fatal(err)
	}
	ds, err := l.Decisions()
	if err != nil || len(ds) != 1 || !ds[0].Open || ds[0].Answer != "" || ds[0].DecidedBy != "" || !ds[0].AnsweredAt.IsZero() {
		t.Fatalf("open decision = %+v, %v", ds, err)
	}
	asked := ds[0].Time
	if err := l.AnswerDecision(id, "8787", "user"); err != nil {
		t.Fatal(err)
	}
	ds, _ = l.Decisions()
	got := ds[0]
	if got.Open || got.Answer != "8787" || got.DecidedBy != "user" || got.AnsweredAt.IsZero() || !got.Time.Equal(asked) || got.Why != "needed for serve" {
		t.Fatalf("answered decision = %+v", got)
	}
}

func TestAnswerDecisionNeverOverwrites(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	open, _ := l.AddOpenDecision("Q?", "")
	if err := l.AnswerDecision(open, "first", "user"); err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(open, "second", "architect"); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Fatalf("second answer error = %v, want already answered", err)
	}
	closed, _ := l.AddDecision("Q2?", "settled", "architect", "")
	if err := l.AnswerDecision(closed, "changed", "user"); err == nil || !strings.Contains(err.Error(), "already answered") {
		t.Fatalf("answer of a settled decision error = %v", err)
	}
	if err := l.AnswerDecision(99, "x", "user"); err == nil || !strings.Contains(err.Error(), "does not exist") {
		t.Fatalf("answer of a missing decision error = %v", err)
	}
	ds, _ := l.Decisions()
	if ds[0].Answer != "first" || ds[0].DecidedBy != "user" || ds[1].Answer != "settled" {
		t.Fatalf("answers changed: %+v", ds)
	}
}

func TestOpenDecisionChecks(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if _, err := l.AddOpenDecision("  ", ""); err == nil {
		t.Error("blank question accepted")
	}
	id, _ := l.AddOpenDecision("Q?", "")
	if err := l.AnswerDecision(id, "a", "nobody"); err == nil {
		t.Error("bad decided-by accepted")
	}
	if err := l.AnswerDecision(id, " ", "user"); err == nil {
		t.Error("blank answer accepted")
	}
	ds, _ := l.Decisions()
	if !ds[0].Open {
		t.Error("a refused answer closed the decision")
	}
}

// A v5 ledger has answered decisions only; after the v6 step they stay answered,
// and a read-only open of the v5 file reads them without the open column.
func TestV5DecisionsStayAnswered(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, s := range steps[:5] {
		b.WriteString(s + ";\n")
	}
	b.WriteString(`INSERT INTO decisions (time, question, answer, decided_by, why) VALUES ('2026-11-10T10:00:00Z', 'Old?', 'Yes', 'user', '');
PRAGMA user_version=5;`)
	if _, err := raw.Exec(b.String()); err != nil {
		t.Fatal(err)
	}
	raw.Close()

	ro, err := OpenReadOnly(path)
	if err != nil {
		t.Fatal(err)
	}
	ds, err := ro.Decisions()
	ro.Close()
	if err != nil || len(ds) != 1 || ds[0].Open || ds[0].Answer != "Yes" {
		t.Fatalf("read-only v5 decisions = %+v, %v", ds, err)
	}

	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ds, err = l.Decisions()
	if err != nil || len(ds) != 1 || ds[0].Open || ds[0].Answer != "Yes" || !ds[0].AnsweredAt.IsZero() {
		t.Fatalf("migrated decisions = %+v, %v", ds, err)
	}
}

// TestAnswerDecisionDelegate: an open decision answered by a delegate closes
// with that decider.
func TestAnswerDecisionDelegate(t *testing.T) {
	l, err := Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	id, err := l.AddOpenDecision("Which lane?", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(id, "the high lane", "delegate"); err != nil {
		t.Fatalf("AnswerDecision by delegate: %v", err)
	}
	ds, err := l.Decisions()
	if err != nil || len(ds) != 1 || ds[0].Open || ds[0].Answer != "the high lane" || ds[0].DecidedBy != "delegate" {
		t.Fatalf("answered decision = %+v, %v; want a closed row by delegate", ds, err)
	}
}
