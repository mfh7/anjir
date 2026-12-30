package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/rules"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// ruleFixture points HOME at a temp directory and returns the store and the
// store function the command uses.
func ruleFixture(t *testing.T) (*rules.Store, storeFunc) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, err := rules.NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s, func() (*rules.Store, error) { return s, nil }
}

// runRuleWith runs runRule and returns what was printed and the error.
func runRuleWith(t *testing.T, newStore storeFunc, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := runRule(args, &out, newStore)
	return out.String(), err
}

// TestRuleAddThenLs: add prints the row, and ls shows the words in full, the
// labelled translation and the history row.
func TestRuleAddThenLs(t *testing.T) {
	s, newStore := ruleFixture(t)
	words := "Jangan pernah mempersempit keputusan user.\n\"kutip\" dan \\ backslash"
	out, err := runRuleWith(t, newStore, "add", "never-narrow", "--words", words,
		"--seats", "manager,architect", "--translation", "never narrow",
		"--locked", "--source", "anjir2 D-166")
	if err != nil {
		t.Fatalf("add: %v", err)
	}
	if out != "U-1 rule add never-narrow\n" {
		t.Fatalf("add output = %q", out)
	}
	out, err = runRuleWith(t, newStore, "ls")
	if err != nil {
		t.Fatalf("ls: %v", err)
	}
	for _, want := range []string{words, "translation (added):", "never narrow", "seats=manager,architect", "locked=true", "source=anjir2 D-166", "U-1"} {
		if !strings.Contains(out, want) {
			t.Errorf("ls output does not contain %q:\n%s", want, out)
		}
	}
	out, err = runRuleWith(t, newStore, "ls", "--json")
	if err != nil {
		t.Fatalf("ls --json: %v", err)
	}
	var doc struct {
		Rules []struct {
			ID          string `json:"id"`
			Words       string `json:"words"`
			Translation string `json:"translation"`
			History     string `json:"history"`
		} `json:"rules"`
		Differences []string `json:"differences"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("ls --json output: %v\n%s", err, out)
	}
	if len(doc.Rules) != 1 || doc.Rules[0].ID != "never-narrow" || doc.Rules[0].Words != words ||
		doc.Rules[0].Translation != "never narrow" || doc.Rules[0].History != "U-1" || len(doc.Differences) != 0 {
		t.Fatalf("ls --json = %+v", doc)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if fileRules["never-narrow"].Words != words {
		t.Fatalf("stored words = %q, want %q", fileRules["never-narrow"].Words, words)
	}
}

// TestRuleAddWordsFile: --words-file keeps the file's bytes.
func TestRuleAddWordsFile(t *testing.T) {
	s, newStore := ruleFixture(t)
	words := "baris satu\nbaris dua \"kutip\"\n"
	path := filepath.Join(t.TempDir(), "words.txt")
	if err := os.WriteFile(path, []byte(words), 0o600); err != nil {
		t.Fatalf("write words file: %v", err)
	}
	if _, err := runRuleWith(t, newStore, "add", "from-file", "--words-file", path); err != nil {
		t.Fatalf("add: %v", err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if fileRules["from-file"].Words != words {
		t.Fatalf("words = %q, want %q", fileRules["from-file"].Words, words)
	}
}

// TestRuleChangeLockRetire: each command prints its row and changes the file.
func TestRuleChangeLockRetire(t *testing.T) {
	s, newStore := ruleFixture(t)
	if _, err := runRuleWith(t, newStore, "add", "a", "--words", "one"); err != nil {
		t.Fatalf("add: %v", err)
	}
	out, err := runRuleWith(t, newStore, "change", "a", "--words", "two", "--seats", "all", "--translation", "dua", "--source", "src")
	if err != nil || out != "U-2 rule change a\n" {
		t.Fatalf("change = %q, %v", out, err)
	}
	out, err = runRuleWith(t, newStore, "lock", "a")
	if err != nil || out != "U-3 rule lock a\n" {
		t.Fatalf("lock = %q, %v", out, err)
	}
	out, err = runRuleWith(t, newStore, "lock", "a", "--off")
	if err != nil || out != "U-4 rule unlock a\n" {
		t.Fatalf("lock --off = %q, %v", out, err)
	}
	out, err = runRuleWith(t, newStore, "retire", "a")
	if err != nil || out != "U-5 rule retire a\n" {
		t.Fatalf("retire = %q, %v", out, err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if _, ok := fileRules["a"]; ok {
		t.Fatal("rule a is still in the file")
	}
	entries, err := rules.LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	want := []string{"add", "change", "lock", "unlock", "retire"}
	if len(entries) != len(want) {
		t.Fatalf("history = %+v", entries)
	}
	for i, action := range want {
		if entries[i].Action != action {
			t.Errorf("row %d action = %q, want %q", i, entries[i].Action, action)
		}
	}
}

// TestRuleText: --text on add and change stores the neutral text next to the
// words, which stay byte for byte; ls and ls --json show both.
func TestRuleText(t *testing.T) {
	s, newStore := ruleFixture(t)
	if _, err := runRuleWith(t, newStore, "add", "a", "--words", "kata user", "--text", "first text"); err != nil {
		t.Fatalf("add: %v", err)
	}
	out, err := runRuleWith(t, newStore, "change", "a", "--text", "second text")
	if err != nil || out != "U-2 rule change a\n" {
		t.Fatalf("change = %q, %v", out, err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if r := fileRules["a"]; r.Words != "kata user" || r.Text != "second text" {
		t.Fatalf("stored rule = %+v, want the words kept and the second text", r)
	}
	out, err = runRuleWith(t, newStore, "ls")
	if err != nil || !strings.Contains(out, "words:\nkata user\ntext:\nsecond text\n") {
		t.Fatalf("ls = %q, %v; want the words, then the text", out, err)
	}
	out, err = runRuleWith(t, newStore, "ls", "--json")
	if err != nil {
		t.Fatalf("ls --json: %v", err)
	}
	var doc struct {
		Rules []struct {
			Words string `json:"words"`
			Text  string `json:"text"`
		} `json:"rules"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || len(doc.Rules) != 1 ||
		doc.Rules[0].Words != "kata user" || doc.Rules[0].Text != "second text" {
		t.Fatalf("ls --json = %+v, %v", doc, err)
	}
	if _, err := runRuleWith(t, newStore, "change", "a", "--text", "second text"); err == nil ||
		err.Error() != "rule a change changes nothing" {
		t.Fatalf("same text change = %v, want the changes-nothing refusal", err)
	}
}

// TestRuleRefusals: a bad command line or a refused change writes nothing.
func TestRuleRefusals(t *testing.T) {
	s, newStore := ruleFixture(t)
	if _, err := runRuleWith(t, newStore, "add", "a", "--words", "one"); err != nil {
		t.Fatalf("add: %v", err)
	}
	before, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}
	count := len(mustHistory(t, s))
	cases := [][]string{
		{"add", "Bad_ID", "--words", "x"},
		{"add", "a", "--words", "x"},
		{"add", "b", "--words", "  "},
		{"add", "b"},
		{"add", "b", "--words", "x", "--words-file", "x"},
		{"change", "zzz", "--words", "x"},
		{"change", "a"},
		{"change", "a", "--words", "one"},
		{"lock", "zzz"},
		{"lock", "a", "--off"},
		{"retire", "zzz"},
		{"ls", "extra"},
		{"record", "extra"},
		{"nope"},
	}
	for _, args := range cases {
		if _, err := runRuleWith(t, newStore, args...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
	after, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatalf("read file after: %v", err)
	}
	if string(after) != string(before) {
		t.Error("a refused command changed the file")
	}
	if got := len(mustHistory(t, s)); got != count {
		t.Errorf("a refused command grew the history from %d to %d", count, got)
	}
	// A file that does not parse refuses a writing command and is untouched.
	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	if _, err := runRuleWith(t, newStore, "add", "b", "--words", "x"); err == nil {
		t.Error("add on a broken file: no error")
	}
	broken, err := os.ReadFile(s.File)
	if err != nil {
		t.Fatalf("read broken file: %v", err)
	}
	if string(broken) != "not toml [" {
		t.Error("a refused command changed the broken file")
	}
}

// mustHistory returns the rule history rows.
func mustHistory(t *testing.T, s *rules.Store) []rules.Entry {
	t.Helper()
	entries, err := rules.LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	return entries
}

// TestRuleRecord: record writes one row per difference and then reports
// agreement.
func TestRuleRecord(t *testing.T) {
	s, newStore := ruleFixture(t)
	if _, err := runRuleWith(t, newStore, "add", "a", "--words", "alpha"); err != nil {
		t.Fatalf("add: %v", err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	a := fileRules["a"]
	a.Words = "alpha hand edit"
	fileRules["a"] = a
	fileRules["c"] = rules.Rule{ID: "c", Seats: rules.AllSeats(), Words: "gamma"}
	if err := rules.WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	out, err := runRuleWith(t, newStore, "record")
	if err != nil {
		t.Fatalf("record: %v", err)
	}
	if !strings.Contains(out, "rule record a") || !strings.Contains(out, "rule record c") {
		t.Fatalf("record output = %q", out)
	}
	out, err = runRuleWith(t, newStore, "record")
	if err != nil {
		t.Fatalf("second record: %v", err)
	}
	if !strings.Contains(out, "agree") {
		t.Fatalf("second record output = %q, want agreement", out)
	}
}

// TestRuleUsage: a bare rule command and an unknown subcommand print the usage.
func TestRuleUsage(t *testing.T) {
	_, newStore := ruleFixture(t)
	for _, args := range [][]string{{}, {"nope"}} {
		out, err := runRuleWith(t, newStore, args...)
		if err == nil || !strings.Contains(err.Error(), "usage: anjir2 rule add") {
			t.Errorf("%v = %q, %v; want the usage", args, out, err)
		}
	}
}

// TestRuleAddLongWords: the CLI stores words longer than the decisions table's
// 2000-rune AddDecision cap.
func TestRuleAddLongWords(t *testing.T) {
	s, newStore := ruleFixture(t)
	words := strings.Repeat("a", 2500)
	if _, err := runRuleWith(t, newStore, "add", "long", "--words", words); err != nil {
		t.Fatalf("add long words: %v", err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if fileRules["long"].Words != words {
		t.Fatalf("file words length = %d, want %d", len(fileRules["long"].Words), len(words))
	}
	entries := mustHistory(t, s)
	if len(entries) != 1 || entries[0].State.Words != words {
		t.Fatalf("history did not keep the full words")
	}
}

// TestRuleInvalidHandEditedID: record and change refuse an id that a hand edit
// put in the file, and write no history row.
func TestRuleInvalidHandEditedID(t *testing.T) {
	s, newStore := ruleFixture(t)
	if _, err := runRuleWith(t, newStore, "add", "a", "--words", "one"); err != nil {
		t.Fatalf("add: %v", err)
	}
	fileRules, err := rules.LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	fileRules["Bad_ID"] = rules.Rule{ID: "Bad_ID", Seats: rules.AllSeats(), Words: "bad"}
	if err := rules.WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	before := len(mustHistory(t, s))
	if _, err := runRuleWith(t, newStore, "record"); err == nil {
		t.Error("record accepted an invalid hand-edited id")
	}
	if _, err := runRuleWith(t, newStore, "change", "Bad_ID", "--words", "x"); err == nil {
		t.Error("change accepted an invalid hand-edited id")
	}
	if got := len(mustHistory(t, s)); got != before {
		t.Errorf("history grew from %d to %d", before, got)
	}
}
