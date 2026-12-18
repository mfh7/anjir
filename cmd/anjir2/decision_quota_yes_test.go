package main

import (
	"database/sql"
	"encoding/json"
	"os"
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
		marks:        app.QuotaYesMarks,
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
// marks them as the yes for the quota, fix and size gates; the mark-only form
// marks an answer already stored, and every other shape or decider is refused
// before the ledger is touched.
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
	if want := "answered decision D-1\nmarked decision D-1 as the user's yes for --quota-ok, --fix-ok and --size-ok\n"; out != want {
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
	if want := "marked decision D-1 as the user's yes for --quota-ok, --fix-ok and --size-ok\n"; out != want {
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

// dropDecisionSettingsTable removes the settings table from dir's ledger, so
// the next settings read fails with a deterministic database error.
func dropDecisionSettingsTable(t *testing.T, dir string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(dir, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE settings"); err != nil {
		t.Fatalf("DROP TABLE settings: %v", err)
	}
}

// TestDecisionListShowsQuotaYesMark: text and JSON listings show the user's
// quota-yes mark beside a marked answer, with the answer words unchanged and
// the JSON keys preserved. Stray marks on delegate and open decisions do not
// show; no ledger prints no decisions, a mark read error fails the listing,
// --open reads no mark keys, and a read-only ledger lists without a write.
func TestDecisionListShowsQuotaYesMark(t *testing.T) {
	dir := t.TempDir()
	d := quotaYesDecisionDeps(dir)
	for _, args := range [][]string{
		{"add", "Marked?", "--open"},
		{"answer", "D-1", "B words", "--by", "user", "--quota-yes"},
		{"add", "Unmarked?", "plain", "--by", "user"},
		{"add", "Delegate?", "--open"},
		{"answer", "D-3", "yes", "--by", "delegate"},
		{"add", "Open?", "--open"},
		{"add", "Wrong mark?", "other", "--by", "user"},
	} {
		if _, err := runDecisionWith(t, d, args...); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
	}
	l := decisionQuotaYesLedger(t, dir)
	for key, value := range map[string]string{
		"quota-yes.D-3": "user",
		"quota-yes.D-4": "user",
		"quota-yes.D-5": "delegate",
	} {
		if err := l.SetSetting(key, value); err != nil {
			t.Fatalf("SetSetting %s: %v", key, err)
		}
	}

	out, err := runDecisionWith(t, d, "ls")
	if err != nil {
		t.Fatalf("ls: %v", err)
	}
	if n := strings.Count(out, "  quota-yes: yes\n"); n != 1 {
		t.Fatalf("text listing has %d mark lines, want 1:\n%s", n, out)
	}
	if !strings.Contains(out, "  Marked?\n  B words\n  quota-yes: yes\n") {
		t.Fatalf("text listing does not show the mark after the verbatim answer:\n%s", out)
	}
	for _, unmarked := range []string{"Unmarked?", "Delegate?", "Open?", "Wrong mark?"} {
		for _, block := range strings.Split(strings.TrimSuffix(out, "\n"), "\n\n") {
			if strings.Contains(block, unmarked) && strings.Contains(block, "quota-yes") {
				t.Errorf("unmarked decision %q shows a mark:\n%s", unmarked, block)
			}
		}
	}
	if !strings.Contains(out, "  plain\n") || !strings.Contains(out, "  other\n") {
		t.Errorf("text listing changed an answer:\n%s", out)
	}

	js, err := runDecisionWith(t, d, "ls", "--json")
	if err != nil {
		t.Fatalf("ls --json: %v", err)
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(js), &rows); err != nil || len(rows) != 5 {
		t.Fatalf("ls --json = %q, %v; want five rows", js, err)
	}
	existing := []string{"id", "time", "question", "answer", "decided_by", "why", "open", "answered_at"}
	allowed := map[string]bool{"quota_yes": true}
	for _, key := range existing {
		allowed[key] = true
	}
	for i, row := range rows {
		for key := range row {
			if !allowed[key] {
				t.Errorf("row %d has unexpected JSON key %q: %v", i, key, row)
			}
		}
		for _, key := range existing {
			if _, ok := row[key]; !ok {
				t.Errorf("row %d lacks existing JSON key %q: %v", i, key, row)
			}
		}
	}
	if rows[0]["answer"] != "B words" || rows[1]["answer"] != "plain" || rows[4]["answer"] != "other" {
		t.Errorf("JSON answers changed: %v", rows)
	}
	if got, ok := rows[0]["quota_yes"].(bool); !ok || !got {
		t.Errorf("marked row quota_yes = %v, want true", rows[0]["quota_yes"])
	}
	for i := 1; i < len(rows); i++ {
		if got, ok := rows[i]["quota_yes"]; ok && got != false {
			t.Errorf("unmarked row %d quota_yes = %v, want absent or false", i, got)
		}
	}

	t.Run("no ledger prints no decisions and creates none", func(t *testing.T) {
		empty := t.TempDir()
		out, err := runDecisionWith(t, quotaYesDecisionDeps(empty), "ls")
		if err != nil || out != "no decisions recorded\n" {
			t.Fatalf("ls without ledger = %q, %v; want no decisions recorded", out, err)
		}
		if _, err := os.Stat(filepath.Join(empty, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
			t.Fatalf("listing created a ledger: %v", err)
		}
	})

	t.Run("open listing reads no mark keys", func(t *testing.T) {
		repo := t.TempDir()
		od := quotaYesDecisionDeps(repo)
		for _, args := range [][]string{
			{"add", "Open only?", "--open"},
			{"add", "Answered?", "b", "--by", "user"},
		} {
			if _, err := runDecisionWith(t, od, args...); err != nil {
				t.Fatalf("%v: %v", args, err)
			}
		}
		dropDecisionSettingsTable(t, repo)
		out, err := runDecisionWith(t, od, "ls", "--open")
		if err != nil || !strings.Contains(out, "Open only?") || strings.Contains(out, "Answered?") {
			t.Fatalf("ls --open = %q, %v; want only the open decision", out, err)
		}
		if _, err := runDecisionWith(t, od, "ls"); err == nil || !strings.Contains(err.Error(), "settings") {
			t.Fatalf("ls error = %v, want the settings read error", err)
		}
	})

	t.Run("a read-only ledger lists with its mark", func(t *testing.T) {
		repo := t.TempDir()
		a := app.New(app.Opts{Herdr: failingHerdr{}})
		id, err := a.AddDecision(repo, "Marked?", "B words", "user", "")
		if err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		if err := a.MarkQuotaYes(repo, id); err != nil {
			t.Fatalf("MarkQuotaYes: %v", err)
		}
		path := filepath.Join(repo, ".anjir2", "ledger.db")
		db, err := sql.Open("sqlite", path)
		if err != nil {
			t.Fatal(err)
		}
		for _, stmt := range []string{"PRAGMA wal_checkpoint(TRUNCATE)", "PRAGMA journal_mode=DELETE"} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatalf("%s: %v", stmt, err)
			}
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(path, 0o444); err != nil {
			t.Fatal(err)
		}
		ledgerDir := filepath.Join(repo, ".anjir2")
		if err := os.Chmod(ledgerDir, 0o555); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(ledgerDir, 0o755)
		defer os.Chmod(path, 0o644)

		rd := quotaYesDecisionDeps(repo)
		out, err := runDecisionWith(t, rd, "ls")
		if err != nil || !strings.Contains(out, "  B words\n  quota-yes: yes\n") {
			t.Fatalf("ls on a read-only ledger = %q, %v; want the marked block", out, err)
		}
		js, err := runDecisionWith(t, rd, "ls", "--json")
		if err != nil || !strings.Contains(js, `"quota_yes": true`) {
			t.Fatalf("ls --json on a read-only ledger = %q, %v; want quota_yes", js, err)
		}
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(before) != string(after) {
			t.Fatal("the ledger changed after a read-only listing")
		}
	})
}
