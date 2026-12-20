package install

import (
	"os"
	"strings"
	"testing"
)

// leftoverRulePhrases quote the leftover product rule sentences as manager.md
// holds them: the rule lead, the worktree category and the Rules carve-out.
var leftoverRulePhrases = []string{
	"Deleting your own leftovers needs no OK from the user; every other action the Rules section lists still needs it.",
	"the worktree and the `t/<n>-*` branch of a ticket that is closed or landed;",
	"except the own leftovers the Clean your own leftovers section allows",
}

// TestManagerSkillLeftoverRuleWithoutUserRules: the render built with no
// ~/.anjir2/rules.toml already carries the leftover rule.
func TestManagerSkillLeftoverRuleWithoutUserRules(t *testing.T) {
	skill := skillText(t)
	if !strings.Contains(skill, "No user rules apply to this seat.") {
		t.Fatal("the rules-file-less render is not the one this test proves: the skill carries a rules block")
	}
	for _, want := range leftoverRulePhrases {
		if !strings.Contains(skill, want) {
			t.Errorf("manager skill built without any user rules lacks %q", want)
		}
	}
}

// TestManagerSkillLeftoverRuleWrittenByInstall: anjir2 init installs no skill,
// so the fresh-repo proof runs the real Install and reads the SKILL.md it
// wrote, including the section heading.
func TestManagerSkillLeftoverRuleWrittenByInstall(t *testing.T) {
	d := fakeHome(t)
	repo := t.TempDir()
	if _, err := Install(d, Options{Names: []string{"claude"}, RepoRoot: repo}); err != nil {
		t.Fatalf("Install: %v", err)
	}
	b, err := os.ReadFile(skillFile(d.Home, ".claude", "skills"))
	if err != nil {
		t.Fatalf("read written skill: %v", err)
	}
	s := string(b)
	for _, want := range append(leftoverRulePhrases, "## Clean your own leftovers") {
		if !strings.Contains(s, want) {
			t.Errorf("installed manager SKILL.md lacks %q", want)
		}
	}
}
