package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/rules"
)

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
	t.Setenv("HOME", home)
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
