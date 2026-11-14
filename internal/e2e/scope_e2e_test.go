package e2e_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestRunScopeViolationFixedLands runs the real binary path with a scope: the
// worker writes a file outside it, the gate catches that before landing, the
// one fix prompt names the file, the worker removes it, and the task lands
// with only the in-scope change.
func TestRunScopeViolationFixedLands(t *testing.T) {
	testenv.TempDir(t)
	skipUnlessTools(t)
	bin := buildBinary(t)
	repo := newFixture(t, "grep -qx done feature.txt")
	f := &fakeHerdr{t: t, repo: repo, bin: bin, launch: "done", fix: "done", stray: "tally/db.py", restore: "tally/db.py"}

	id, err := newApp(t, f).Run(context.Background(), repo, flow.Request{
		Title:   "add feature.txt",
		Prompt:  "write feature.txt containing done",
		Harness: "claude",
		Scope:   []string{"feature.txt"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	// Only the in-scope file landed; the stray file never reached main.
	if got := git(t, repo, "show", "main:feature.txt"); got != "done" {
		t.Errorf("feature.txt on main = %q, want done", got)
	}
	if exec.Command("git", "-C", repo, "cat-file", "-e", "main:tally/db.py").Run() == nil {
		t.Error("tally/db.py landed on main; it is outside the scope")
	}

	// Exactly one fix prompt, and it names the offending file.
	if len(f.prompts) != 1 {
		t.Fatalf("fix prompts = %d, want exactly one", len(f.prompts))
	}
	if !strings.Contains(f.prompts[0], "tally/db.py") {
		t.Errorf("fix prompt does not name tally/db.py: %q", f.prompts[0])
	}

	// The ledger shows the scope failure, the pass after the fix, and the land.
	l := openLedger(t, repo)
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var scopeFails, passes, merges int
	for _, e := range events {
		switch {
		case e.Kind == "test" && e.Line == "scope: fail: tally/db.py":
			scopeFails++
		case e.Kind == "test" && e.Line == "pass: grep -qx done feature.txt":
			passes++
		case e.Kind == "merge":
			merges++
		}
	}
	if scopeFails != 1 || passes != 1 || merges != 1 {
		t.Errorf("events: %d scope failures, %d passes, %d merges; want 1, 1, 1\n%+v", scopeFails, passes, merges, events)
	}
}
