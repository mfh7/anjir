package rules

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// newTestStore points HOME at a fresh temp directory and returns the store.
func newTestStore(t *testing.T) *Store {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	s, err := NewStore()
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return s
}

// mustAdd records a rule and fails the test on error.
func mustAdd(t *testing.T, s *Store, id, words string) int64 {
	t.Helper()
	row, err := s.Add(Rule{ID: id, Seats: AllSeats(), Words: words})
	if err != nil {
		t.Fatalf("Add %s: %v", id, err)
	}
	return row
}

// fileBytes reads the rules file, or nil when it is missing.
func fileBytes(t *testing.T, s *Store) []byte {
	t.Helper()
	data, err := os.ReadFile(s.File)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read rules file: %v", err)
	}
	return data
}

// historyCount is the number of rule history rows.
func historyCount(t *testing.T, s *Store) int {
	t.Helper()
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	return len(entries)
}

// TestAddThenLsRoundTripsWords: the words survive byte for byte, the fields
// round-trip, and the history row holds the same state.
func TestAddThenLsRoundTripsWords(t *testing.T) {
	s := newTestStore(t)
	words := "Jangan pernah mempersempit keputusan user.\n\"kutip\" dan 'single' dan \\ backslash\nbaris dua"
	seats, err := ParseSeats("manager,architect")
	if err != nil {
		t.Fatalf("ParseSeats: %v", err)
	}
	rule := Rule{ID: "never-narrow", Seats: seats, Words: words, Translation: "never narrow", Locked: true, Source: "anjir2 D-166"}
	row, err := s.Add(rule)
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if row == 0 {
		t.Fatal("Add returned row 0")
	}
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	got := fileRules["never-narrow"]
	if got.Words != words {
		t.Fatalf("words = %q, want %q", got.Words, words)
	}
	if got.Seats.String() != "manager,architect" || !got.Locked || got.Translation != "never narrow" || got.Source != "anjir2 D-166" {
		t.Fatalf("rule = %+v", got)
	}
	list, diffs, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 || list[0].Row != row || len(diffs) != 0 {
		t.Fatalf("List = %+v, diffs = %v", list, diffs)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if len(entries) != 1 || entries[0].Action != "add" || entries[0].RuleID != "never-narrow" {
		t.Fatalf("history = %+v", entries)
	}
	if entries[0].State.Words != words || entries[0].State.Seats.String() != "manager,architect" {
		t.Fatalf("history state = %+v", entries[0].State)
	}
}

// TestFileModeAndDir: the rules file is 0600 and its directory 0700.
func TestFileModeAndDir(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	fi, err := os.Stat(s.File)
	if err != nil {
		t.Fatalf("stat file: %v", err)
	}
	if !testenv.HasPerm(fi, 0o600) {
		t.Errorf("file mode = %o, want 600", fi.Mode().Perm())
	}
	di, err := os.Stat(filepath.Dir(s.File))
	if err != nil {
		t.Fatalf("stat dir: %v", err)
	}
	if !testenv.HasPerm(di, 0o700) {
		t.Errorf("dir mode = %o, want 700", di.Mode().Perm())
	}
}

// TestMissingFileIsEmpty: a missing rules file is an empty rule set.
func TestMissingFileIsEmpty(t *testing.T) {
	s := newTestStore(t)
	fileRules, err := LoadFile(s.File)
	if err != nil || len(fileRules) != 0 {
		t.Fatalf("LoadFile = %v, %v; want empty", fileRules, err)
	}
	list, diffs, err := s.List()
	if err != nil || len(list) != 0 || len(diffs) != 0 {
		t.Fatalf("List = %v, %v, %v; want empty", list, diffs, err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil || len(entries) != 0 {
		t.Fatalf("LoadHistory = %v, %v; want empty", entries, err)
	}
}

// TestHistoryBeforeFile: when the file write fails after the history row is
// stored, the command says so and ls shows the difference.
func TestHistoryBeforeFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows ignores permission bits, so the directory stays writable")
	}
	if os.Geteuid() == 0 {
		t.Skip("root can write a read-only directory")
	}
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	// The history lives in a writable directory; only the rules file's
	// directory is read-only, so the history row is stored and the file write
	// fails.
	dir := t.TempDir()
	file := filepath.Join(dir, "rules.toml")
	if err := os.WriteFile(file, fileBytes(t, s), 0o600); err != nil {
		t.Fatalf("write rules file: %v", err)
	}
	s = &Store{File: file, DB: s.DB}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	_, err := s.Add(Rule{ID: "b", Seats: AllSeats(), Words: "two"})
	if err == nil {
		t.Fatal("Add succeeded with a read-only directory")
	}
	if !strings.Contains(err.Error(), "history recorded as U-") {
		t.Fatalf("error = %v, want the stored history row named", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatalf("chmod back: %v", err)
	}
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if _, ok := fileRules["b"]; ok {
		t.Fatal("rule b is in the file after a failed write")
	}
	_, diffs, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	found := false
	for _, d := range diffs {
		if d.ID == "b" && d.Row > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("diffs = %v, want rule b with its history row", diffs)
	}
}

// TestChangeLockRetireActions: each command writes one row with the right
// action and state.
func TestChangeLockRetireActions(t *testing.T) {
	s := newTestStore(t)
	addRow := mustAdd(t, s, "a", "one")
	words := "two"
	changeRow, err := s.Change("a", Patch{Words: &words})
	if err != nil {
		t.Fatalf("Change: %v", err)
	}
	lockRow, err := s.SetLocked("a", true)
	if err != nil {
		t.Fatalf("SetLocked true: %v", err)
	}
	unlockRow, err := s.SetLocked("a", false)
	if err != nil {
		t.Fatalf("SetLocked false: %v", err)
	}
	retireRow, err := s.Retire("a")
	if err != nil {
		t.Fatalf("Retire: %v", err)
	}
	if !(addRow < changeRow && changeRow < lockRow && lockRow < unlockRow && unlockRow < retireRow) {
		t.Fatalf("rows are not increasing: %d %d %d %d %d", addRow, changeRow, lockRow, unlockRow, retireRow)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	want := []string{"add", "change", "lock", "unlock", "retire"}
	if len(entries) != len(want) {
		t.Fatalf("history = %+v, want %d rows", entries, len(want))
	}
	for i, action := range want {
		if entries[i].Action != action {
			t.Errorf("row %d action = %q, want %q", i, entries[i].Action, action)
		}
	}
	if entries[1].State.Words != "two" {
		t.Errorf("change state words = %q", entries[1].State.Words)
	}
	if !entries[2].State.Locked || entries[3].State.Locked {
		t.Errorf("lock states = %v, %v", entries[2].State.Locked, entries[3].State.Locked)
	}
	if !entries[4].State.Retired {
		t.Error("retire state is not retired")
	}
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if _, ok := fileRules["a"]; ok {
		t.Fatal("rule a is still in the file after retire")
	}
}

// TestRefusalsLeaveState: every refusal leaves the file and the history as they
// were.
func TestRefusalsLeaveState(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	mustAdd(t, s, "b", "two")
	if _, err := s.SetLocked("b", true); err != nil {
		t.Fatalf("lock b: %v", err)
	}
	same := "one"
	blank := "  "
	cases := []struct {
		name string
		run  func() error
	}{
		{"bad id", func() error { _, err := s.Add(Rule{ID: "Bad_ID", Seats: AllSeats(), Words: "x"}); return err }},
		{"duplicate add", func() error { _, err := s.Add(Rule{ID: "a", Seats: AllSeats(), Words: "x"}); return err }},
		{"blank words", func() error { _, err := s.Add(Rule{ID: "c", Seats: AllSeats(), Words: blank}); return err }},
		{"unknown change", func() error { _, err := s.Change("zzz", Patch{Words: &same}); return err }},
		{"no-op change", func() error { _, err := s.Change("a", Patch{Words: &same}); return err }},
		{"no-op lock", func() error { _, err := s.SetLocked("b", true); return err }},
		{"no-op unlock", func() error { _, err := s.SetLocked("a", false); return err }},
		{"unknown retire", func() error { _, err := s.Retire("zzz"); return err }},
	}
	for _, c := range cases {
		before := fileBytes(t, s)
		count := historyCount(t, s)
		if err := c.run(); err == nil {
			t.Errorf("%s: no error", c.name)
		}
		if after := fileBytes(t, s); string(after) != string(before) {
			t.Errorf("%s: file changed", c.name)
		}
		if after := historyCount(t, s); after != count {
			t.Errorf("%s: history grew from %d to %d", c.name, count, after)
		}
	}
	// A file that does not parse refuses every writing command and is untouched.
	if err := os.WriteFile(s.File, []byte("not toml ["), 0o600); err != nil {
		t.Fatalf("write broken file: %v", err)
	}
	before := fileBytes(t, s)
	count := historyCount(t, s)
	if _, err := s.Add(Rule{ID: "c", Seats: AllSeats(), Words: "x"}); err == nil {
		t.Error("add on a broken file: no error")
	}
	if after := fileBytes(t, s); string(after) != string(before) {
		t.Error("broken file changed")
	}
	if after := historyCount(t, s); after != count {
		t.Errorf("broken file: history grew from %d to %d", count, after)
	}
}

// TestLongWordsHistory: the full state is stored even when the JSON answer is
// longer than the decisions table's 2000-rune AddDecision cap.
func TestLongWordsHistory(t *testing.T) {
	s := newTestStore(t)
	words := strings.Repeat("a", 2500) + "\nbaris dua"
	row, err := s.Add(Rule{ID: "long", Seats: AllSeats(), Words: words})
	if err != nil {
		t.Fatalf("Add long words: %v", err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	if len(entries) != 1 || entries[0].Row != row || entries[0].State.Words != words {
		t.Fatalf("history did not keep the full words: %+v", entries)
	}
	_, diffs, err := s.List()
	if err != nil || len(diffs) != 0 {
		t.Fatalf("List = %v, %v; want no difference", diffs, err)
	}
}

// TestSeatsAllVsListAll: the string "all" and the list ["all"] are different
// applicability, so a hand edit between them is a difference.
func TestSeatsAllVsListAll(t *testing.T) {
	s := newTestStore(t)
	row := mustAdd(t, s, "a", "one")
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	rule := fileRules["a"]
	rule.Seats = Seats{Names: []string{"all"}}
	fileRules["a"] = rule
	if err := WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	_, diffs, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(diffs) != 1 || diffs[0].ID != "a" || diffs[0].Row != row {
		t.Fatalf("diffs = %v, want rule a with U-%d", diffs, row)
	}
	results, err := s.Record()
	if err != nil || len(results) != 1 {
		t.Fatalf("Record = %v, %v; want one row", results, err)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	latest := Latest(entries)
	if latest["a"].State.Seats.All || len(latest["a"].State.Seats.Names) != 1 || latest["a"].State.Seats.Names[0] != "all" {
		t.Fatalf("recorded seats = %+v, want the list [all]", latest["a"].State.Seats)
	}
}

// TestHistoryFileMode: the user ledger is 0600, like the rules file.
func TestHistoryFileMode(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	fi, err := os.Stat(s.DB)
	if err != nil {
		t.Fatalf("stat history: %v", err)
	}
	if !testenv.HasPerm(fi, 0o600) {
		t.Errorf("history mode = %o, want 600", fi.Mode().Perm())
	}
}

// TestInvalidHandEditedID: a hand-edited id that breaks the id rule is refused
// by record and change, and no history row is written.
func TestInvalidHandEditedID(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	fileRules["Bad_ID"] = Rule{ID: "Bad_ID", Seats: AllSeats(), Words: "bad"}
	if err := WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	count := historyCount(t, s)
	if _, err := s.Record(); err == nil {
		t.Error("Record accepted an invalid hand-edited id")
	}
	words := "changed"
	if _, err := s.Change("Bad_ID", Patch{Words: &words}); err == nil {
		t.Error("Change accepted an invalid hand-edited id")
	}
	if got := historyCount(t, s); got != count {
		t.Errorf("history grew from %d to %d", count, got)
	}
}
