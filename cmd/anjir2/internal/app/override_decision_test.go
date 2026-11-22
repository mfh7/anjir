package app

import (
	"bytes"
	"context"
	"database/sql"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestNamesOverCap: the waiver check accepts the flag name and the plain
// words, and nothing else that merely mentions a cap.
func TestNamesOverCap(t *testing.T) {
	tests := []struct {
		name, answer string
		want         bool
	}{
		{"flag name", "keep the lane: --reviewer-over-cap", true},
		{"plain words", "keep the reviewer over cap", true},
		{"other cap talk", "the cap is 300 lines", false},
		{"empty", "", false},
	}
	for _, tc := range tests {
		if got := namesOverCap(tc.answer); got != tc.want {
			t.Errorf("%s: namesOverCap(%q) = %v, want %v", tc.name, tc.answer, got, tc.want)
		}
	}
}

func TestContainsToken(t *testing.T) {
	tests := []struct {
		name, text, value string
		want              bool
	}{
		{"plain word", "use sonnet for this", "sonnet", true},
		{"case-insensitive", "Use SONNET.", "sonnet", true},
		{"text edge both sides", "sonnet", "sonnet", true},
		{"followed by punctuation", "model sonnet, effort high", "sonnet", true},
		{"dash after the value is a boundary", "model sonnet-5", "sonnet", true},
		{"followed by letters", "sonnets", "sonnet", false},
		{"preceded by letters", "gpt-sonnet", "sonnet", true}, // '-' is a boundary
		{"preceded by letter", "presonnet", "sonnet", false},
		{"preceded by digit", "5sonnet", "sonnet", false},
		{"followed by digit", "sonnet5", "sonnet", false},
		{"dashes and digits inside the value", "write with claude-fable-5-1 please", "claude-fable-5-1", true},
		{"value is a prefix of a longer model", "claude-fable-5-10", "claude-fable-5-1", false},
		{"slash and dot in the value", "model: openai/gpt-6.1-sol.", "openai/gpt-6.1-sol", true},
		{"second occurrence is whole", "sonnet-5 and sonnet", "sonnet", true},
		{"only longer occurrences", "sonnet5 and sonnets", "sonnet", false},
		{"empty value", "anything", "", false},
		{"empty text", "", "sonnet", false},
		{"unicode letter around", "ésonnet", "sonnet", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := containsToken(tc.text, tc.value); got != tc.want {
				t.Errorf("containsToken(%q, %q) = %v, want %v", tc.text, tc.value, got, tc.want)
			}
		})
	}
}

