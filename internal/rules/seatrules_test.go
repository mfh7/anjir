package rules

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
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

// TestSeatRulesLatestUN: the exact U-n of the latest history row is returned
// after an add and a change.
func TestSeatRulesLatestUN(t *testing.T) {
	s := newTestStore(t)
	// Add a rule (creates U-1)
	mustAdd(t, s, "tracked-rule", "initial words")
	// Change the rule (creates U-2, which should be the latest)
	if _, err := s.Change("tracked-rule", Patch{Words: ptr("changed words")}); err != nil {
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

	rules := SeatRules(fileRules, entries, "manager")
	if len(rules) != 1 {
		t.Fatalf("rules = %d, want 1", len(rules))
	}
	// The latest row should be U-2 (the change)
	if rules[0].Row != 2 {
		t.Errorf("tracked-rule row = %d, want 2 (latest history row)", rules[0].Row)
	}
}

// TestSeatRulesAllAndList: "all" and list seat match work correctly.
func TestSeatRulesAllAndList(t *testing.T) {
	s := newTestStore(t)
	// Rule for all seats
	mustAdd(t, s, "rule-all", "applies to all")
	// Rule for specific seats
	mustAdd(t, s, "rule-specific", "specific seats only")
	if _, err := s.Change("rule-specific", Patch{Seats: ptr(Seats{Names: []string{"manager", "architect"}})}); err != nil {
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

	// Manager should get both rules
	mgrRules := SeatRules(fileRules, entries, "manager")
	if len(mgrRules) != 2 {
		t.Fatalf("manager rules = %d, want 2", len(mgrRules))
	}

	// Code-writer should get only the "all" rule
	writerRules := SeatRules(fileRules, entries, "code-writer")
	if len(writerRules) != 1 {
		t.Fatalf("code-writer rules = %d, want 1", len(writerRules))
	}
	if writerRules[0].Rule.ID != "rule-all" {
		t.Errorf("code-writer rule = %s, want rule-all", writerRules[0].Rule.ID)
	}
}

// TestSeatRulesEmptyBlock: a seat with no rules returns empty string.
func TestSeatRulesEmptyBlock(t *testing.T) {
	s := newTestStore(t)
	// Add a rule only for architect
	mustAdd(t, s, "arch-only", "architect only")
	if _, err := s.Change("arch-only", Patch{Seats: ptr(Seats{Names: []string{"architect"}})}); err != nil {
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

	// Code-writer should have no matching rules
	block := SeatRulesBlock(fileRules, entries, "code-writer")
	if block != "" {
		t.Errorf("block = %q, want empty string for seat with no rules", block)
	}
}

// TestRenderRulesBlock: each rule shows one rule line, the neutral text when
// set, else the translation, else the words; never the words next to a text or
// a translation (D-1592).
func TestRenderRulesBlock(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "rule1", "first rule words")
	mustAdd(t, s, "rule2", "second rule words")
	mustAdd(t, s, "rule3", "kata-kata user")
	if _, err := s.Change("rule2", Patch{Translation: ptr("translation text")}); err != nil {
		t.Fatalf("Change: %v", err)
	}
	if _, err := s.Change("rule3", Patch{Text: ptr("neutral text"), Translation: ptr("words of the user")}); err != nil {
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

	// Each label is the rule's latest history row: three adds, two changes, the lock.
	want := "U-6 rule1 (locked)\nrule: first rule words\n" +
		"U-4 rule2\nrule: translation text\n" +
		"U-5 rule3\nrule: neutral text\n"
	if block != want {
		t.Errorf("block =\n%s\nwant\n%s", block, want)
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
// The fixture is over 100 runes to test long words rendering.
func TestRenderRulesBlockLongWords(t *testing.T) {
	s := newTestStore(t)
	// Fixture over 100 runes with quotes, newlines, and special characters
	longWords := "Jangan pernah mempersempit atau mengubah keputusan user tanpa bertanya dulu.\n\"Kutip ganda\" dan 'single' dan \\ backslash harus utuh.\nBaris ketiga dengan tab\tselesai."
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
	if got := len([]rune(longWords)); got < 100 {
		t.Fatalf("fixture too short: %d runes, want >= 100", got)
	}
}

// TestSeatRulesBlockUnparsableFile: a file that does not parse returns empty.
func TestSeatRulesBlockUnparsableFile(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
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
