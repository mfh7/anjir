package app_test

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMarkQuotaYes: the mark is kept for an answered decision of the user, a
// second mark changes nothing, and a missing, open or delegate-answered
// decision is refused with its own text and no setting.
func TestMarkQuotaYes(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	id, err := a.AddDecision(repo, "Launch under the ask line?", "B", "user", "")
	if err != nil {
		t.Fatalf("AddDecision: %v", err)
	}

	if err := a.MarkQuotaYes(repo, id); err != nil {
		t.Fatalf("MarkQuotaYes: %v", err)
	}
	if v, ok := settingOfRepo(t, repo, "quota-yes.D-1"); !ok || v != "user" {
		t.Fatalf("quota-yes.D-1 = %q, %v; want %q", v, ok, "user")
	}

	if err := a.MarkQuotaYes(repo, id); err != nil {
		t.Errorf("second MarkQuotaYes: %v; want no error", err)
	}
	if v, ok := settingOfRepo(t, repo, "quota-yes.D-1"); !ok || v != "user" {
		t.Errorf("quota-yes.D-1 after a second mark = %q, %v; want %q", v, ok, "user")
	}

	if err := a.MarkQuotaYes(repo, 9); err == nil || err.Error() != "D-9 does not exist" {
		t.Errorf("missing decision error = %v, want D-9 does not exist", err)
	}

	if _, err := openLedger(t, repo).AddOpenDecision("Still open?", ""); err != nil {
		t.Fatal(err)
	}
	if err := a.MarkQuotaYes(repo, 2); err == nil || err.Error() != "D-2 is not answered yet" {
		t.Errorf("open decision error = %v, want D-2 is not answered yet", err)
	}
	if _, ok, err := openLedger(t, repo).Setting("quota-yes.D-2"); err != nil || ok {
		t.Errorf("quota-yes.D-2 = %v, %v; want no setting", ok, err)
	}

	if _, err := a.AddDecision(repo, "Answered elsewhere?", "yes", "delegate", ""); err != nil {
		t.Fatalf("AddDecision: %v", err)
	}
	if err := a.MarkQuotaYes(repo, 3); err == nil || err.Error() != "D-3 was answered by delegate; --quota-yes marks only the user's own answer" {
		t.Errorf("delegate decision error = %v, want the delegate text", err)
	}
	if _, ok, err := openLedger(t, repo).Setting("quota-yes.D-3"); err != nil || ok {
		t.Errorf("quota-yes.D-3 = %v, %v; want no setting", ok, err)
	}
}

// dropSettingsTable removes the settings table from repo's ledger, so the next
// settings read fails with a deterministic database error.
func dropSettingsTable(t *testing.T, repo string) {
	t.Helper()
	db, err := sql.Open("sqlite", filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE settings"); err != nil {
		t.Fatalf("DROP TABLE settings: %v", err)
	}
}

