package flow

import (
	"context"
	"strings"
	"testing"
)

// wantStateRule is the state rule written out in full for promptAgent's exe and
// id, independent of stateRule's code.
const wantStateRule = "to read this task's state, use anjir2 commands, such as '/bin/anjir2' show T-7. the one exception to reading files elsewhere: never open, create or change a file in the repository's main checkout (the first directory git worktree list prints), above all under its .anjir2/ folder. a file opened there by hand can be created, and a new file in the main checkout stops the landing."

// wantStrayHint is the stop-line hint written out in full, independent of
// strayStateHint.
const wantStrayHint = " (a possible cause, not a certainty: an agent may have opened a path in the main checkout's .anjir2/ by hand; check what made the file before removing it)"

// TestStateRuleInEveryLaunchPrompt: every prompt the flow launches a seat with
// carries the state rule once, right after the scratch rule.
func TestStateRuleInEveryLaunchPrompt(t *testing.T) {
	a := promptAgent("/bin/anjir2", "T-7")
	if got := stateRule(a.exe, a.id); got != wantStateRule {
		t.Fatalf("stateRule = %q, want %q", got, wantStateRule)
	}
	for name, p := range map[string]string{
		"worker": workerPrompt("", textRule, "do x", a, nil),
		"hand":   HandWriterRules(a.exe, a.id, a.dir, nil),
		"spec":   specPrompt("spec-writer", "", textRule, "do x", a, nil),
		"plan":   planPrompt("plan-writer", "", textRule, "do x", a, nil),
		"review": reviewerPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +"),
		"verify": verifyPrompt("", reviewTextRule, "do x", a, "main", nil, "a | 1 +", "found a bug"),
		"brief":  briefPrompt("", reviewTextRule, "do x", a, nil, "1. q"),
	} {
		if n := strings.Count(p, wantStateRule); n != 1 {
			t.Errorf("%s prompt holds the state rule %d times, want 1", name, n)
		}
		if !strings.Contains(p, scratchRule+"\n\n"+wantStateRule) {
			t.Errorf("%s prompt does not put the state rule right after the scratch rule", name)
		}
	}
}

// TestStopReasonNamesStrayState: a file under .anjir2/ other than project.toml
// adds the stray-state hint to the escalate line; any other file does not.
func TestStopReasonNamesStrayState(t *testing.T) {
	for _, tc := range []struct {
		files []string
		hint  bool
	}{
		{[]string{"a.txt", ".anjir2/state.db"}, true},
		{[]string{".anjir2/inbox/x"}, true},
		{[]string{".anjir2/project.toml"}, false},
		{[]string{"a.txt", "docs/.anjir2/x"}, false},
	} {
		got := stopReason(checkoutMoved{files: tc.files, dir: "/wt/T-1"})
		want := "the main checkout changed during the run: " + strings.Join(tc.files, ", ")
		if tc.hint {
			want += wantStrayHint
		}
		if got != want {
			t.Errorf("files %v: stopReason = %q, want %q", tc.files, got, want)
		}
	}
}

// TestCheckoutStrayStateStopNamesCause: a run stopped by a stray file under the
// main checkout's .anjir2/ records the hint in its escalate event.
func TestCheckoutStrayStateStopNamesCause(t *testing.T) {
	e := newEnv(t)
	e.herdr.onRun = e.workerReports("did the thing")
	e.git.dirtyFiles = dirtySeq([]string{".anjir2/state.db"})

	id, err := Run(context.Background(), e.deps, e.repo, e.project, Request{WriterTextRule: textRule, ReviewerTextRule: reviewTextRule, SpecTextRule: textRule, PlanTextRule: textRule, Title: "Fix x", Prompt: "fix x", Harness: "fake"})
	if err == nil {
		t.Fatal("Run: want the task stopped")
	}
	wantStatus(t, e.led, id, "stopped")
	esc := eventLines(t, e.led, id, "escalate")
	if len(esc) != 1 || !strings.HasPrefix(esc[0], "the main checkout changed during the run: .anjir2/state.db"+wantStrayHint) {
		t.Fatalf("escalate event = %v, want the stray-state hint", esc)
	}
	wantNotLanded(t, e)
}
