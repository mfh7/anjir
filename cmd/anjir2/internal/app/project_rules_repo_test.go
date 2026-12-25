package app

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/seatblock"
	"github.com/mfh7/anjir/v2/internal/config"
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
	for _, want := range []string{"launch packet", "not repaired", "every stopped task goes to the architect", "verbatim"} {
		if !strings.Contains(pr.Words, want) {
			t.Errorf("rule words lack %q", want)
		}
	}
	const last = " Quota is used until it runs out, with no question to the user (D-1711); ticket size and --size-ok are decided by the architect and the manager (D-1711)."
	if !strings.HasSuffix(pr.Words, last) {
		t.Errorf("rule words do not end with %q:\n%s", last, pr.Words)
	}
	const source = `D-1184 (the user's "ok. yang termasuk resiko pindahkan ke architect bebannya"), D-1185 (the architect's split), D-1186 (the user's "b": a project rule); D-1711 (the user's "ukuran tiket anda dan arcgitect yg putuskan": quota and size)`
	if pr.Source != source {
		t.Errorf("rule source = %q, want %q", pr.Source, source)
	}
	for _, seat := range []string{"manager", "architect"} {
		block, notes := seatblock.SeatRulesBlock(p, seat)
		if len(notes) != 0 {
			t.Errorf("%s: notes = %q, want none", seat, notes)
		}
		if !strings.Contains(block, "risk-to-architect\n") || !strings.Contains(block, "rule: "+pr.Words+"\n") {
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

// TestRepoModelsUseQuotaToTheEnd: every model this repository can launch never
// asks (D-1711, quota_ask 0): the roster, each seat's lane, models list and
// [seats.<name>] lanes, the lanes that only launch packets name, and a model with
// no table of its own through the top-level quota_ask. Each of the eight
// [models.*] tables also carries its own quota_ask = 0, so a dropped line fails
// even though the model would fall back to the top-level 0.
func TestRepoModelsUseQuotaToTheEnd(t *testing.T) {
	rulesHome(t)
	p, _ := repoProject(t)
	models := map[string]bool{
		// Named only by launch packets or a [models] table, not by a lane list.
		"kenari/deepseek-v4-1-flash-1017":   true,
		"kenari/muse-spark-1-3-contributor": true,
	}
	for _, lane := range p.Roster {
		models[lane.Model] = true
	}
	for _, name := range p.SeatNames() {
		seat, ok := p.Seat(name)
		if !ok {
			t.Fatalf("seat %s listed but not found", name)
		}
		if seat.Lane.Model != "" {
			models[seat.Lane.Model] = true
		}
		for _, m := range seat.Models {
			models[m] = true
		}
		for _, lane := range seat.Order {
			models[lane.Model] = true
		}
	}
	for _, want := range []string{"kenari/glm-5-3-flash", "kenari/muse-ember-1-1", "kenari/deepseek-v4-1-flash-1214", "opus", "openai/gpt-6.1-terra", "openai/gpt-6.2-sol", "openai/gpt-6.1-sol"} {
		if !models[want] {
			t.Errorf("model %s not found in the roster or any seat", want)
		}
	}
	tables := []string{"kenari/glm-5-3-flash", "kenari/muse-ember-1-1", "opus", "openai/gpt-6.1-terra", "kenari/deepseek-v4-1-flash-1017", "kenari/muse-spark-1-3-contributor", "openai/gpt-6.1-sol", "openai/gpt-6.2-sol"}
	if len(p.Models) != len(tables) {
		t.Errorf("project has %d [models.*] tables, want %d", len(p.Models), len(tables))
	}
	for _, m := range tables {
		switch ask := p.Models[m].QuotaAsk; {
		case ask == nil:
			t.Errorf("[models.%q] has no quota_ask line, want its own explicit 0 (D-1711)", m)
		case *ask != 0:
			t.Errorf("[models.%q] quota_ask = %d, want its own explicit 0 (D-1711)", m, *ask)
		}
	}
	models["no-table/model"] = true
	for m := range models {
		if got := p.QuotaAsk(m); got != 0 {
			t.Errorf("QuotaAsk(%s) = %d, want 0 (D-1711)", m, got)
		}
	}
}

// TestRepoSizeByArchitect: this repository lets the architect's --size-ok
// answer carry a ticket over the cap (D-1711, [size] architect_ok).
func TestRepoSizeByArchitect(t *testing.T) {
	rulesHome(t)
	p, _ := repoProject(t)
	if !p.SizeOKByArchitect() {
		t.Error("SizeOKByArchitect() = false, want true ([size] architect_ok, D-1711)")
	}
}

// TestRepoMergeStyleSquash: this repository lands a merge ticket as its usual
// squash commit plus one record commit (CLAUDE.md squash rule, D-2374).
func TestRepoMergeStyleSquash(t *testing.T) {
	rulesHome(t)
	p, _ := repoProject(t)
	if p.Land.MergeStyle != config.MergeStyleSquash {
		t.Errorf("Land.MergeStyle = %q, want %q (D-2374)", p.Land.MergeStyle, config.MergeStyleSquash)
	}
	if p.Land.Mode != config.LandSquash {
		t.Errorf("Land.Mode = %q, want %q", p.Land.Mode, config.LandSquash)
	}
}