// TestDecisionBlocksQuotaYesMark: the mark lookup reads only answered user
// decisions, in chunks, and the renderer adds the mark line beside the answer
// without changing it. A missing ledger has no marks, and a settings read error
// fails the lookup and refuses the fix and size gates.
func TestDecisionBlocksQuotaYesMark(t *testing.T) {
	t.Run("a missing ledger has no marks", func(t *testing.T) {
		repo := t.TempDir()
		ds, err := app.New(app.Opts{}).Decisions(repo)
		if err != nil || len(ds) != 0 {
			t.Fatalf("Decisions = %+v, %v; want none", ds, err)
		}
		marks, err := app.QuotaYesMarks(repo, ds)
		if err != nil || len(marks) != 0 {
			t.Fatalf("QuotaYesMarks = %+v, %v; want no marks", marks, err)
		}
		if app.DecisionBlocks(ds) != "" || app.DecisionBlocksWithMarks(ds, marks) != "" {
			t.Fatalf("blocks for no decisions are not empty")
		}
		if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(err) {
			t.Fatalf("listing created a ledger: %v", err)
		}
	})

	t.Run("marked and unmarked blocks", func(t *testing.T) {
		repo := t.TempDir()
		l := openLedger(t, repo)
		for _, d := range []struct{ q, a, by string }{
			{"First?", "B", "user"},
			{"Second?", "plain", "user"},
			{"Third?", "yes", "delegate"},
		} {
			if _, err := l.AddDecision(d.q, d.a, d.by, ""); err != nil {
				t.Fatalf("AddDecision: %v", err)
			}
		}
		if _, err := l.AddOpenDecision("Fourth?", ""); err != nil {
			t.Fatalf("AddOpenDecision: %v", err)
		}
		if _, err := l.AddDecision("Fifth?", "other mark", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		for key, value := range map[string]string{
			"quota-yes.D-1": "user",
			"quota-yes.D-3": "user",
			"quota-yes.D-4": "user",
			"quota-yes.D-5": "delegate",
		} {
			if err := l.SetSetting(key, value); err != nil {
				t.Fatalf("SetSetting %s: %v", key, err)
			}
		}
		ds, err := app.New(app.Opts{}).Decisions(repo)
		if err != nil || len(ds) != 5 {
			t.Fatalf("Decisions = %+v, %v; want five", ds, err)
		}
		marks, err := app.QuotaYesMarks(repo, ds)
		if err != nil {
			t.Fatalf("QuotaYesMarks: %v", err)
		}
		if len(marks) != 1 || !marks[1] {
			t.Fatalf("marks = %+v, want only D-1", marks)
		}
		plain := app.DecisionBlocks(ds)
		marked := app.DecisionBlocksWithMarks(ds, marks)
		if strings.Contains(plain, "quota-yes") {
			t.Fatalf("unmarked blocks show a mark:\n%s", plain)
		}
		if n := strings.Count(marked, "  quota-yes: yes\n"); n != 1 {
			t.Fatalf("marked blocks have %d mark lines, want 1:\n%s", n, marked)
		}
		if !strings.Contains(marked, "  B\n  quota-yes: yes\n") {
			t.Fatalf("marked blocks do not show the mark after the verbatim answer:\n%s", marked)
		}
		if got := strings.Replace(marked, "  B\n  quota-yes: yes\n", "  B\n", 1); got != plain {
			t.Fatalf("removing the mark line changes the other blocks:\ngot:\n%s\nwant:\n%s", got, plain)
		}
	})

	t.Run("the third chunk still shows its mark", func(t *testing.T) {
		repo := t.TempDir()
		l := openLedger(t, repo)
		for i := 0; i < 1001; i++ {
			if _, err := l.AddDecision("Q", "b", "user", ""); err != nil {
				t.Fatalf("AddDecision %d: %v", i+1, err)
			}
		}
		if err := l.SetSetting("quota-yes.D-1001", "user"); err != nil {
			t.Fatalf("SetSetting: %v", err)
		}
		ds, err := app.New(app.Opts{}).Decisions(repo)
		if err != nil || len(ds) != 1001 {
			t.Fatalf("Decisions = %d, %v; want 1001", len(ds), err)
		}
		marks, err := app.QuotaYesMarks(repo, ds)
		if err != nil || len(marks) != 1 || !marks[1001] {
			t.Fatalf("QuotaYesMarks = %+v, %v; want only D-1001", marks, err)
		}
		blocks := app.DecisionBlocksWithMarks(ds, marks)
		if n := strings.Count(blocks, "  quota-yes: yes\n"); n != 1 {
			t.Fatalf("marked blocks have %d mark lines, want 1", n)
		}
		found := false
		for _, block := range strings.Split(blocks, "\n\n") {
			if strings.HasPrefix(block, "D-1001  ") {
				found = strings.Contains(block, "  quota-yes: yes\n")
			}
		}
		if !found {
			t.Fatal("the block of D-1001 does not show its mark")
		}
	})

	t.Run("a settings read error fails the listing", func(t *testing.T) {
		repo := t.TempDir()
		l := openLedger(t, repo)
		if _, err := l.AddDecision("Q", "b", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		dropSettingsTable(t, repo)
		ds, err := app.New(app.Opts{}).Decisions(repo)
		if err != nil || len(ds) != 1 {
			t.Fatalf("Decisions = %+v, %v; want one", ds, err)
		}
		if _, err := app.QuotaYesMarks(repo, ds); err == nil || !strings.Contains(err.Error(), "settings") {
			t.Fatalf("QuotaYesMarks error = %v, want the settings read error", err)
		}
	})

	t.Run("a settings read error refuses the fix gate", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierReviewed)
		addVerifyStop(t, repo, id)
		a, _ := fixContinueOn(t, repo, "D-1")
		if _, err := a.AddDecision(repo, fixStopQuestion, "b", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		dropSettingsTable(t, repo)
		var out bytes.Buffer
		err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out)
		if err == nil || !strings.Contains(err.Error(), "settings") || out.Len() != 0 {
			t.Fatalf("Continue = %v, printed %q; want the settings read error and no plan", err, out.String())
		}
	})

	t.Run("a settings read error refuses the size gate", func(t *testing.T) {
		testenv.TempDir(t)
		repo, id := quotaSeed(t, flow.TierOneShot)
		addSizeStop(t, repo, id)
		a := sizeContinueOn(t, repo, "D-1")
		if _, err := a.AddDecision(repo, sizeStopQuestion, "b", "user", ""); err != nil {
			t.Fatalf("AddDecision: %v", err)
		}
		dropSettingsTable(t, repo)
		var out bytes.Buffer
		err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out)
		if err == nil || !strings.Contains(err.Error(), "settings") || out.Len() != 0 {
			t.Fatalf("Continue = %v, printed %q; want the settings read error and no plan", err, out.String())
		}
	})
}
