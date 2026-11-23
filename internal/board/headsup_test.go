package board

import (
	"database/sql"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// TestSeatOddParsesTheRow: the taskless seat row parses into its five parts,
// and the two forms the board must not read give false. 7065 is the real row
// (taskless, written by seat/odd_act.go:75).
func TestSeatOddParsesTheRow(t *testing.T) {
	cases := []struct {
		name string
		line string
		want SeatOdd
		ok   bool
	}{
		{
			name: "row 7065",
			line: "odd-output w8:p1 O2: cycling screen in the manager pane; interrupted",
			want: SeatOdd{Seat: "manager", Pane: "w8:p1", Kind: "O2", What: "cycling screen", Outcome: "interrupted"},
			ok:   true,
		},
		{
			name: "an O3 notice only row",
			line: "odd-output p-architect O3: frozen behind a timer in the architect pane; frozen screen: notice only",
			want: SeatOdd{Seat: "architect", Pane: "p-architect", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"},
			ok:   true,
		},
		{
			name: "an outcome that holds a semicolon",
			line: "odd-output w8:p1 O1: degenerate output in the manager pane; interrupt failed: herdr: exit 1; pane gone",
			want: SeatOdd{Seat: "manager", Pane: "w8:p1", Kind: "O1", What: "degenerate output", Outcome: "interrupt failed: herdr: exit 1; pane gone"},
			ok:   true,
		},
		{
			name: "a run row",
			line: "odd-output w8:p1D3 O3: frozen behind a timer [run:1328]",
			ok:   false,
		},
		{
			name: "a dry-run row",
			line: "odd-output p-manager O1: degenerate output in the manager pane; dry-run: not interrupted [dry-run]",
			ok:   false,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := seatOddOf(c.line)
			if ok != c.ok || got != c.want {
				t.Errorf("seatOddOf(%q) = %+v, %v; want %+v, %v", c.line, got, ok, c.want, c.ok)
			}
		})
	}
}

// seatOddRow is one taskless seat odd row a test stages: its line and the time
// it was written.
type seatOddRow struct {
	line string
	at   time.Time
}

// stageSeatOdd writes the rows as taskless watchdog events of a fresh repo's
// ledger and stamps each one with its time, because AddEvent takes the wall
// clock and the board's window reads the stored time. It returns the repo.
func stageSeatOdd(t *testing.T, rows []seatOddRow) string {
	t.Helper()
	repo := t.TempDir()
	path := filepath.Join(repo, ledgerRel)
	l, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if err := l.AddEvent("", "watchdog", r.line); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, r := range rows {
		res, err := db.Exec("UPDATE events SET time = ? WHERE line = ?", r.at.UTC().Format(time.RFC3339), r.line)
		if err != nil {
			t.Fatal(err)
		}
		if n, err := res.RowsAffected(); err != nil || n != 1 {
			t.Fatalf("stamp %q: %d rows, err %v; want 1", r.line, n, err)
		}
	}
	return repo
}

// TestSeatOddNewestPerSeatInWindow: the board shows one row per seat, the newest
// inside seatOddShowFor, and leaves out a row that fell out of the window, a
// run's mark and a dry-run row. The seats come out manager, architect, then the
// others by name.
func TestSeatOddNewestPerSeatInWindow(t *testing.T) {
	now := time.Now().UTC()
	managerOld := "odd-output w8:p1 O1: degenerate output in the manager pane; interrupted"
	managerNew := "odd-output w8:p1 O2: cycling screen in the manager pane; interrupted"
	architect := "odd-output p-architect O3: frozen behind a timer in the architect pane; frozen screen: notice only"
	writerOld := "odd-output w8:p2 O2: cycling screen in the code-writer pane; interrupted"
	reviewer := "odd-output w8:p3 O3: frozen behind a timer in the code-reviewer pane; interrupted"
	other := "odd-output w8:p4 O1: degenerate output in the other-seat pane; interrupted"
	runRow := "odd-output w8:p1D3 O3: frozen behind a timer [run:1328]"
	architectDry := "odd-output p-architect O1: degenerate output in the architect pane; dry-run: not interrupted [dry-run]"
	repo := stageSeatOdd(t, []seatOddRow{
		{managerOld, now.Add(-4 * time.Minute)},
		{writerOld, now.Add(-11 * time.Minute)},
		{managerNew, now.Add(-1 * time.Minute)},
		{architect, now.Add(-3 * time.Minute)},
		{reviewer, now.Add(-6 * time.Minute)},
		{other, now.Add(-5 * time.Minute)},
		{runRow, now.Add(-2 * time.Minute)},
		{architectDry, now.Add(-2 * time.Minute)},
	})
	s, err := LoadWith(repo, Options{Now: now})
	if err != nil {
		t.Fatalf("LoadWith: %v", err)
	}
	want := []SeatOdd{
		{Seat: "manager", Pane: "w8:p1", Kind: "O2", What: "cycling screen", Outcome: "interrupted"},
		{Seat: "architect", Pane: "p-architect", Kind: "O3", What: "frozen behind a timer", Outcome: "frozen screen: notice only"},
		{Seat: "code-reviewer", Pane: "w8:p3", Kind: "O3", What: "frozen behind a timer", Outcome: "interrupted"},
		{Seat: "other-seat", Pane: "w8:p4", Kind: "O1", What: "degenerate output", Outcome: "interrupted"},
	}
	if !slices.Equal(s.SeatOdd, want) {
		t.Errorf("SeatOdd = %+v, want %+v", s.SeatOdd, want)
	}
	if !s.Empty {
		t.Error("Empty = false for a ledger with no task; the seat rows do not fill the board")
	}
}

// TestApplyLockOwner: the owner comes back while the claim holds, and nothing
// comes back for a lapsed claim, a value that does not parse or no value.
func TestApplyLockOwner(t *testing.T) {
	now := time.Unix(1900000000, 0)
	cases := []struct{ name, value, want string }{
		{"held", "1900000060:T-562", "T-562"},
		{"expired", "1899999999:T-562", ""},
		{"lapses at the second", "1900000000:T-562", ""},
		{"no expiry", "T-562", ""},
		{"expiry is not a number", "soon:T-562", ""},
		{"no owner", "1900000060:", ""},
		{"unset", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := applyLockOwner(c.value, now); got != c.want {
				t.Errorf("applyLockOwner(%q) = %q, want %q", c.value, got, c.want)
			}
		})
	}
}

