package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// staleTask makes one task in the given status and returns its id.
func staleTask(t *testing.T, l *ledger.Ledger, status string) string {
	t.Helper()
	id, err := l.NewTask("Stale notice fixture", "one-shot", "b")
	if err != nil {
		t.Fatalf("new task: %v", err)
	}
	if err := l.SetStatus(id, status); err != nil {
		t.Fatalf("set status %s: %v", status, err)
	}
	return id
}

// staleRepo makes a git repository whose directory base is base and returns
// its path: staleStopNotice reads the tag from the main worktree's base.
func staleRepo(t *testing.T, base string) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	dir := filepath.Join(t.TempDir(), base)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	return dir
}

// TestStaleStopNotice checks the drop rule of a queued stop notice (D-566): only
// the stop notice of a task that is no longer stopped is stale.
func TestStaleStopNotice(t *testing.T) {
	l := boardTestLedger(t)
	stale := staleStopNotice(l, staleRepo(t, "repo-b"))

	closed := staleTask(t, l, "closed")
	working := staleTask(t, l, "working")
	done := staleTask(t, l, "done")
	stopped := staleTask(t, l, "stopped")

	tests := []struct {
		name string
		text string
		want bool
	}{
		{"closed task", "anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, true},
		{"continued task", "anjir2: " + working + " stopped: idle for 10m. It needs a decision: anjir2 show " + working, true},
		{"done task", "anjir2: " + done + " stopped: the review blocked. It needs a decision: anjir2 show " + done, true},
		{"stopped task", "anjir2: " + stopped + " stopped: the test still fails. It needs a decision: anjir2 show " + stopped, false},
		{"tagged closed task", "[repo-b] anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, true},
		{"tagged stopped task", "[repo-b] anjir2: " + stopped + " stopped: the test still fails. It needs a decision: anjir2 show " + stopped, false},
		{"closed task tagged by another repository", "[repo-c] anjir2: " + closed + " stopped: the test still fails. It needs a decision: anjir2 show " + closed, false},
		{"outside stop of a closed task", "anjir2: " + closed + " stopped: the pane is gone. Next: anjir2 continue " + closed + " (dry run: continue it)", true},
		{"refused outside stop of a closed task", "anjir2: " + closed + " stopped: the pane is gone. Continue refused: no worktree; close it and relaunch", true},
		{"done notice", "anjir2: " + done + " done (one-shot, 6m19s): Stale notice fixture. Details: anjir2 show " + done, false},
		{"unknown id", "anjir2: T-999 stopped: gone. It needs a decision: anjir2 show T-999", false},
		{"stop notice without an id", "anjir2: stopped: gone", false},
		{"free text", "please look at the failing build", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := stale(tt.text); got != tt.want {
				t.Errorf("stale(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

// TestStaleStopNoticeExactTag: the drain strips exactly the tag of its own
// repository, "[<base>] ", and never guesses where a tag ends, so a base that
// holds "] " or a whole stop notice cannot move the boundary (T-1043 R7). A
// repository that does not resolve reads untagged notices only.
func TestStaleStopNoticeExactTag(t *testing.T) {
	l := boardTestLedger(t)
	closed := staleTask(t, l, "closed")
	stopped := staleTask(t, l, "stopped")
	notice := func(id string) string {
		return "anjir2: " + id + " stopped: the test still fails. It needs a decision: anjir2 show " + id
	}

	tests := []struct {
		name string
		base string
		text string
		want bool
	}{
		// The verifier's case: the base names stopped, the notice is closed's.
		{"base naming a stopped task, notice of a closed one", "repo] anjir2: " + stopped + " stopped: suffix", "[repo] anjir2: " + stopped + " stopped: suffix] " + notice(closed), true},
		// The ids reversed: the notice of a real stopped task is kept.
		{"base naming a closed task, notice of a stopped one", "repo] anjir2: " + closed + " stopped: suffix", "[repo] anjir2: " + closed + " stopped: suffix] " + notice(stopped), false},
		{"base holding the delimiter, closed task", "repo] suffix", "[repo] suffix] " + notice(closed), true},
		{"base holding the delimiter, stopped task", "repo] suffix", "[repo] suffix] " + notice(stopped), false},
		{"plain tag, closed task", "repo-b", "[repo-b] " + notice(closed), true},
		{"plain tag, stopped task", "repo-b", "[repo-b] " + notice(stopped), false},
		{"untagged, closed task", "repo] suffix", notice(closed), true},
		{"untagged, stopped task", "repo] suffix", notice(stopped), false},
		{"a shorter tag of the same base", "repo] suffix", "[repo] " + notice(closed), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stale := staleStopNotice(l, staleRepo(t, tt.base))
			if got := stale(tt.text); got != tt.want {
				t.Errorf("base %q: stale(%q) = %v, want %v", tt.base, tt.text, got, tt.want)
			}
		})
	}

	// A watchdog started in a subdirectory still reads the main worktree's tag,
	// the one the shared seat wrote.
	sub := filepath.Join(staleRepo(t, "repo-b"), "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if !staleStopNotice(l, sub)("[repo-b] " + notice(closed)) {
		t.Error("from a subdirectory: the tagged notice of a closed task is not dropped")
	}

	plain := t.TempDir()
	unresolved := staleStopNotice(l, plain)
	if !unresolved(notice(closed)) {
		t.Error("no repository: an untagged notice of a closed task is not dropped")
	}
	if unresolved("[" + filepath.Base(plain) + "] " + notice(closed)) {
		t.Error("no repository: a tagged notice is dropped, want it typed")
	}
}
