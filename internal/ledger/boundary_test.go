package ledger

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The decision limits count runes, not bytes, and a value of exactly the limit
// is accepted. "é" is one rune of two bytes, so each limit is reached with
// fewer bytes than the limit.
func TestDecisionLimitsAreInclusiveAndCountRunes(t *testing.T) {
	l := openTestLedger(t)
	runes := func(n int) string { return strings.Repeat("é", n) }

	if _, err := l.AddOpenDecision(runes(maxDecisionQuestion), runes(maxDecisionWhy)); err != nil {
		t.Fatalf("question of %d runes and why of %d runes refused: %v", maxDecisionQuestion, maxDecisionWhy, err)
	}
	if _, err := l.AddOpenDecision(runes(maxDecisionQuestion+1), ""); err == nil {
		t.Fatalf("question of %d runes accepted", maxDecisionQuestion+1)
	}
	if _, err := l.AddOpenDecision("why over", runes(maxDecisionWhy+1)); err == nil {
		t.Fatalf("why of %d runes accepted", maxDecisionWhy+1)
	}
	id, err := l.AddOpenDecision("answer me", "")
	if err != nil {
		t.Fatalf("AddOpenDecision: %v", err)
	}
	if err := l.AnswerDecision(id, runes(maxDecisionAnswer+1), "user"); err == nil {
		t.Fatalf("answer of %d runes accepted", maxDecisionAnswer+1)
	}
	if err := l.AnswerDecision(id, runes(maxDecisionAnswer), "user"); err != nil {
		t.Fatalf("answer of %d runes refused: %v", maxDecisionAnswer, err)
	}
}

// resolvePath follows a symlink whose target does not exist yet: it returns the
// target path, not the link. A plain path that does not exist is returned as it
// is.
func TestResolvePathFollowsADanglingLink(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(dir, "abs-missing")
	if err := os.Symlink("missing", filepath.Join(dir, "rel-link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(abs, filepath.Join(dir, "abs-link")); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		path string
		want string
	}{
		{"relative dangling link", filepath.Join(dir, "rel-link"), filepath.Join(dir, "missing")},
		{"absolute dangling link", filepath.Join(dir, "abs-link"), abs},
		{"plain missing path", filepath.Join(dir, "plain"), filepath.Join(dir, "plain")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolvePath(tc.path)
			if err != nil {
				t.Fatalf("resolvePath(%q): %v", tc.path, err)
			}
			if got != tc.want {
				t.Fatalf("resolvePath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

// A line of exactly the limit is kept as given: AddEvent truncates only above
// 1000 runes. The line starts with an invalid UTF-8 byte, which counts as one
// rune; a copy made through runes would rewrite that byte, so the stored text
// shows whether the line was kept as given. Valid text of the same length is
// stored unchanged too, and one rune more is cut to the limit.
func TestEventLineLimitIsInclusive(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("limit", "one-shot", "rig/limit")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	atLimit := "\xff" + strings.Repeat("a", 999)
	if n := len([]rune(atLimit)); n != 1000 {
		t.Fatalf("test line has %d runes, want 1000", n)
	}
	if err := l.AddEvent(id, "watchdog", atLimit); err != nil {
		t.Fatalf("AddEvent at the limit: %v", err)
	}
	valid := strings.Repeat("b", 1000)
	if err := l.AddEvent(id, "watchdog", valid); err != nil {
		t.Fatalf("AddEvent valid at the limit: %v", err)
	}
	if err := l.AddEvent(id, "watchdog", strings.Repeat("c", 1001)); err != nil {
		t.Fatalf("AddEvent over the limit: %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) != 3 {
		t.Fatalf("got %d events, want 3", len(events))
	}
	if events[0].Line != atLimit {
		t.Errorf("line at the limit was rewritten: got %q, want %q", events[0].Line, atLimit)
	}
	if events[1].Line != valid {
		t.Errorf("valid line at the limit changed: got %d runes", len([]rune(events[1].Line)))
	}
	if n := len([]rune(events[2].Line)); n != 1000 {
		t.Errorf("line over the limit has %d runes, want 1000", n)
	}
}

// CloseTask keeps a reason of exactly 200 runes as given and cuts one rune
// more. The reason starts with an invalid UTF-8 byte, so a copy made through
// runes would be visible in the stored close event.
func TestCloseReasonLimitIsInclusive(t *testing.T) {
	l := openTestLedger(t)
	id, err := l.NewTask("close", "one-shot", "rig/close")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	atLimit := "\xff" + strings.Repeat("r", 199)
	if n := len([]rune(atLimit)); n != 200 {
		t.Fatalf("test reason has %d runes, want 200", n)
	}
	if err := l.CloseTask(id, atLimit); err != nil {
		t.Fatalf("CloseTask at the limit: %v", err)
	}
	events, err := l.Events(id)
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("got %d events, want 1", len(events))
	}
	if events[0].Line != atLimit {
		t.Errorf("reason at the limit was rewritten: got %q, want %q", events[0].Line, atLimit)
	}
}

// An up-to-date ledger opens without the write lock: migrate returns at once
// while another connection holds BEGIN IMMEDIATE on the same file. Taking the
// lock first would wait for it and fail.
func TestMigrateAtLatestVersionTakesNoWriteLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ledger.db")
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })

	other, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open second handle: %v", err)
	}
	t.Cleanup(func() { other.Close() })
	ctx := context.Background()
	conn, err := other.Conn(ctx)
	if err != nil {
		t.Fatalf("second connection: %v", err)
	}
	t.Cleanup(func() {
		conn.ExecContext(ctx, "ROLLBACK")
		conn.Close()
	})
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		t.Fatalf("hold the write lock: %v", err)
	}

	if err := migrate(l.db); err != nil {
		t.Fatalf("migrate on an up-to-date ledger while another writer holds the lock: %v", err)
	}
}

// StripMarkers removes " [marker]" and keeps the text after the closing ']'.
func TestStripMarkersKeepsTheTextAfterAMarker(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"x [run:5] y", "x y"},
		{" [fp:ab] tail", " tail"},
		{"a [dry-run] b", "a b"},
		{"x [run:5 y", "x [run:5 y"},
	}
	for _, tc := range cases {
		if got := StripMarkers(tc.in); got != tc.want {
			t.Errorf("StripMarkers(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}
