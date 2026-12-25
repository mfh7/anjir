package ledger

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestOpenDecisionDetailsRoundTrip: details are stored with the open question
// or neither is, read back byte-identical, and refused in runes past the limit.
func TestOpenDecisionDetailsRoundTrip(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, l *Ledger)
	}{
		{
			name: "stored and read back",
			run: func(t *testing.T, l *Ledger) {
				const details = "first line\nsecond\n\nthird"
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "Ship?", Details: details, Why: "because", YesOption: "a",
				}); err != nil {
					t.Fatal(err)
				}
				if v, ok, err := l.Setting("decision.details.D-1"); err != nil || !ok || v != details {
					t.Errorf("details setting = %q, %v, %v; want %q", v, ok, err, details)
				}
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{Question: "Plain?"}); err != nil {
					t.Fatal(err)
				}
				ds, err := l.Decisions()
				if err != nil || len(ds) != 2 {
					t.Fatalf("Decisions = %+v, %v; want two rows", ds, err)
				}
				if ds[0].Details != details {
					t.Errorf("D-1 details = %q, want %q", ds[0].Details, details)
				}
				if ds[1].Details != "" {
					t.Errorf("D-2 details = %q, want empty", ds[1].Details)
				}
				if v, ok, err := l.Setting("decision.details.D-2"); err != nil || ok {
					t.Errorf("decision.details.D-2 = %q, %v, %v; want no setting", v, ok, err)
				}
			},
		},
		{
			name: "no details",
			run: func(t *testing.T, l *Ledger) {
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{Question: "Plain?"}); err != nil {
					t.Fatal(err)
				}
				ds, err := l.Decisions()
				if err != nil || len(ds) != 1 {
					t.Fatalf("Decisions = %+v, %v; want one row", ds, err)
				}
				if ds[0].Details != "" {
					t.Errorf("details = %q, want empty", ds[0].Details)
				}
				if v, ok, err := l.Setting("decision.details.D-1"); err != nil || ok {
					t.Errorf("decision.details.D-1 = %q, %v, %v; want no setting", v, ok, err)
				}
			},
		},
		{
			name: "details at the rune limit",
			run: func(t *testing.T, l *Ledger) {
				details := strings.Repeat("é", maxDecisionDetails)
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "Ship?", Details: details,
				}); err != nil {
					t.Fatalf("AddOpenDecisionWithSpec: %v", err)
				}
				ds, err := l.Decisions()
				if err != nil || len(ds) != 1 {
					t.Fatalf("Decisions = %+v, %v; want one row", ds, err)
				}
				if ds[0].Details != details {
					t.Errorf("details of %d runes did not round-trip", len([]rune(ds[0].Details)))
				}
			},
		},
		{
			name: "details over the rune limit",
			run: func(t *testing.T, l *Ledger) {
				const want = "details is 8001 characters; the limit is 8000"
				details := strings.Repeat("é", maxDecisionDetails+1)
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "Ship?", Details: details,
				}); err == nil || err.Error() != want {
					t.Fatalf("AddOpenDecisionWithSpec = %v, want %q", err, want)
				}
				ds, err := l.Decisions()
				if err != nil || len(ds) != 0 {
					t.Errorf("Decisions = %+v, %v; want no rows", ds, err)
				}
				if v, ok, err := l.Setting("decision.details.D-1"); err != nil || ok {
					t.Errorf("decision.details.D-1 = %q, %v, %v; want no setting", v, ok, err)
				}
			},
		},
		{
			name: "details need the settings table",
			run: func(t *testing.T, l *Ledger) {
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "First?", Details: "kept",
				}); err != nil {
					t.Fatal(err)
				}
				if _, err := l.db.Exec("DROP TABLE settings"); err != nil {
					t.Fatal(err)
				}
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "Second?", Details: "lost",
				}); err == nil {
					t.Error("a question was recorded without its details")
				}
				ds, err := l.Decisions()
				if err != nil {
					t.Fatalf("Decisions without settings: %v", err)
				}
				if len(ds) != 1 || ds[0].Question != "First?" {
					t.Fatalf("Decisions = %+v; want the row from before", ds)
				}
				if ds[0].Details != "" {
					t.Errorf("details without settings = %q, want empty", ds[0].Details)
				}
			},
		},
		{
			name: "why over the limit",
			run: func(t *testing.T, l *Ledger) {
				const want = "why is 1001 characters; the limit is 1000"
				if _, err := l.AddOpenDecisionWithSpec(OpenDecisionSpec{
					Question: "Ship?", Why: strings.Repeat("a", maxDecisionWhy+1),
				}); err == nil || err.Error() != want {
					t.Fatalf("AddOpenDecisionWithSpec = %v, want %q", err, want)
				}
				ds, err := l.Decisions()
				if err != nil || len(ds) != 0 {
					t.Errorf("Decisions = %+v, %v; want no rows", ds, err)
				}
			},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.run(t, openTestLedger(t))
		})
	}
}

// TestDecisionsOldReadOnlyDetails: a read-only v4 ledger without a decisions
// table and a v5 ledger without the open column read decisions without error or
// write; the v5 row comes back with an empty details text.
func TestDecisionsOldReadOnlyDetails(t *testing.T) {
	path := writeV4Ledger(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	l, err := OpenReadOnly(path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v4: %v", err)
	}
	got, err := l.Decisions()
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("Decisions on v4 = %v, %v; want an empty slice and no error", got, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("the v4 ledger file changed after a read-only open")
	}

	v5Path := filepath.Join(t.TempDir(), "v5-no-open.db")
	if err := os.WriteFile(v5Path, before, 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", v5Path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Exec(`
		CREATE TABLE decisions (
		 id INTEGER PRIMARY KEY AUTOINCREMENT,
		 time TEXT NOT NULL,
		 question TEXT NOT NULL,
		 answer TEXT NOT NULL,
		 decided_by TEXT NOT NULL,
		 why TEXT NOT NULL DEFAULT ''
		);
		INSERT INTO decisions (time, question, answer, decided_by, why)
		 VALUES ('2026-01-02T10:00:00Z', 'Old?', 'Yes.', 'user', '');
		PRAGMA user_version=5;
	`); err != nil {
		raw.Close()
		t.Fatal(err)
	}
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	seeded, err := os.ReadFile(v5Path)
	if err != nil {
		t.Fatal(err)
	}
	l, err = OpenReadOnly(v5Path)
	if err != nil {
		t.Fatalf("OpenReadOnly on v5 without open: %v", err)
	}
	got, err = l.Decisions()
	if err != nil || len(got) != 1 {
		t.Fatalf("Decisions on v5 without open = %+v, %v; want one row", got, err)
	}
	d := got[0]
	if d.Open || !d.AnsweredAt.IsZero() || d.Details != "" {
		t.Errorf("row = %+v; want Open false, zero AnsweredAt and empty Details", d)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	after, err = os.ReadFile(v5Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(seeded, after) {
		t.Fatal("the v5 ledger file changed after a read-only open")
	}
}
