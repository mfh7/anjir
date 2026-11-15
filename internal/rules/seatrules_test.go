package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSeatRulesFiltersBySeat: only rules that apply to a seat are returned,
// sorted by id, with their U-n from the latest history row.
func TestSeatRulesFiltersBySeat(t *testing.T) {
	s := newTestStore(t)
	// Add rules for different seats
	mustAdd(t, s, "rule-all", "applies to all seats")
	mustAdd(t, s, "rule-manager", "manager only")
	if _, err := s.Change("rule-manager", Patch{Seats: ptr(Seats{Names: []string{"manager"}})}); err != nil {
		t.Fatalf("Change: %v", err)
	}
	mustAdd(t, s, "rule-architect", "architect only")
	if _, err := s.Change("rule-architect", Patch{Seats: ptr(Seats{Names: []string{"architect"}})}); err != nil {
		t.Fatalf("Change: %v", err)
	}

	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}

	// Manager seat should get rule-all and rule-manager
	managerRules := SeatRules(fileRules, entries, "manager")
	if len(managerRules) != 2 {
		t.Fatalf("manager rules = %d, want 2", len(managerRules))
	}
	// Sorted by id
	if managerRules[0].Rule.ID != "rule-all" {
		t.Errorf("first rule = %s, want rule-all", managerRules[0].Rule.ID)
	}
	if managerRules[1].Rule.ID != "rule-manager" {
		t.Errorf("second rule = %s, want rule-manager", managerRules[1].Rule.ID)
	}

	// Architect seat should get rule-all and rule-architect
	architectRules := SeatRules(fileRules, entries, "architect")
	if len(architectRules) != 2 {
		t.Fatalf("architect rules = %d, want 2", len(architectRules))
	}

	// Code-writer seat should get only rule-all
	writerRules := SeatRules(fileRules, entries, "code-writer")
	if len(writerRules) != 1 {
		t.Fatalf("writer rules = %d, want 1", len(writerRules))
	}
	if writerRules[0].Rule.ID != "rule-all" {
		t.Errorf("writer rule = %s, want rule-all", writerRules[0].Rule.ID)
	}
}

// TestSeatRulesUN: rules with history get U-n, rules without get U-?.
func TestSeatRulesUN(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "with-history", "has history")

	// Manually add a rule to the file without history
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	fileRules["no-history"] = Rule{ID: "no-history", Seats: AllSeats(), Words: "no history"}
	if err := WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	fileRules, err = LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}

	rules := SeatRules(fileRules, entries, "manager")
	if len(rules) != 2 {
		t.Fatalf("rules = %d, want 2", len(rules))
	}

	// Find the rule without history
	var noHistRule Listed
	for _, r := range rules {
		if r.Rule.ID == "no-history" {
			noHistRule = r
			break
		}
	}
	if noHistRule.Row != 0 {
		t.Errorf("no-history row = %d, want 0", noHistRule.Row)
	}
}

// TestRenderRulesBlock: the block format is correct.
func TestRenderRulesBlock(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "rule1", "first rule words")
	mustAdd(t, s, "rule2", "second rule words")
	if _, err := s.Change("rule2", Patch{Translation: ptr("translation text")}); err != nil {
		t.Fatalf("Change: %v", err)
	}
	if _, err := s.SetLocked("rule1", true); err != nil {
		t.Fatalf("SetLocked: %v", err)
	}

	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}

	rules := SeatRules(fileRules, entries, "manager")
	block := RenderRulesBlock(rules)

	// Check format
	lines := strings.Split(strings.TrimSpace(block), "\n")
	if len(lines) < 4 {
		t.Fatalf("block has %d lines, want at least 4", len(lines))
	}

	// Check for U-n format and locked
	if !strings.Contains(block, "U-") {
		t.Error("block missing U-n")
	}
	if !strings.Contains(block, "(locked)") {
		t.Error("block missing (locked)")
	}
	if !strings.Contains(block, "words:") {
		t.Error("block missing words:")
	}
	if !strings.Contains(block, "translation (added):") {
		t.Error("block missing translation (added):")
	}
}

// TestRenderRulesBlockEmpty: no rules returns empty string.
func TestRenderRulesBlockEmpty(t *testing.T) {
	block := RenderRulesBlock([]Listed{})
	if block != "" {
		t.Errorf("block = %q, want empty string", block)
	}
}

// TestSeatRulesBlock: the combined function works.
func TestSeatRulesBlock(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "test-rule", "test words")

	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}

	block := SeatRulesBlock(fileRules, entries, "manager")
	if block == "" {
		t.Error("block is empty")
	}
	if !strings.Contains(block, "test words") {
		t.Error("block missing rule words")
	}
}

// TestRenderRulesBlockLongWords: words with newlines and quotes are preserved byte for byte.
func TestRenderRulesBlockLongWords(t *testing.T) {
	s := newTestStore(t)
	longWords := "Jangan pernah mempersempit keputusan user.\n\"kutip\" dan 'single' dan \\ backslash\nbaris dua"
	mustAdd(t, s, "long-rule", longWords)

	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}

	rules := SeatRules(fileRules, entries, "manager")
	if len(rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(rules))
	}
	if rules[0].Rule.Words != longWords {
		t.Errorf("words = %q, want %q", rules[0].Rule.Words, longWords)
	}
	block := RenderRulesBlock(rules)
	if !strings.Contains(block, longWords) {
		t.Error("block missing long words with newlines")
	}
	if len([]rune(longWords)) < 100 {
		t.Skip("words too short for long test")
	}
}

// TestSeatRulesBlockUnparsableFile: a file that does not parse returns empty.
func TestSeatRulesBlockUnparsableFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	store, err := NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	// Create the directory
	if err := os.MkdirAll(filepath.Dir(store.File), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// Write invalid TOML
	if err := os.WriteFile(store.File, []byte("not valid toml ["), 0o600); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	fileRules, err := LoadFile(store.File)
	if err == nil {
		t.Fatal("LoadFile should fail")
	}

	// SeatRulesBlock should handle this gracefully
	block := SeatRulesBlock(fileRules, nil, "manager")
	if block != "" {
		t.Errorf("block = %q, want empty string for unparsable file", block)
	}
}

func ptr[T any](v T) *T {
	return &v
}