// TestSnapshotReadsApplyLock: LoadWith reads the repo's apply lock from the
// ledger: empty with no claim, the claimant's id while the claim holds, empty
// again after the claim is released.
func TestSnapshotReadsApplyLock(t *testing.T) {
	repo := t.TempDir()
	path := filepath.Join(repo, ledgerRel)

	l, err := ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if s, err := LoadWith(repo, Options{}); err != nil || s.ApplyLock != "" {
		t.Fatalf("no claim: ApplyLock = %q, err %v; want empty", s.ApplyLock, err)
	}

	l, err = ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := l.Claim(applyLockKey, "T-562", 10*time.Minute); err != nil || !ok {
		t.Fatalf("Claim = %v, %v; want the claim", ok, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := LoadWith(repo, Options{})
	if err != nil {
		t.Fatalf("LoadWith: %v", err)
	}
	if s.ApplyLock != "T-562" {
		t.Errorf("ApplyLock = %q, want T-562", s.ApplyLock)
	}

	l, err = ledger.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := l.ReleaseClaim(applyLockKey, "T-562"); err != nil || !ok {
		t.Fatalf("ReleaseClaim = %v, %v; want the release", ok, err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = LoadWith(repo, Options{})
	if err != nil {
		t.Fatalf("LoadWith: %v", err)
	}
	if s.ApplyLock != "" {
		t.Errorf("ApplyLock after the release = %q, want empty", s.ApplyLock)
	}
}
