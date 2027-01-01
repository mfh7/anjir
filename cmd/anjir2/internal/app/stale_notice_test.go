package app

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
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
			if runtime.GOOS == "windows" && strings.Contains(tt.base, ":") {
				t.Skip("Windows does not allow a colon in a folder name")
			}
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

// TestStaleDiskNotice checks the drop rule of a queued low-disk text (GitHub
// #70): a notice or needs-you line is stale once its episode is over or it
// belongs to an older episode, by comparing the measured time with the episode
// start as times, never as strings.
func TestStaleDiskNotice(t *testing.T) {
	repo := staleRepo(t, "repo-b")
	const (
		noticeFormat = "anjir2: low disk space: /work/worktrees has 3.0 GiB free (floor 5.0 GiB, measured %s)"
		needsFormat  = "anjir2: needs you: low disk space for 12m30s: /work/worktrees has 3.0 GiB free (floor 5.0 GiB, measured %s) (free space, or lower min_free_disk_gb in .anjir2/project.toml)"
		oldNotice    = "anjir2: low disk space: /work/worktrees has 3.0 GiB free (floor 5.0 GiB)"
		oldNeeds     = "anjir2: needs you: low disk space for 12m30s: /work/worktrees has 3.0 GiB free (floor 5.0 GiB) (free space, or lower min_free_disk_gb in .anjir2/project.toml)"
		stamp        = "2026-12-27T08:58:51+07:00"
	)
	notice := func(s string) string { return fmt.Sprintf(noticeFormat, s) }
	needs := func(s string) string { return fmt.Sprintf(needsFormat, s) }

	tests := []struct {
		name string
		set  *string
		text string
		want bool
	}{
		{"notice, no episode, setting empty", setting(""), notice(stamp), true},
		{"needs you, no episode, setting empty", setting(""), needs(stamp), true},
		{"notice, no episode, setting unset", nil, notice(stamp), true},
		{"needs you, no episode, setting unset", nil, needs(stamp), true},
		{"notice, same episode, setting equal to the stamp", setting(stamp), notice(stamp), false},
		{"notice, same episode, setting earlier", setting("2026-12-27T01:50:00Z"), notice(stamp), false},
		{"needs you, same episode", setting("2026-12-27T01:58:51Z"), needs(stamp), false},
		{"notice, older episode, setting later", setting("2026-12-27T03:00:00Z"), notice(stamp), true},
		{"needs you, older episode", setting("2026-12-27T03:00:00Z"), needs(stamp), true},
		{"notice without a time, no episode", setting(""), oldNotice, true},
		{"notice without a time, live episode", setting("2026-12-27T01:58:00Z"), oldNotice, false},
		{"needs you without a time, no episode", setting(""), oldNeeds, true},
		{"needs you without a time, live episode", setting("2026-12-27T01:58:00Z"), oldNeeds, false},
		{"zone difference, text later in string but earlier in time", setting("2026-12-27T02:00:00Z"), notice("2026-12-27T08:58:51+07:00"), true},
		{"zone difference, text earlier in string but later in time", setting("2026-12-27T01:58:00Z"), notice("2026-12-26T20:58:51-05:00"), false},
		{"this repository's tag, stale", setting(""), "[repo-b] " + notice(stamp), true},
		{"this repository's tag, live", setting(stamp), "[repo-b] " + notice(stamp), false},
		{"this repository's tag, needs you, stale", setting(""), "[repo-b] " + needs(stamp), true},
		{"another repository's tag, notice", setting(""), "[repo-c] " + notice(stamp), false},
		{"another repository's tag, needs you", setting(""), "[repo-c] " + needs(stamp), false},
		{"setting is no time, text with a time", setting("yesterday"), notice(stamp), false},
		{"setting is no time, text without a time", setting("yesterday"), oldNotice, false},
		{"unrelated words only in a sentence", setting(""), "anjir2: low disk space mentioned in the log above", false},
		{"unrelated line quoting the prefix", setting(""), "please read the anjir2: low disk space: line I pasted", false},
		{"unrelated needs-you line", setting(""), "anjir2: T-9 needs you: low disk space seen", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := boardTestLedger(t)
			if tt.set != nil {
				if err := l.SetSetting(loop.DiskLowSinceKey, *tt.set); err != nil {
					t.Fatalf("set %s: %v", loop.DiskLowSinceKey, err)
				}
			}
			stale := staleDiskNotice(l, repo)
			if got := stale(tt.text); got != tt.want {
				t.Errorf("stale(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}

	t.Run("read failure is not stale", func(t *testing.T) {
		l := boardTestLedger(t)
		stale := staleDiskNotice(l, repo)
		if err := l.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if got := stale(notice(stamp)); got {
			t.Errorf("stale with a closed ledger = true, want false: a read failure delivers as before")
		}
	})
}

// TestStaleIdleNudge checks the drop rule of a queued idle nudge: a nudge
// that names no ticket running or open is stale once a task is open, working or
// review, while ready, stopped and done tasks alone keep it, and any other text
// or a failed read delivers as before.
func TestStaleIdleNudge(t *testing.T) {
	repo := staleRepo(t, "repo-b")
	const (
		whatOpen = "what next? (T-1 finished; no ticket is open; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
		whatRun  = "what next? (T-1 stopped: the test failed; no ticket is running; close, continue or relaunch it; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)"
		idleOpen = "nobody is working and no ticket is open; new code work starts with anjir2 run; check whether an architect answer has not reached you (read the architect pane with herdr pane read, or ask with anjir2 say --to architect), then continue; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting"
		idleRun  = "nobody is working and no ticket is running; ready to apply on a clean main checkout: T-2; check whether an architect answer has not reached you (read the architect pane with herdr pane read, or ask with anjir2 say --to architect), then continue; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting"
	)

	tests := []struct {
		name     string
		statuses []string
		text     string
		want     bool
	}{
		{"what next? open, task open", []string{"open"}, whatOpen, true},
		{"what next? running, task working", []string{"working"}, whatRun, true},
		{"what next? open, task review", []string{"review"}, whatOpen, true},
		{"nobody is working open, task open", []string{"open"}, idleOpen, true},
		{"nobody is working running, task working", []string{"working"}, idleRun, true},
		{"nobody is working open, task review", []string{"review"}, idleOpen, true},
		{"this repository's tag, what next?", []string{"working"}, "[repo-b] " + whatOpen, true},
		{"this repository's tag, nobody is working", []string{"open"}, "[repo-b] " + idleRun, true},
		{"another repository's tag, what next?", []string{"open"}, "[repo-c] " + whatOpen, false},
		{"another repository's tag, nobody is working", []string{"working"}, "[repo-c] " + idleRun, false},
		{"ready task alone", []string{"ready"}, whatOpen, false},
		{"stopped task alone", []string{"stopped"}, idleOpen, false},
		{"done task alone", []string{"done"}, whatRun, false},
		{"other ticket(s) open", []string{"open"}, "what next? (T-1 finished; 2 other ticket(s) open; ready to apply on a clean main checkout: T-2; if you wait for the user, record the question with anjir2 decision add --open, which holds the idle nudge, and keep waiting)", false},
		{"plain what next?", []string{"open"}, "what next?", false},
		{"phrase without a start", []string{"open"}, "no ticket is open in the tracker", false},
		{"free text", []string{"open"}, "please look at the failing build", false},
		{"empty", []string{"open"}, "", false},
		{"no task at all", nil, whatOpen, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := boardTestLedger(t)
			for _, st := range tt.statuses {
				staleTask(t, l, st)
			}
			stale := staleIdleNudge(l, repo)
			if got := stale(tt.text); got != tt.want {
				t.Errorf("stale(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}

	t.Run("unresolved repository reads untagged texts only", func(t *testing.T) {
		l := boardTestLedger(t)
		staleTask(t, l, "open")
		plain := t.TempDir()
		stale := staleIdleNudge(l, plain)
		if !stale(whatOpen) {
			t.Error("no repository: an untagged idle nudge is not dropped")
		}
		if stale("[" + filepath.Base(plain) + "] " + whatOpen) {
			t.Error("no repository: a tagged idle nudge is dropped, want it typed")
		}
	})

	t.Run("read failure is not stale", func(t *testing.T) {
		l := boardTestLedger(t)
		staleTask(t, l, "open")
		stale := staleIdleNudge(l, repo)
		if err := l.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
		if got := stale(whatOpen); got {
			t.Errorf("stale with a closed ledger = true, want false: a read failure delivers as before")
		}
	})
}

// setting returns a pointer to s, for a table row that sets the episode key.
func setting(s string) *string { return &s }
