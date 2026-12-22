package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestStatusRejectsArguments(t *testing.T) {
	if err := cmdStatus(nil, []string{"x"}); err == nil || !strings.Contains(err.Error(), usageStatus) {
		t.Errorf("cmdStatus with an argument = %v", err)
	}
	if _, ok := commands["status"]; !ok {
		t.Error("status is not a registered command")
	}
	if !strings.Contains(usage, "\n  status ") || !strings.Contains(usage, "seat.<writer seat>.model.<one-shot|reviewed|spec>") {
		t.Error("usage text lacks status or the tier key")
	}
	if !strings.Contains(usage, "status [--seat manager|architect]") {
		t.Error("usage text lacks the --seat form")
	}
}

// TestStatusSeatArguments: --seat manager is the manager seat; --seat architect
// is the architect; no argument returns the empty seat, so the caller resolves
// the pane default; every other form is refused with the usage line.
func TestStatusSeatArguments(t *testing.T) {
	ok := []struct {
		args []string
		want string
	}{
		{nil, ""},
		{[]string{"--seat", "manager"}, "manager"},
		{[]string{"--seat", "architect"}, "architect"},
	}
	for _, c := range ok {
		got, err := statusSeat(c.args)
		if err != nil || got != c.want {
			t.Errorf("statusSeat(%q) = %q, %v; want %q", c.args, got, err, c.want)
		}
	}
	refused := [][]string{
		{"--seat", "code-writer"},
		{"--seat"},
		{"--seat", "architect", "x"},
		{"--seat", "architect", "--seat", "manager"},
		{"--seat=architect"},
		{"x"},
	}
	for _, args := range refused {
		if got, err := statusSeat(args); err == nil || err.Error() != usageStatus {
			t.Errorf("statusSeat(%q) = %q, %v; want usage refusal", args, got, err)
		}
	}
}

// TestStatusCommandPicksPaneSeat runs cmdStatus itself: with no --seat it shows
// the seat of HERDR_PANE_ID (the architect in the architect pane), an explicit
// --seat manager wins there, and a broken ledger is an error with no output.
func TestStatusCommandPicksPaneSeat(t *testing.T) {
	repo := initRepo(t)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("manager.pane", "m1"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetSetting("architect.pane", "a1"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(repo)
	t.Setenv("HERDR_PANE_ID", "a1")

	var runErr error
	out := captureStdout(t, func() { runErr = cmdStatus(nil, nil) })
	if runErr != nil {
		t.Fatalf("cmdStatus(nil, nil): %v", runErr)
	}
	if !strings.HasPrefix(out, "anjir2 status for the architect seat\n") {
		t.Errorf("cmdStatus in the architect pane:\n%s", out)
	}

	out = captureStdout(t, func() { runErr = cmdStatus(nil, []string{"--seat", "manager"}) })
	if runErr != nil {
		t.Fatalf("cmdStatus --seat manager: %v", runErr)
	}
	if !strings.HasPrefix(out, "anjir2 status for the manager seat\n") || strings.Contains(out, "anjir2 status for the architect seat") {
		t.Errorf("cmdStatus --seat manager in the architect pane:\n%s", out)
	}

	broken := initRepo(t)
	if err := os.MkdirAll(filepath.Join(broken, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(broken, ".anjir2", "ledger.db"), []byte("not a database\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(broken)
	t.Setenv("HERDR_PANE_ID", "a1")
	out = captureStdout(t, func() { runErr = cmdStatus(nil, nil) })
	if runErr == nil || !strings.Contains(runErr.Error(), "read ledger schema") {
		t.Errorf("cmdStatus with a broken ledger: err = %v, want read ledger schema", runErr)
	}
	if out != "" {
		t.Errorf("cmdStatus with a broken ledger printed %q", out)
	}
}
