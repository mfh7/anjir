package rules

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestDifferencesAndRecord: a hand edit, a hand-added rule and a hand-removed
// rule are each reported, and record writes exactly one row each.
func TestDifferencesAndRecord(t *testing.T) {
	s := newTestStore(t)
	aRow := mustAdd(t, s, "a", "alpha")
	bRow := mustAdd(t, s, "b", "beta")

	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	a := fileRules["a"]
	a.Words = "alpha hand edit"
	fileRules["a"] = a
	fileRules["c"] = Rule{ID: "c", Seats: AllSeats(), Words: "gamma"}
	delete(fileRules, "b")
	if err := WriteFile(s.File, fileRules); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	_, diffs, err := s.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(diffs) != 3 {
		t.Fatalf("diffs = %v, want 3", diffs)
	}
	byID := make(map[string]Difference, len(diffs))
	for _, d := range diffs {
		byID[d.ID] = d
	}
	if byID["a"].Row != aRow {
		t.Errorf("a row = %d, want %d", byID["a"].Row, aRow)
	}
	if byID["b"].Row != bRow {
		t.Errorf("b row = %d, want %d", byID["b"].Row, bRow)
	}
	if byID["c"].Row != 0 {
		t.Errorf("c row = %d, want no history", byID["c"].Row)
	}
	if !strings.Contains(byID["c"].String(), "no history") {
		t.Errorf("c line = %q, want no history", byID["c"].String())
	}

	results, err := s.Record()
	if err != nil {
		t.Fatalf("Record: %v", err)
	}
	if len(results) != 3 {
		t.Fatalf("Record wrote %d rows, want 3", len(results))
	}
	_, diffs, err = s.List()
	if err != nil {
		t.Fatalf("List after record: %v", err)
	}
	if len(diffs) != 0 {
		t.Fatalf("diffs after record = %v, want none", diffs)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	latest := Latest(entries)
	if latest["a"].State.Words != "alpha hand edit" {
		t.Errorf("a state words = %q", latest["a"].State.Words)
	}
	if latest["c"].State.Words != "gamma" {
		t.Errorf("c state words = %q", latest["c"].State.Words)
	}
	if !latest["b"].State.Retired {
		t.Error("b state is not retired")
	}
	again, err := s.Record()
	if err != nil || len(again) != 0 {
		t.Fatalf("second Record = %v, %v; want no rows", again, err)
	}
}

// TestConcurrentAdds: two writers of different ids both survive in the file and
// the history, and record then finds no difference.
func TestConcurrentAdds(t *testing.T) {
	s := newTestStore(t)
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for _, id := range []string{"one", "two"} {
		wg.Add(1)
		go func(id string) {
			defer wg.Done()
			_, err := s.Add(Rule{ID: id, Seats: AllSeats(), Words: id})
			errs <- err
		}(id)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Add: %v", err)
		}
	}
	fileRules, err := LoadFile(s.File)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	if len(fileRules) != 2 {
		t.Fatalf("file rules = %v, want both", fileRules)
	}
	entries, err := LoadHistory(s.DB)
	if err != nil {
		t.Fatalf("LoadHistory: %v", err)
	}
	latest := Latest(entries)
	if _, ok := latest["one"]; !ok {
		t.Error("history has no row for one")
	}
	if _, ok := latest["two"]; !ok {
		t.Error("history has no row for two")
	}
	if diffs := Differences(fileRules, entries); len(diffs) != 0 {
		t.Fatalf("diffs = %v, want none", diffs)
	}
}

// TestHeldClaim: a held claim makes a second writer fail without writing, and
// the claim is released after an error.
func TestHeldClaim(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	l, owner, err := s.acquire()
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	old := claimWait
	claimWait = 100 * time.Millisecond
	defer func() { claimWait = old }()
	before := fileBytes(t, s)
	count := historyCount(t, s)
	if _, err := s.Add(Rule{ID: "b", Seats: AllSeats(), Words: "two"}); err == nil {
		t.Fatal("Add succeeded while the claim was held")
	}
	if after := fileBytes(t, s); string(after) != string(before) {
		t.Error("file changed while the claim was held")
	}
	if after := historyCount(t, s); after != count {
		t.Errorf("history grew from %d to %d while the claim was held", count, after)
	}
	if _, err := l.ReleaseClaim(claimKey, owner); err != nil {
		t.Fatalf("ReleaseClaim: %v", err)
	}
	l.Close()
	if _, err := s.Add(Rule{ID: "b", Seats: AllSeats(), Words: "two"}); err != nil {
		t.Fatalf("Add after release: %v", err)
	}
}

// TestClaimReleasedAfterError: a refused command releases the claim.
func TestClaimReleasedAfterError(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	if _, err := s.Add(Rule{ID: "a", Seats: AllSeats(), Words: "again"}); err == nil {
		t.Fatal("duplicate Add: no error")
	}
	old := claimWait
	claimWait = 100 * time.Millisecond
	defer func() { claimWait = old }()
	l, owner, err := s.acquire()
	if err != nil {
		t.Fatalf("acquire after a refused command: %v", err)
	}
	if _, err := l.ReleaseClaim(claimKey, owner); err != nil {
		t.Fatalf("ReleaseClaim: %v", err)
	}
	l.Close()
}

// TestListNeverWrites: ls leaves the file and the history untouched.
func TestListNeverWrites(t *testing.T) {
	s := newTestStore(t)
	mustAdd(t, s, "a", "one")
	before := fileBytes(t, s)
	fi, err := os.Stat(s.File)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	count := historyCount(t, s)
	if _, _, err := s.List(); err != nil {
		t.Fatalf("List: %v", err)
	}
	if after := fileBytes(t, s); string(after) != string(before) {
		t.Error("List changed the file")
	}
	after, err := os.Stat(s.File)
	if err != nil {
		t.Fatalf("stat after: %v", err)
	}
	if !after.ModTime().Equal(fi.ModTime()) {
		t.Error("List changed the file time")
	}
	if got := historyCount(t, s); got != count {
		t.Errorf("List changed the history from %d to %d", count, got)
	}
}
