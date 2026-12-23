package app_test

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// TestShowBriefRounds: a working task whose goal has two blocked rounds prints
// the round line once, on a line of its own after the diffstat; a task without
// a blocked round prints none.
func TestShowBriefRounds(t *testing.T) {
	isolateSessions(t)
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	a := app.New(app.Opts{})
	if _, err := a.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	commitAll(t, repo, "config")

	l := openLedger(t, repo)
	for i := 0; i < 2; i++ {
		id, err := l.NewTask("Goal", "one-shot", "")
		if err != nil {
			t.Fatal(err)
		}
		if err := l.SetStatus(id, "stopped"); err != nil {
			t.Fatal(err)
		}
		if err := l.AddEvent(id, "verdict", "brief: blocking: no timeout named"); err != nil {
			t.Fatal(err)
		}
	}
	working, err := l.NewTask("Goal", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(working, "working"); err != nil {
		t.Fatal(err)
	}
	other, err := l.NewTask("Other", "one-shot", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetStatus(other, "working"); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Show(repo, working, &out); err != nil {
		t.Fatalf("Show: %v", err)
	}
	text := out.String()
	const line = "Brief rounds: 2 blocked brief rounds on this goal: T-1, T-2; the next one needs a yes"
	if got := strings.Count(text, line); got != 1 {
		t.Fatalf("Show printed the brief rounds line %d times, want 1:\n%s", got, text)
	}
	// The task has no branch, so the diffstat ends without a newline and the
	// brief line must start on its own.
	want := "unavailable (no branch recorded)\n" + line + "\n"
	if !strings.Contains(text, want) {
		t.Errorf("Show lacks %q:\n%s", want, text)
	}

	var otherOut bytes.Buffer
	if err := a.Show(repo, other, &otherOut); err != nil {
		t.Fatalf("Show other: %v", err)
	}
	if strings.Contains(otherOut.String(), "Brief rounds:") {
		t.Errorf("Show of a task without blocked rounds printed the line:\n%s", otherOut.String())
	}
}
