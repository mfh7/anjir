package app_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/board"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// handLandedRepo returns a repo with a second commit on main, as a hand
// landing leaves it, and the full sha of that commit.
func handLandedRepo(t *testing.T) (string, string) {
	t.Helper()
	repo := initRepo(t)
	writeProject(t, repo, "true", filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(repo, "landed.txt"), []byte("landed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "landed.txt")
	git(t, repo, "commit", "-m", "T-1: landed by hand")
	return repo, git(t, repo, "rev-parse", "HEAD")
}

// landedTask creates a task on branch t/<title> and sets its status.
func landedTask(t *testing.T, l *ledger.Ledger, title, status string) string {
	t.Helper()
	id, err := l.NewTask(title, "one-shot", "t/"+title)
	if err != nil {
		t.Fatal(err)
	}
	if status != "open" {
		if err := l.SetStatus(id, status); err != nil {
			t.Fatal(err)
		}
	}
	return id
}

// withLandedLedger opens the repo's ledger, runs f and closes it.
func withLandedLedger(t *testing.T, repo string, f func(l *ledger.Ledger)) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	f(l)
}

// mergeLines returns the merge event lines of a task.
func mergeLines(t *testing.T, l *ledger.Ledger, id string) []string {
	t.Helper()
	events, err := l.Events(id)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, e := range events {
		if e.Kind == "merge" {
			lines = append(lines, e.Line)
		}
	}
	return lines
}

// doneGroupHas reports whether the board's DONE group holds the task.
func doneGroupHas(snap board.Snapshot, id string) bool {
	for _, g := range snap.Groups {
		if g.Name != board.GroupDone {
			continue
		}
		for _, it := range g.Items {
			if it.ID == id {
				return true
			}
		}
	}
	return false
}

// TestCloseLandedMarksDone: a hand landing of a stopped task writes the full
// sha into the landed merge line, sets the task done with finished_at, and the
// board counts it as landed today and lists it in DONE. An open and a ready
// task are marked done the same way; a second call is refused by the status.
func TestCloseLandedMarksDone(t *testing.T) {
	repo, full := handLandedRepo(t)
	l := openLedger(t, repo)
	stopped := landedTask(t, l, "stopped", "stopped")
	openTask := landedTask(t, l, "open", "open")
	ready := landedTask(t, l, "ready", "ready")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	sha, err := app.New(app.Opts{}).CloseLanded(repo, stopped, full[:12], "landed by hand")
	if err != nil {
		t.Fatalf("CloseLanded: %v", err)
	}
	if sha != full {
		t.Fatalf("CloseLanded sha = %q, want %q", sha, full)
	}

	want := "landed t/stopped into main as " + full + " (by hand): landed by hand"
	var mergeTime string
	withLandedLedger(t, repo, func(l *ledger.Ledger) {
		task, err := l.Task(stopped)
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != "done" {
			t.Fatalf("status = %q, want done", task.Status)
		}
		if !task.FinishedAt.Valid || task.FinishedAt.String == "" {
			t.Fatalf("finished_at = %v, want a time", task.FinishedAt)
		}
		events, err := l.Events(stopped)
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, e := range events {
			if e.Kind == "merge" {
				lines = append(lines, e.Line)
				mergeTime = e.Time
			}
		}
		if len(lines) != 1 || lines[0] != want {
			t.Fatalf("merge events = %q, want one %q", lines, want)
		}
	})

	// The board counts the event at any hour when Now is the event's own time.
	now, err := time.Parse(time.RFC3339, mergeTime)
	if err != nil {
		t.Fatalf("merge event time %q: %v", mergeTime, err)
	}
	snap, err := board.LoadWith(repo, board.Options{Now: now})
	if err != nil {
		t.Fatalf("board.LoadWith: %v", err)
	}
	if snap.LandedToday != 1 {
		t.Fatalf("LandedToday = %d, want 1", snap.LandedToday)
	}
	if !doneGroupHas(snap, stopped) {
		t.Fatalf("board DONE group lacks %s", stopped)
	}

	// A second call is refused by the status and writes no second event.
	_, err = app.New(app.Opts{}).CloseLanded(repo, stopped, full, "again")
	wantRefusal := "close: --landed " + stopped + ": the task is done; only an open, stopped or ready task can be marked landed"
	if err == nil || err.Error() != wantRefusal {
		t.Fatalf("second CloseLanded error = %v, want %q", err, wantRefusal)
	}
	withLandedLedger(t, repo, func(l *ledger.Ledger) {
		if lines := mergeLines(t, l, stopped); len(lines) != 1 {
			t.Fatalf("merge events after the refusal = %q, want one", lines)
		}
	})

	for _, id := range []string{openTask, ready} {
		sha, err := app.New(app.Opts{}).CloseLanded(repo, id, full, "landed by hand")
		if err != nil {
			t.Fatalf("%s: CloseLanded: %v", id, err)
		}
		if sha != full {
			t.Fatalf("%s: CloseLanded sha = %q, want %q", id, sha, full)
		}
	}
	withLandedLedger(t, repo, func(l *ledger.Ledger) {
		for _, id := range []string{openTask, ready} {
			task, err := l.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			if task.Status != "done" {
				t.Fatalf("%s status = %q, want done", id, task.Status)
			}
			if lines := mergeLines(t, l, id); len(lines) != 1 {
				t.Fatalf("%s merge events = %q, want one", id, lines)
			}
		}
	})
}

// TestCloseLandedRefusals: every refusal returns its exact text before any
// write, and a retry after a crash between the event and the status writes no
// second merge event.
func TestCloseLandedRefusals(t *testing.T) {
	repo, full := handLandedRepo(t)
	git(t, repo, "checkout", "-b", "side")
	if err := os.WriteFile(filepath.Join(repo, "side.txt"), []byte("side\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, repo, "add", "side.txt")
	git(t, repo, "commit", "-m", "side only")
	side := git(t, repo, "rev-parse", "HEAD")
	git(t, repo, "checkout", "main")

	l := openLedger(t, repo)
	stopped := landedTask(t, l, "stopped", "stopped")
	working := landedTask(t, l, "working", "working")
	review := landedTask(t, l, "review", "review")
	done := landedTask(t, l, "done", "done")
	closed := landedTask(t, l, "closed", "closed")
	retry := landedTask(t, l, "retry", "stopped")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	type state struct {
		status string
		events int
	}
	read := func(id string) state {
		t.Helper()
		var s state
		withLandedLedger(t, repo, func(l *ledger.Ledger) {
			task, err := l.Task(id)
			if err != nil {
				t.Fatal(err)
			}
			events, err := l.Events(id)
			if err != nil {
				t.Fatal(err)
			}
			s = state{status: task.Status, events: len(events)}
		})
		return s
	}
	statusRefusal := func(id, status string) string {
		return fmt.Sprintf("close: --landed %s: the task is %s; only an open, stopped or ready task can be marked landed", id, status)
	}

	cases := []struct {
		name   string
		task   string
		rev    string
		reason string
		want   string
	}{
		{"empty reason", stopped, full, "", "close: reason is empty"},
		{"branch name", stopped, "main", "why", `close: --landed "main" is not a commit sha (7 to 40 hex digits)`},
		{"not hex", stopped, "xyz1234", "why", `close: --landed "xyz1234" is not a commit sha (7 to 40 hex digits)`},
		{"too short", stopped, "abc12", "why", `close: --landed "abc12" is not a commit sha (7 to 40 hex digits)`},
		{"unknown task", "T-99", full, "why", "task not found: T-99"},
		{"working task", working, full, "why", statusRefusal(working, "working")},
		{"review task", review, full, "why", statusRefusal(review, "review")},
		{"done task", done, full, "why", statusRefusal(done, "done")},
		{"closed task", closed, full, "why", statusRefusal(closed, "closed")},
		{"no such commit", stopped, "abcdef0", "why", "close: --landed abcdef0: no such commit"},
		{"not on base", stopped, side, "why", "close: --landed " + side + ": the commit is not on main"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var before state
			if c.task != "T-99" {
				before = read(c.task)
			}
			_, err := app.New(app.Opts{}).CloseLanded(repo, c.task, c.rev, c.reason)
			if err == nil || err.Error() != c.want {
				t.Fatalf("CloseLanded error = %v, want %q", err, c.want)
			}
			if c.task == "T-99" {
				return
			}
			if after := read(c.task); after != before {
				t.Fatalf("state after the refusal = %+v, want %+v", after, before)
			}
		})
	}

	// A crash between the event and the status leaves the merge line behind; a
	// retry sets done and writes no second event.
	earlier := "landed t/retry into main as " + full + " (by hand): earlier"
	withLandedLedger(t, repo, func(l *ledger.Ledger) {
		if err := l.AddEvent(retry, "merge", earlier); err != nil {
			t.Fatal(err)
		}
	})
	sha, err := app.New(app.Opts{}).CloseLanded(repo, retry, full, "landed by hand")
	if err != nil {
		t.Fatalf("retry after a crash: %v", err)
	}
	if sha != full {
		t.Fatalf("retry sha = %q, want %q", sha, full)
	}
	withLandedLedger(t, repo, func(l *ledger.Ledger) {
		task, err := l.Task(retry)
		if err != nil {
			t.Fatal(err)
		}
		if task.Status != "done" {
			t.Fatalf("retry status = %q, want done", task.Status)
		}
		if lines := mergeLines(t, l, retry); len(lines) != 1 || lines[0] != earlier {
			t.Fatalf("retry merge events = %q, want only %q", lines, earlier)
		}
	})
}
