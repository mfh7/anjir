package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
)

// TestRepoRuleRiskToArchitect: this repository's project rule risk-to-architect
// reaches the manager and architect seats byte for byte, with no skip note,
// and no other seat.
func TestRepoRuleRiskToArchitect(t *testing.T) {
	rulesHome(t)
	p, _ := repoProject(t)
	pr, ok := p.Rules["risk-to-architect"]
	if !ok {
		t.Fatal("project.toml has no [rules.risk-to-architect]")
	}
	for _, want := range []string{"launch packet", "not repaired", "every stopped task goes to the architect", "verbatim", "never answers them"} {
		if !strings.Contains(pr.Words, want) {
			t.Errorf("rule words lack %q", want)
		}
	}
	for _, seat := range []string{"manager", "architect"} {
		block, notes := seatblock.SeatRulesBlock(p, seat)
		if len(notes) != 0 {
			t.Errorf("%s: notes = %q, want none", seat, notes)
		}
		if !strings.Contains(block, "risk-to-architect\n") || !strings.Contains(block, "words: "+pr.Words+"\n") {
			t.Errorf("%s block lacks the rule byte for byte:\n%s", seat, block)
		}
	}
	for _, seat := range []string{"code-writer", "code-reviewer", "doc-writer", "doc-reviewer"} {
		block, _ := seatblock.SeatRulesBlock(p, seat)
		if strings.Contains(block, "risk-to-architect") {
			t.Errorf("%s block holds risk-to-architect:\n%s", seat, block)
		}
	}
}
