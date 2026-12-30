package install

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/rules"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// udb1Rule is one real rule in rules.toml, so an unreadable user.db must keep
// its id and words out of every skill.
const udb1Rule = `[rules.udb1-rule]
seats = "all"
words = "udb1 fixture words"
`

// addRule writes one rule to the user store under the test's temp HOME.
func addRule(t *testing.T, id string, seats rules.Seats, words string) {
	t.Helper()
	store, err := rules.NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if _, err := store.Add(rules.Rule{ID: id, Seats: seats, Words: words}); err != nil {
		t.Fatalf("Add %s: %v", id, err)
	}
}

// readSkill reads one installed skill from a --dest folder.
func readSkill(t *testing.T, dest, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dest, name, "SKILL.md"))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(b)
}

// TestInstallSkillCarriesOnlyItsSeatRules: a skill holds its own seat's rules
// and not another seat's, and a seat with no rule says so.
func TestInstallSkillCarriesOnlyItsSeatRules(t *testing.T) {
	isolateHome(t)
	addRule(t, "manager-rule", rules.Seats{Names: []string{"manager"}}, "manager words")
	addRule(t, "writer-rule", rules.Seats{Names: []string{"code-writer"}}, "writer words")
	dest := t.TempDir()
	if _, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, NoPlugins: true}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	manager := readSkill(t, dest, SkillName)
	writer := readSkill(t, dest, CodeWriterSkill)
	architect := readSkill(t, dest, ArchitectSkill)
	if !strings.Contains(manager, "manager words") || strings.Contains(manager, "writer words") {
		t.Errorf("manager skill does not hold only its own rule:\n%s", manager)
	}
	if !strings.Contains(writer, "writer words") || strings.Contains(writer, "manager words") {
		t.Errorf("code-writer skill does not hold only its own rule:\n%s", writer)
	}
	if !strings.Contains(architect, "No user rules apply to this seat.") {
		t.Errorf("architect skill does not say that no rule applies:\n%s", architect)
	}
}

// TestInstallUnparsableRulesWritesNoUserRulesText: a rules file that does not
// parse leaves every skill without a user-rules section or a false claim.
func TestInstallUnparsableRulesWritesNoUserRulesText(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.toml"), []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	dest := t.TempDir()
	steps, err := Install(Dirs{Home: t.TempDir()}, Options{Dest: dest, NoPlugins: true})
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	if len(steps) != len(SkillNames()) {
		t.Fatalf("steps = %d, want %d", len(steps), len(SkillNames()))
	}
	for _, name := range SkillNames() {
		text := readSkill(t, dest, name)
		if strings.Contains(text, "## User rules") {
			t.Errorf("%s has a user-rules section for an unparsable file", name)
		}
		if strings.Contains(text, "No user rules apply to this seat.") {
			t.Errorf("%s claims no rule applies although the file does not parse", name)
		}
	}
}

// TestInstallUnreadableUserDBWarnsOnce: a directory at the user.db path makes
// LoadHistory fail; every skill is written without a user-rules section or a
// false claim, and stderr holds the warning exactly once.
func TestInstallUnreadableUserDBWarnsOnce(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.toml"), []byte(udb1Rule), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "user.db"), 0o700); err != nil {
		t.Fatalf("Mkdir user.db: %v", err)
	}
	dest := t.TempDir()
	oldStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	steps, err := Install(Dirs{Home: home}, Options{Dest: dest, NoPlugins: true})
	w.Close()
	os.Stderr = oldStderr
	if err != nil {
		t.Fatalf("Install: %v", err)
	}
	var buf bytes.Buffer
	buf.ReadFrom(r)
	if got := strings.Count(buf.String(), "cannot be read"); got != 1 {
		t.Errorf("warning printed %d times, want 1; stderr: %s", got, buf.String())
	}
	if len(steps) != len(SkillNames()) {
		t.Fatalf("steps = %d, want %d", len(steps), len(SkillNames()))
	}
	for _, name := range SkillNames() {
		text := readSkill(t, dest, name)
		if strings.Contains(text, "## User rules") {
			t.Errorf("%s has a user-rules section for an unreadable user.db", name)
		}
		if strings.Contains(text, "No user rules apply to this seat.") {
			t.Errorf("%s claims no rule applies although user.db cannot be read", name)
		}
		if strings.Contains(text, "udb1-rule") || strings.Contains(text, "udb1 fixture words") {
			t.Errorf("%s carries the rule text although user.db cannot be read", name)
		}
	}
}

// TestSkillForUnreadableUserDBWritesNoUserRulesText: with a directory at the
// user.db path, SkillFor writes no user-rules text and stderr holds the
// warning exactly once.
func TestSkillForUnreadableUserDBWritesNoUserRulesText(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	dir := filepath.Join(home, ".anjir2")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.toml"), []byte(udb1Rule), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "user.db"), 0o700); err != nil {
		t.Fatalf("Mkdir user.db: %v", err)
	}
	oldStderr := os.Stderr
	r, w, _ := os.Pipe()
	os.Stderr = w
	text, err := SkillFor(SkillName)
	w.Close()
	os.Stderr = oldStderr
	if err != nil {
		t.Fatalf("SkillFor: %v", err)
	}
	if strings.Contains(text, "## User rules") {
		t.Errorf("SkillFor text has a user-rules section for an unreadable user.db:\n%s", text)
	}
	if strings.Contains(text, "No user rules apply to this seat.") {
		t.Errorf("SkillFor text claims no rule applies although user.db cannot be read:\n%s", text)
	}
	if strings.Contains(text, "udb1-rule") || strings.Contains(text, "udb1 fixture words") {
		t.Errorf("SkillFor text carries the rule text although user.db cannot be read:\n%s", text)
	}
	var buf bytes.Buffer
	buf.ReadFrom(r)
	if got := strings.Count(buf.String(), "cannot be read"); got != 1 {
		t.Errorf("warning printed %d times, want 1; stderr: %s", got, buf.String())
	}
}
