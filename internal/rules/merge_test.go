package rules

import (
	"reflect"
	"strings"
	"testing"
)

// TestMergeProjectOverridesUnlocked: an unlocked user rule of the same id is
// replaced by the project rule, which is marked Project and keeps its source.
func TestMergeProjectOverridesUnlocked(t *testing.T) {
	user := map[string]Rule{"a": {ID: "a", Seats: AllSeats(), Words: "user words"}}
	project := map[string]Rule{"a": {ID: "a", Seats: AllSeats(), Words: "project words", Source: "repo"}}
	merged, notes := Merge(user, project)
	got := merged["a"]
	if !got.Project || got.Words != "project words" || got.Source != "repo" {
		t.Fatalf("merged a = %+v, want the project rule marked Project", got)
	}
	if want := []string{"project overrides user rule a"}; !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %v, want %v", notes, want)
	}
}

// TestMergeLockedUserRuleWins: a locked user rule stays, and the project rule
// of the same id is ignored with a note.
func TestMergeLockedUserRuleWins(t *testing.T) {
	user := map[string]Rule{"a": {ID: "a", Seats: AllSeats(), Words: "user words", Locked: true}}
	project := map[string]Rule{"a": {ID: "a", Seats: AllSeats(), Words: "project words"}}
	merged, notes := Merge(user, project)
	got := merged["a"]
	if got.Project || got.Words != "user words" || !got.Locked {
		t.Fatalf("merged a = %+v, want the locked user rule", got)
	}
	if want := []string{"project rule a ignored: the user rule is locked"}; !reflect.DeepEqual(notes, want) {
		t.Fatalf("notes = %v, want %v", notes, want)
	}
}

// TestMergeProjectOnlyRule: a project rule with no user rule is added and
// marked Project, with no note.
func TestMergeProjectOnlyRule(t *testing.T) {
	project := map[string]Rule{"b": {ID: "b", Seats: AllSeats(), Words: "project words"}}
	merged, notes := Merge(nil, project)
	got := merged["b"]
	if !got.Project || got.Words != "project words" {
		t.Fatalf("merged b = %+v, want the project rule marked Project", got)
	}
	if len(notes) != 0 {
		t.Fatalf("notes = %v, want none", notes)
	}
}

// TestRenderProjectRuleLabel: a project rule shows P <id>, never the user row
// of the same id; a user rule whose source is "project" still shows its U-n.
func TestRenderProjectRuleLabel(t *testing.T) {
	user := map[string]Rule{
		"a": {ID: "a", Seats: AllSeats(), Words: "user words"},
		"b": {ID: "b", Seats: AllSeats(), Words: "user words", Source: "project"},
	}
	project := map[string]Rule{"a": {ID: "a", Seats: AllSeats(), Words: "project words"}}
	merged, _ := Merge(user, project)
	entries := []Entry{
		{Row: 7, RuleID: "a", State: State{Rule: user["a"]}},
		{Row: 8, RuleID: "b", State: State{Rule: user["b"]}},
	}
	block := SeatRulesBlock(merged, entries, "manager")
	if !strings.Contains(block, "P a\n") {
		t.Fatalf("block has no P a line:\n%s", block)
	}
	if strings.Contains(block, "U-7 a") {
		t.Fatalf("block labels the project rule with the user row U-7:\n%s", block)
	}
	if !strings.Contains(block, "U-8 b\n") {
		t.Fatalf("block does not label the user rule b with U-8:\n%s", block)
	}
}
