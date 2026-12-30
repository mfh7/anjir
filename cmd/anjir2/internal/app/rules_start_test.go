package app

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/rules"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// rulesHome points HOME at a fresh temp directory and returns the user rules
// store.
func rulesHome(t *testing.T) *rules.Store {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, err := rules.NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

// TestSessionStartRulesNotice: session start adds one line for a difference and
// for a broken file, nothing when they agree or the file is missing, and never
// fails.
func TestSessionStartRulesNotice(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "a", Seats: rules.AllSeats(), Words: "one"}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if strings.Contains(out, "rules:") {
		t.Fatalf("session start printed a rules line when they agree:\n%s", out)
	}

	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	a := fileRules["a"]
	a.Words = "hand edit"
	fileRules["a"] = a
	if err := rules.WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with a difference: %v", err)
	}
	if !strings.Contains(out, "rules: 1 difference") || !strings.Contains(out, "anjir2 rule ls") {
		t.Fatalf("session start did not name the difference:\n%s", out)
	}

	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with a broken file: %v", err)
	}
	if !strings.Contains(out, "does not parse") || !strings.Contains(out, "anjir2 rule ls") {
		t.Fatalf("session start did not name the broken file:\n%s", out)
	}

	// A fresh HOME has no rules file: no line, no error.
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	out, err = runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start with no rules file: %v", err)
	}
	if strings.Contains(out, "rules:") {
		t.Fatalf("session start printed a rules line with no rules file:\n%s", out)
	}
}

// sessionStartWait bounds one session start; the wait ends as soon as it
// returns. It stays small because the package's serial waits share go test's
// package timeout.
const sessionStartWait = 10 * time.Second

// sessionStartWithin runs session start and fails the test when it does not
// return within sessionStartWait.
func sessionStartWithin(t *testing.T, repo, pane, stdin string) (string, error) {
	t.Helper()
	t.Setenv("HERDR_PANE_ID", pane)
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	go func() {
		var out bytes.Buffer
		err := New(Opts{}).SessionStartContext(context.Background(), repo, strings.NewReader(stdin), &out)
		done <- result{out.String(), err}
	}()
	select {
	case r := <-done:
		return r.out, r.err
	case <-time.After(sessionStartWait):
		t.Fatalf("session start did not return within %v", sessionStartWait)
		return "", nil
	}
}

// TestSessionStartRulesSectionFullWordsBeforeDecisions: the USER RULES section
// holds a long rule with newlines and quotes byte for byte, before DECISIONS.
func TestSessionStartRulesSectionFullWordsBeforeDecisions(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	insertDecisionAt(t, repo, "2026-11-15T00:00:00Z", "a decision", "yes", "user", "")
	s := rulesHome(t)
	words := "first line with \"quotes\"\nsecond line with 'single' and a backslash \\\n" + strings.Repeat("long ", 30)
	if _, err := s.Add(rules.Rule{ID: "long", Seats: rules.AllSeats(), Words: words}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	out, err := sessionStartWithin(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "USER RULES (~/.anjir2/rules.toml)\n") {
		t.Fatalf("session start has no USER RULES section:\n%s", out)
	}
	if !strings.Contains(out, "rule: "+words+"\n") {
		t.Fatalf("session start does not hold the rule words byte for byte:\n%s", out)
	}
	rulesIdx := strings.Index(out, "USER RULES")
	decisionsIdx := strings.Index(out, "DECISIONS")
	if rulesIdx < 0 || decisionsIdx < 0 || rulesIdx > decisionsIdx {
		t.Fatalf("USER RULES at %d is not before DECISIONS at %d:\n%s", rulesIdx, decisionsIdx, out)
	}
}

// TestSessionStartNoRulesSectionWithoutFile: a missing rules file adds no
// USER RULES section.
func TestSessionStartNoRulesSectionWithoutFile(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	rulesHome(t)
	out, err := sessionStartWithin(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if strings.Contains(out, "USER RULES") {
		t.Fatalf("session start has a USER RULES section without a rules file:\n%s", out)
	}
}

// TestSessionStartUnparsableRulesNoSection: a file that does not parse keeps
// the notice line and adds no USER RULES section.
func TestSessionStartUnparsableRulesNoSection(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	s := rulesHome(t)
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	out, err := sessionStartWithin(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "does not parse") {
		t.Fatalf("session start does not name the broken file:\n%s", out)
	}
	if strings.Contains(out, "USER RULES") {
		t.Fatalf("session start has a USER RULES section for a broken file:\n%s", out)
	}
}

// TestSessionStartRulesOutOfDateNotice: the notice appears when the installed
// manager skill is older than the rules file, and not when it is newer.
func TestSessionStartRulesOutOfDateNotice(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "one", Seats: rules.AllSeats(), Words: "one"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	skillDir := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "skills", "anjir2-manager")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	skillPath := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(skillPath, []byte("skill"), 0o644); err != nil {
		t.Fatalf("write skill: %v", err)
	}
	old := time.Now().Add(-time.Hour)
	now := time.Now()
	if err := os.Chtimes(skillPath, old, old); err != nil {
		t.Fatalf("Chtimes skill: %v", err)
	}
	if err := os.Chtimes(s.File, now, now); err != nil {
		t.Fatalf("Chtimes rules: %v", err)
	}
	out, err := sessionStartWithin(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "older than ~/.anjir2/rules.toml") {
		t.Fatalf("session start has no out-of-date line:\n%s", out)
	}
	newer := now.Add(time.Hour)
	if err := os.Chtimes(skillPath, newer, newer); err != nil {
		t.Fatalf("Chtimes skill newer: %v", err)
	}
	out, err = sessionStartWithin(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if strings.Contains(out, "older than ~/.anjir2/rules.toml") {
		t.Fatalf("session start has an out-of-date line although the skill is newer:\n%s", out)
	}
}
