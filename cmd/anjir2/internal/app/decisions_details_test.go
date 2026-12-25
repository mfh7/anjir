package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestAddOpenDecisionWithSpecNotice pins AddOpenDecisionWithSpec: the details
// reach the ledger row, the task link is written, and both notices carry the
// question only; the old AddOpenDecisionWithOption stores no details.
func TestAddOpenDecisionWithSpecNotice(t *testing.T) {
	u, arch := &fakeUserNotifier{}, &noticeSender{}
	useUserNotifier(t, u, arch)
	repo := filepath.Join(t.TempDir(), "myrepo")

	l := mustLedger(t, repo)
	taskID, err := l.NewTask("A task", "reviewed", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(taskID, "stopped"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting(architectPaneKey, "arch-pane"); err != nil {
		t.Fatal(err)
	}

	q := "please log in\nto the portal " + strings.Repeat("x", 300)
	details := "(a) yes " + strings.Repeat("d", 400) + "\n(b) no"
	id, err := New(Opts{}).AddOpenDecisionWithSpec(repo, OpenDecisionSpec{Question: q, Details: details, Why: "because", YesOption: "", Task: taskID})
	if err != nil || id != 1 {
		t.Fatalf("id %d err %v", id, err)
	}
	ds, err := l.Decisions()
	if err != nil || len(ds) != 1 || ds[0].Details != details {
		t.Fatalf("decisions = %+v, %v; want the details stored", ds, err)
	}
	if v, ok := settingOf(t, repo, decisionTaskKey(1)); !ok || v != taskID {
		t.Errorf("decision.task.D-1 = %q, %v; want %q", v, ok, taskID)
	}
	if len(u.calls) != 1 {
		t.Fatalf("notifications = %d, want 1", len(u.calls))
	}
	line := "please log in to the portal " + strings.Repeat("x", 200-len("please log in to the portal "))
	if want := line + ` (answer: anjir2 decision answer D-1 "<answer>")`; u.calls[0].body != want {
		t.Errorf("body = %q, want %q", u.calls[0].body, want)
	}
	if len(arch.calls) != 1 || !strings.HasPrefix(arch.calls[0].text, "decision D-1 open: please log in to the portal x") {
		t.Errorf("architect calls = %+v", arch.calls)
	}
	if strings.Contains(arch.calls[0].text, "dddd") {
		t.Errorf("architect line carries details: %q", arch.calls[0].text)
	}
	if got := []rune(strings.TrimPrefix(arch.calls[0].text, "decision D-1 open: ")); len(got) != 200 {
		t.Errorf("architect line question = %d runes, want the 200 cut", len(got))
	}

	old, err := New(Opts{}).AddOpenDecisionWithOption(repo, "Old?", "", "a")
	if err != nil || old != 2 {
		t.Fatalf("AddOpenDecisionWithOption = %d, %v", old, err)
	}
	if v, ok := settingOf(t, repo, ledger.DetailsKey(2)); ok {
		t.Errorf("decision.details.D-2 = %q; want no setting", v)
	}
}
