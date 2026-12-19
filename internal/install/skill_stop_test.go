package install

import (
	"os"
	"strings"
	"testing"
)

// stopRulePhrases quote the #61 rule sentences as manager.md holds them.
var stopRulePhrases = []string{
	"A WAKE is anything that brings the next turn to this pane on its own",
	"Stopping means staying silent with no working wake, and that is allowed only in these three independent states:",
	"A wait mark whose repository runs no watchdog wakes nobody, so it is not a working wake",
	"TERHALANG: <one sentence: the cause>\nBUTUH: <one sentence: the decision or access needed>\nSUDAH DICOBA: <what was tried, with each result>",
	"Nothing reads this format mechanically yet",
}

// TestManagerSkillStopRuleWithoutUserRules: the render built with no
// ~/.anjir2/rules.toml already carries the #61 rule.
func TestManagerSkillStopRuleWithoutUserRules(t *testing.T) {
	skill := skillText(t)
	if !strings.Contains(skill, "No user rules apply to this seat.") {
		t.Fatal("the rules-file-less render is not the one this test proves: the skill carries a rules block")
	}
	for _, want := range stopRulePhrases {
		if !strings.Contains(skill, want) {
			t.Errorf("manager skill built without any user rules lacks %q", want)
		}
	}
}

// TestManagerSkillStopRuleWrittenByInstall: anjir2 init installs no skill, so
// the fresh-repo proof runs the real Install and reads the SKILL.md it wrote.
func TestManagerSkillStopRuleWrittenByInstall(t *testing.T) {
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
	for _, want := range append(stopRulePhrases, "## Never stop with a ticket still active") {
		if !strings.Contains(s, want) {
			t.Errorf("installed manager SKILL.md lacks %q", want)
		}
	}
}