func TestParseDecisionID(t *testing.T) {
	for in, want := range map[string]int64{"D-12": 12, "d-3": 3, "7": 7, " D-1 ": 1} {
		if got, err := ParseDecisionID(in); err != nil || got != want {
			t.Errorf("ParseDecisionID(%q) = %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "D-", "D-x", "0", "-2", "D--1"} {
		if _, err := ParseDecisionID(in); err == nil {
			t.Errorf("ParseDecisionID(%q) accepted", in)
		}
	}
}

// overrideLedger is a ledger with decisions D-1 (open), D-2 (user, names the
// values), D-3 (architect, names nothing), D-4 (user, names the waiver).
func overrideLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(t.TempDir() + "/ledger.db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if _, err := l.AddOpenDecision("which model?", ""); err != nil { // D-1
		t.Fatal(err)
	}
	if _, err := l.AddDecision("q", "use claude with sonnet-5 at high, reviewer codex/gpt-6.1 low", "user", ""); err != nil { // D-2
		t.Fatal(err)
	}
	if _, err := l.AddDecision("q", "nothing about lanes", "architect", ""); err != nil { // D-3
		t.Fatal(err)
	}
	if _, err := l.AddDecision("q", "keep the reviewer over cap for this ticket: --reviewer-over-cap", "user", ""); err != nil { // D-4
		t.Fatal(err)
	}
	return l
}

func TestCheckOverrideDecision(t *testing.T) {
	l := overrideLedger(t)
	all := flow.Request{
		Harness: "claude", Model: "sonnet-5", Effort: "high",
		Reviewer: flow.Lane{Harness: "codex", Model: "codex/gpt-6.1", Effort: "low"},
	}
	tests := []struct {
		name     string
		req      flow.Request
		decision string
		wantID   int64
		wantErr  string
	}{
		{"no overrides needs nothing", flow.Request{}, "", 0, ""},
		{"no overrides ignores a bad decision", flow.Request{}, "D-99", 0, ""},
		{"harness alone", flow.Request{Harness: "claude"}, "", 0, "--model/--harness/--effort overrides need --decision D-n that names them (see: anjir2 decision add ... --by user); given: --harness"},
		{"blank effort still needs a decision", flow.Request{Effort: " "}, "", 0, "given: --effort"},
		{"blank reviewer effort still needs a decision", flow.Request{Reviewer: flow.Lane{Effort: "\t"}}, "", 0, "given: --reviewer-effort"},
		{"blank value cannot be named", flow.Request{Effort: " "}, "D-2", 0, "does not name --effort"},
		{"reviewed tier alone needs nothing", flow.Request{Tier: flow.TierReviewed, TierReason: "forced"}, "", 0, ""},
		{"model alone", flow.Request{Model: "x"}, "", 0, "given: --model"},
		{"effort alone", flow.Request{Effort: "high"}, "", 0, "given: --effort"},
		{"reviewer harness alone", flow.Request{Reviewer: flow.Lane{Harness: "codex"}}, "", 0, "given: --reviewer-harness"},
		{"reviewer model alone", flow.Request{Reviewer: flow.Lane{Model: "m"}}, "", 0, "given: --reviewer-model"},
		{"reviewer effort alone", flow.Request{Reviewer: flow.Lane{Effort: "low"}}, "", 0, "given: --reviewer-effort"},
		{"several named in the refusal", flow.Request{Model: "a", Effort: "b"}, "", 0, "given: --model, --effort"},
		{"all six with a valid decision", all, "D-2", 2, ""},
		{"bare number", flow.Request{Model: "sonnet-5"}, "2", 2, ""},
		{"architect may decide", flow.Request{}, "D-3", 0, ""},
		{"missing decision", flow.Request{Model: "sonnet-5"}, "D-99", 0, "decision D-99 does not exist"},
		{"open decision", flow.Request{Model: "sonnet-5"}, "D-1", 0, "decision D-1 is not answered yet"},
		{"value not named", flow.Request{Model: "opus-9"}, "D-2", 0, "decision D-2 does not name --model opus-9"},
		{"reviewer value not named", flow.Request{Reviewer: flow.Lane{Effort: "max"}}, "D-2", 0, "does not name --reviewer-effort max"},
		{"substring of a longer token", flow.Request{Model: "sonne"}, "D-2", 0, "does not name --model sonne"},
		{"architect answer names nothing", flow.Request{Model: "sonnet-5"}, "D-3", 0, "does not name --model sonnet-5"},
		{"not a decision id", flow.Request{Model: "x"}, "abc", 0, "not a decision id"},
		{"waiver alone with a decision that names it", flow.Request{ReviewerOverCap: "D-4"}, "D-4", 4, ""},
		{"waiver alone needs a decision", flow.Request{ReviewerOverCap: "D-4"}, "", 0, "given: --reviewer-over-cap"},
		{"waiver decision that names nothing", flow.Request{ReviewerOverCap: "D-4"}, "D-3", 0, "does not name the --reviewer-over-cap waiver"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, err := checkOverrideDecision(l, tc.req, tc.decision)
			if tc.wantErr == "" {
				if err != nil || id != tc.wantID {
					t.Fatalf("= %d, %v; want %d, nil", id, err, tc.wantID)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
			}
		})
	}
}

func TestCheckOverrideDecisionAnsweredByOther(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// The ledger's methods only write user, architect or delegate; a row by anyone else
	// has to be written under the ledger's feet.
	id, err := l.AddOpenDecision("q", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := l.AnswerDecision(id, "sonnet-5", "user"); err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	if _, err := raw.Exec("UPDATE decisions SET decided_by = 'manager' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	_, err = checkOverrideDecision(l, flow.Request{Model: "sonnet-5"}, "D-1")
	if err == nil || !strings.Contains(err.Error(), "was answered by manager") {
		t.Fatalf("error = %v, want 'was answered by manager'", err)
	}
}

// runOverride runs one task through App.Run in a fresh repository with the
// given request and --decision value, after prepare added decisions to the
// ledger. It returns the repository, the task id and the Run error.
func runOverride(t *testing.T, req flow.Request, decision string, prepare func(l *ledger.Ledger)) (*App, string, string, error) {
	t.Helper()
	repo := archRepo(t)
	f := &archHerdr{repo: repo}
	a := New(Opts{Herdr: f, HerdrBin: "/nonexistent/anjir2-tests-must-not-run-herdr", Stderr: io.Discard,
		NoBoard: true, NoWatchdog: true, NoNotify: true, Decision: decision})
	for k, v := range map[string]string{"worker.harness": "pi", "worker.model": "test/model"} {
		if err := a.Set(repo, k, v); err != nil {
			t.Fatal(err)
		}
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	if prepare != nil {
		prepare(l)
	}
	l.Close()
	f.onRun = archWorker(t, a, repo, nil)
	req.Title, req.Prompt = "T", "work"
	id, runErr := a.Run(context.Background(), repo, req)
	return a, repo, id, runErr
}

func taskCount(t *testing.T, repo string) int {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	tasks, err := l.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	return len(tasks)
}

func TestRunRefusesEachOverrideFlagWithoutDecision(t *testing.T) {
	for name, req := range map[string]flow.Request{
		"--harness":          {Harness: "pi"},
		"--model":            {Model: "x/y"},
		"--effort":           {Effort: "high"},
		"--reviewer-harness": {Reviewer: flow.Lane{Harness: "pi"}},
		"--reviewer-model":   {Reviewer: flow.Lane{Model: "x/y"}},
		"--reviewer-effort":  {Reviewer: flow.Lane{Effort: "high"}},
		"--effort blank":     {Effort: " "},
	} {
		t.Run(name, func(t *testing.T) {
			_, repo, id, err := runOverride(t, req, "", nil)
			if err == nil || !strings.Contains(err.Error(), "overrides need --decision D-n") || !strings.Contains(err.Error(), strings.Fields(name)[0]) {
				t.Fatalf("Run error = %v, want the decision refusal naming %s", err, name)
			}
			if id != "" || taskCount(t, repo) != 0 {
				t.Errorf("refused run left a task: id %q, %d tasks", id, taskCount(t, repo))
			}
		})
	}
}

func TestRunWithDecisionRecordsAndShowsIt(t *testing.T) {
	a, repo, id, err := runOverride(t, flow.Request{Model: "test/model-x"}, "D-1", func(l *ledger.Ledger) {
		if _, err := l.AddDecision("model?", "write with test/model-x", "user", ""); err != nil {
			t.Fatal(err)
		}
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	task, err := l.Task(id)
	if err != nil || task.Decision != 1 {
		t.Fatalf("task decision = %d, %v; want 1", task.Decision, err)
	}
	var buf bytes.Buffer
	if err := a.Show(repo, id, &buf); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	reason, dec := strings.Index(out, "Tier reason:"), strings.Index(out, "\nDecision: D-1\n")
	if reason < 0 || dec < reason || strings.Index(out[reason:], "\n")+reason+1 != dec+1 {
		t.Errorf("Decision line is not right after the Tier reason line:\n%s", out)
	}
}

func TestRunDecisionFailuresCreateNoTask(t *testing.T) {
	tests := []struct {
		name     string
		decision string
		prepare  func(l *ledger.Ledger)
		want     string
	}{
		{"missing", "D-5", nil, "does not exist"},
		{"open", "D-1", func(l *ledger.Ledger) { l.AddOpenDecision("q", "") }, "not answered yet"},
		{"value not named", "D-1", func(l *ledger.Ledger) { l.AddDecision("q", "use haiku", "user", "") }, "does not name --model test/model-x"},
		{"substring of a longer token", "D-1", func(l *ledger.Ledger) { l.AddDecision("q", "use test/model-x2", "user", "") }, "does not name --model test/model-x"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, repo, id, err := runOverride(t, flow.Request{Model: "test/model-x"}, tc.decision, tc.prepare)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Run error = %v, want %q", err, tc.want)
			}
			if id != "" || taskCount(t, repo) != 0 {
				t.Errorf("refused run left a task")
			}
		})
	}
}

func TestRunTierAloneNeedsNoDecision(t *testing.T) {
	a, repo, id, err := runOverride(t, flow.Request{Tier: flow.TierOneShot, TierReason: "forced"}, "", nil)
	if err != nil || id == "" {
		t.Fatalf("Run: %q, %v", id, err)
	}
	var buf bytes.Buffer
	if err := a.Show(repo, id, &buf); err != nil || strings.Contains(buf.String(), "Decision:") {
		t.Errorf("Show of a task without a decision: %v\n%s", err, buf.String())
	}
	l, _ := ledgerFor(repo)
	defer l.Close()
	if task, _ := l.Task(id); task.Decision != 0 {
		t.Errorf("task decision = %d, want 0", task.Decision)
	}
}

// TestZeroOptsRefusesOverrideWithoutDecision: the guard is on by default, so an
// App built with a zero Opts refuses a model override that no decision backs.
func TestZeroOptsRefusesOverrideWithoutDecision(t *testing.T) {
	repo := archRepo(t)
	_, err := New(Opts{}).Run(context.Background(), repo, flow.Request{Title: "T", Prompt: "p", Model: "sonnet-5"})
	if err == nil || !strings.Contains(err.Error(), "--decision") {
		t.Fatalf("error = %v, want the override refusal", err)
	}
}

// TestCheckOverrideDecisionDelegate: a lane override accepts an answer by a
// delegate that names the lane.
func TestCheckOverrideDecisionDelegate(t *testing.T) {
	l, err := ledger.Open(filepath.Join(t.TempDir(), "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	id, err := l.AddDecision("q", "use sonnet-5", "delegate", "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := checkOverrideDecision(l, flow.Request{Model: "sonnet-5"}, "D-1")
	if err != nil || got != id {
		t.Fatalf("checkOverrideDecision = %d, %v; want %d, nil", got, err, id)
	}
}

// TestNamedLane: a lane is named only when the resolved lane keeps the flags'
// harness and model, so a quota fallback lane is never named; an effort-only
// flag names no provider at all.
func TestNamedLane(t *testing.T) {
	tests := []struct {
		name            string
		flags, resolved flow.Lane
		want            string
	}{
		{"both kept", flow.Lane{Harness: "pi", Model: "m-x"}, flow.Lane{Harness: "pi", Model: "m-x"}, "pi/m-x"},
		{"model only, another harness", flow.Lane{Model: "m-x"}, flow.Lane{Harness: "codex", Model: "m-x"}, "codex/m-x"},
		{"model changed by the fallback", flow.Lane{Model: "m-x"}, flow.Lane{Harness: "pi", Model: "m-y"}, ""},
		{"harness changed by the fallback", flow.Lane{Harness: "pi"}, flow.Lane{Harness: "codex", Model: "m-x"}, ""},
		{"effort only", flow.Lane{Effort: "high"}, flow.Lane{Harness: "pi", Model: "m-x", Effort: "high"}, ""},
		{"no flags", flow.Lane{}, flow.Lane{Harness: "pi", Model: "m-x"}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := namedLane(tc.flags, tc.resolved); got != tc.want {
				t.Fatalf("namedLane = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestMarkNamedReviewer: the request records the name and its decision only
// when the resolved lane keeps the flags, and the brief lane is the one a
// one-shot run names.
func TestMarkNamedReviewer(t *testing.T) {
	tests := []struct {
		name     string
		req      flow.Request
		flags    flow.Lane
		decision int64
		wantName string
		wantBy   string
	}{
		{
			"reviewed keeps its lane",
			flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "m-x"}},
			flow.Lane{Harness: "pi", Model: "m-x"}, 3, "pi/m-x", "D-3",
		},
		{
			"one-shot names the brief lane",
			flow.Request{BriefReviewer: flow.Lane{Harness: "pi", Model: "m-x"}},
			flow.Lane{Harness: "pi", Model: "m-x"}, 3, "pi/m-x", "D-3",
		},
		{
			"a fallback leaves the stored name alone",
			flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "m-y"}, ReviewerNamed: "pi/m-old", ReviewerNamedBy: "D-1"},
			flow.Lane{Model: "m-x"}, 3, "pi/m-old", "D-1",
		},
		{
			"effort only names nothing",
			flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "m-x"}, ReviewerNamed: "pi/m-old", ReviewerNamedBy: "D-1"},
			flow.Lane{Effort: "high"}, 3, "pi/m-old", "D-1",
		},
		{
			"no flags names nothing",
			flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "m-x"}},
			flow.Lane{}, 3, "", "",
		},
		{
			"no decision names nothing",
			flow.Request{Reviewer: flow.Lane{Harness: "pi", Model: "m-x"}},
			flow.Lane{Harness: "pi", Model: "m-x"}, 0, "", "",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := tc.req
			markNamedReviewer(&req, tc.flags, tc.decision)
			if req.ReviewerNamed != tc.wantName || req.ReviewerNamedBy != tc.wantBy {
				t.Fatalf("named = %q by %q, want %q by %q", req.ReviewerNamed, req.ReviewerNamedBy, tc.wantName, tc.wantBy)
			}
		})
	}
}
