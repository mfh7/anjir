package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/rules"
)

// writeRepoProject writes the repository's .anjir2/project.toml.
func writeRepoProject(t *testing.T, repo, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSessionStartProjectOverrideNote: an unlocked user rule of the same id is
// overridden by the project rule, and session start prints the note.
func TestSessionStartProjectOverrideNote(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeRepoProject(t, repo, `test_cmd = "true"

[rules.same]
seats = "all"
words = "project words"
`)
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "same", Seats: rules.AllSeats(), Words: "user words"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "rules: project overrides user rule same\n") {
		t.Fatalf("session start has no override note:\n%s", out)
	}
	if !strings.Contains(out, "rule: project words\n") || strings.Contains(out, "rule: user words\n") {
		t.Fatalf("session start does not show the project rule:\n%s", out)
	}
	if !strings.Contains(out, "USER RULES (~/.anjir2/rules.toml + .anjir2/project.toml)\n") {
		t.Fatalf("session start heading does not name both sources:\n%s", out)
	}
}

// TestSessionStartLockedRuleWarning: a locked user rule wins over the project
// rule of the same id, and session start prints the warning.
func TestSessionStartLockedRuleWarning(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeRepoProject(t, repo, `test_cmd = "true"

[rules.same]
seats = "all"
words = "project words"
`)
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "same", Seats: rules.AllSeats(), Words: "user words"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := s.SetLocked("same", true); err != nil {
		t.Fatalf("SetLocked: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "rules: project rule same ignored: the user rule is locked\n") {
		t.Fatalf("session start has no locked-rule warning:\n%s", out)
	}
	if !strings.Contains(out, "rule: user words\n") || strings.Contains(out, "rule: project words\n") {
		t.Fatalf("session start does not keep the locked user rule:\n%s", out)
	}
}

// TestFlowPromptGetsProjectRule: the flow prompt carries the merged project
// rule for the writer and the reviewer.
func TestFlowPromptGetsProjectRule(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Rules = map[string]config.ProjectRule{
		"repo-rule": {Seats: "all", Words: "repo words"},
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	for name, block := range map[string]string{"writer": got.WriterUserRules, "reviewer": got.ReviewerUserRules} {
		if !strings.Contains(block, "P repo-rule\n") || !strings.Contains(block, "rule: repo words\n") {
			t.Fatalf("%s prompt has no project rule:\n%s", name, block)
		}
	}
}

// TestFlowPromptProjectRuleText: a project rule with a text gives the seats the
// text, never its words (D-1592).
func TestFlowPromptProjectRuleText(t *testing.T) {
	e := newSpecResolveEnv(t)
	e.p.Rules = map[string]config.ProjectRule{
		"repo-rule": {Seats: "all", Words: "kata-kata user", Text: "neutral repo text", Translation: "user words"},
	}
	got, err := e.resolve(t)
	if err != nil {
		t.Fatalf("resolveRequest: %v", err)
	}
	for name, block := range map[string]string{"writer": got.WriterUserRules, "reviewer": got.ReviewerUserRules} {
		if block != "P repo-rule\nrule: neutral repo text\n" {
			t.Fatalf("%s prompt rules = %q, want only the project rule's text", name, block)
		}
	}
}

// TestLockedRuleWinsWithBrokenHistory: a locked user rule keeps its id when
// its history cannot be read, so the project rule of that id is dropped and no
// user rule text reaches the seat.
func TestLockedRuleWinsWithBrokenHistory(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeRepoProject(t, repo, `test_cmd = "true"

[rules.same]
seats = "all"
words = "project words"
`)
	s := rulesHome(t)
	if _, err := s.Add(rules.Rule{ID: "same", Seats: rules.AllSeats(), Words: "user words"}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	if _, err := s.SetLocked("same", true); err != nil {
		t.Fatalf("SetLocked: %v", err)
	}
	if err := os.WriteFile(s.DB, []byte("not a database"), 0o600); err != nil {
		t.Fatalf("break user.db: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "rules: project rule same ignored: the user rule is locked\n") {
		t.Fatalf("session start has no locked-rule warning:\n%s", out)
	}
	if strings.Contains(out, "rule: project words\n") || strings.Contains(out, "rule: user words\n") {
		t.Fatalf("session start delivers a rule of the locked id:\n%s", out)
	}
}

// TestUnparsableUserFileNote: a rules file that does not parse delivers the
// project rules and one note that the lock could not be checked.
func TestUnparsableUserFileNote(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeRepoProject(t, repo, `test_cmd = "true"

[rules.repo-rule]
seats = "all"
words = "repo words"
`)
	s := rulesHome(t)
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "P repo-rule\n") || !strings.Contains(out, "rule: repo words\n") {
		t.Fatalf("session start does not deliver the project rule:\n%s", out)
	}
	if !strings.Contains(out, "rules: user rules unreadable; locked user rules cannot be checked against project rules\n") {
		t.Fatalf("session start has no lock-check note:\n%s", out)
	}
}

// TestProjectRulesSurviveBadUserFile: a user rules file that does not parse
// keeps its notice, and the project rules are still delivered.
func TestProjectRulesSurviveBadUserFile(t *testing.T) {
	repo := sessionLedger(t, sessionSettings())
	writeRepoProject(t, repo, `test_cmd = "true"

[rules.repo-rule]
seats = "all"
words = "repo words"
`)
	s := rulesHome(t)
	if err := os.MkdirAll(filepath.Dir(s.File), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	out, err := runSessionStart(t, repo, "mgr-pane", `{"source":"startup"}`)
	if err != nil {
		t.Fatalf("session start: %v", err)
	}
	if !strings.Contains(out, "does not parse") {
		t.Fatalf("session start does not name the broken file:\n%s", out)
	}
	if !strings.Contains(out, "P repo-rule\n") || !strings.Contains(out, "rule: repo words\n") {
		t.Fatalf("session start does not deliver the project rule:\n%s", out)
	}
}
