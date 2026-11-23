package app_test

import (
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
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
