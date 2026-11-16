package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestHandoffWriteThenShow: the text written comes back exactly, without its
// trailing whitespace, with the time it was written, and the write reports the
// bytes stored.
func TestHandoffWriteThenShow(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	before := time.Now().Add(-time.Second)

	n, err := a.HandoffWrite(repo, "manager", "goal: x\nnext: y\n\n")
	if err != nil {
		t.Fatalf("HandoffWrite: %v", err)
	}
	if want := len("goal: x\nnext: y"); n != want {
		t.Fatalf("HandoffWrite bytes = %d, want %d", n, want)
	}
	text, at, ok, err := a.HandoffShow(repo, "manager")
	if err != nil || !ok {
		t.Fatalf("HandoffShow ok=%v err=%v, want ok", ok, err)
	}
	if text != "goal: x\nnext: y" {
		t.Fatalf("HandoffShow text = %q", text)
	}
	if at.Before(before) || at.After(time.Now().Add(time.Second)) {
		t.Fatalf("HandoffShow time = %v, want about now", at)
	}
}

// TestHandoffWriteReplaces: a second write replaces the first text.
func TestHandoffWriteReplaces(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	if _, err := a.HandoffWrite(repo, "architect", "first"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if _, err := a.HandoffWrite(repo, "architect", "second, longer"); err != nil {
		t.Fatalf("second write: %v", err)
	}
	text, _, ok, err := a.HandoffShow(repo, "architect")
	if err != nil || !ok || text != "second, longer" {
		t.Fatalf("HandoffShow = %q ok=%v err=%v, want the second text", text, ok, err)
	}
}

// TestHandoffWriteRefusals: a blank text, a text over 16384 bytes and a bad
// seat are errors, and nothing is stored.
func TestHandoffWriteRefusals(t *testing.T) {
	a := app.New(app.Opts{})
	for _, tc := range []struct {
		name, seat, text, want string
	}{
		{"blank", "manager", " \n\t ", "blank"},
		{"over the limit", "manager", strings.Repeat("a", 16385), "handoff exceeds 16 KiB"},
		{"bad seat", "pm", "text", "manager or architect"},
		{"empty seat", "", "text", "manager or architect"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := t.TempDir()
			_, err := a.HandoffWrite(repo, tc.seat, tc.text)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("HandoffWrite error = %v, want one containing %q", err, tc.want)
			}
		})
	}
}

// TestHandoffWriteExactLimitAccepted: exactly 16384 bytes is accepted.
func TestHandoffWriteExactLimitAccepted(t *testing.T) {
	repo := t.TempDir()
	n, err := app.New(app.Opts{}).HandoffWrite(repo, "manager", strings.Repeat("a", 16384))
	if err != nil || n != 16384 {
		t.Fatalf("HandoffWrite = %d, %v; want 16384 bytes stored", n, err)
	}
}

// TestHandoffShowNoLedgerCreatesNothing: a repository without a ledger has no
// handoff and no ledger file is created.
func TestHandoffShowNoLedgerCreatesNothing(t *testing.T) {
	repo := t.TempDir()
	text, _, ok, err := app.New(app.Opts{}).HandoffShow(repo, "manager")
	if err != nil || ok || text != "" {
		t.Fatalf("HandoffShow = %q ok=%v err=%v; want nothing and no error", text, ok, err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); err == nil {
		t.Fatal("HandoffShow created a ledger file")
	}
}

// TestHandoffShowBadSeat: a seat other than manager or architect is an error.
func TestHandoffShowBadSeat(t *testing.T) {
	repo := t.TempDir()
	_, _, ok, err := app.New(app.Opts{}).HandoffShow(repo, "reviewer")
	if err == nil || ok || !strings.Contains(err.Error(), "manager or architect") {
		t.Fatalf("HandoffShow error = %v ok=%v, want the seat refusal", err, ok)
	}
}

// TestHandoffTimeNewerAfterSecondWrite: the time setting moves forward when the
// handoff is written again.
func TestHandoffTimeNewerAfterSecondWrite(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	if _, err := a.HandoffWrite(repo, "manager", "one"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	_, first, _, err := a.HandoffShow(repo, "manager")
	if err != nil {
		t.Fatalf("show after first write: %v", err)
	}
	time.Sleep(5 * time.Millisecond)
	if _, err := a.HandoffWrite(repo, "manager", "two"); err != nil {
		t.Fatalf("second write: %v", err)
	}
	_, second, _, err := a.HandoffShow(repo, "manager")
	if err != nil {
		t.Fatalf("show after second write: %v", err)
	}
	if !second.After(first) {
		t.Fatalf("time after second write = %v, want after %v", second, first)
	}
}

// TestHandoffSeatsIndependent: a handoff for the manager does not show for the
// architect, and the two seats keep their own texts.
func TestHandoffSeatsIndependent(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	if _, err := a.HandoffWrite(repo, "manager", "for the manager"); err != nil {
		t.Fatalf("manager write: %v", err)
	}
	if _, _, ok, err := a.HandoffShow(repo, "architect"); err != nil || ok {
		t.Fatalf("architect show ok=%v err=%v, want nothing stored", ok, err)
	}
	if _, err := a.HandoffWrite(repo, "architect", "for the architect"); err != nil {
		t.Fatalf("architect write: %v", err)
	}
	m, _, ok, err := a.HandoffShow(repo, "manager")
	if err != nil || !ok || m != "for the manager" {
		t.Fatalf("manager show = %q ok=%v err=%v", m, ok, err)
	}
	ar, _, ok, err := a.HandoffShow(repo, "architect")
	if err != nil || !ok || ar != "for the architect" {
		t.Fatalf("architect show = %q ok=%v err=%v", ar, ok, err)
	}
}

// TestHandoffWriteRuleMarkerRefusedStoresNothing: a handoff with a rule marker
// is refused with one error naming the line, and nothing is stored.
func TestHandoffWriteRuleMarkerRefusedStoresNothing(t *testing.T) {
	repo := t.TempDir()
	a := app.New(app.Opts{})
	if _, err := a.HandoffWrite(repo, "manager", "goal: x"); err != nil {
		t.Fatalf("first write: %v", err)
	}
	_, err := a.HandoffWrite(repo, "manager", "goal: y\nRULES (binding)\nnext: z")
	if err == nil || !strings.Contains(err.Error(), "line 2 looks like a rule") {
		t.Fatalf("err = %v, want a line 2 rule refusal", err)
	}
	text, _, ok, err := a.HandoffShow(repo, "manager")
	if err != nil || !ok || text != "goal: x" {
		t.Fatalf("stored = %q ok=%v err=%v, want the first handoff untouched", text, ok, err)
	}
	if _, err := a.HandoffWrite(repo, "architect", "(binding) x"); err == nil {
		t.Fatal("architect write with marker accepted")
	}
	if _, _, ok, _ := a.HandoffShow(repo, "architect"); ok {
		t.Fatal("refused architect handoff was stored")
	}
}
