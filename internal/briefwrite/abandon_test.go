package briefwrite

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// deadPID is a pid that no process holds, as in the lock's own tests
// (internal/briefwrite/internal/lock/lock_test.go).
const deadPID = 1 << 30

// leftTask stores task T-1 as a call left it: a stored request of kind naming
// out, the status, one running run on pane p1 and the worktree folder. The
// output file is w.dir/out.md, holding "the brief\n". The lock at out holds
// lockBody, or is absent when lockBody is empty.
func (w *world) leftTask(kind, status, out, lockBody string) {
	w.t.Helper()
	l := w.deps.Ledger
	id, err := l.NewTask("brief write: note.md", "one-shot", "")
	if err != nil {
		w.t.Fatalf("NewTask: %v", err)
	}
	writeInputFile(w.t, w.dir, "out.md", "the brief\n")
	wt := filepath.Join(w.deps.WorktreesDir, id)
	if err := os.MkdirAll(wt, 0o755); err != nil {
		w.t.Fatal(err)
	}
	stored := fmt.Sprintf(`{"kind":%q,"mode":"new","from":"/x/note.md","out":%q}`, kind, out)
	if err := l.SetTaskRequest(id, stored, wt); err != nil {
		w.t.Fatalf("SetTaskRequest: %v", err)
	}
	if status != "open" {
		if err := l.SetStatus(id, status); err != nil {
			w.t.Fatalf("SetStatus: %v", err)
		}
	}
	if _, err := l.StartRun(id, "brief-writer", "fake", "fake-model", "p1", ""); err != nil {
		w.t.Fatalf("StartRun: %v", err)
	}
	if lockBody != "" {
		if err := os.WriteFile(out+lockSuffix, []byte(lockBody), 0o644); err != nil {
			w.t.Fatal(err)
		}
	}
}

// TestAbandon checks that Abandon stops a working brief-writing task whose
// lock has no live owner, as a stop records it, also after an interrupted
// first try; that a live owner refuses with the busy text and changes nothing,
// for an open task and through an uncleaned alias spelling too; that an empty
// or relative stored output is refused before the lock; and that a task not
// working, or not a brief-writing one (TaskOut by the kind), is left as it is.
// The output and the worktree are never touched.
func TestAbandon(t *testing.T) {
	live := fmt.Sprintf("%d T-1\n", os.Getpid())
	tests := []struct {
		name, kind, status string
		out                func(w *world) string // the stored out; nil for w.dir/out.md
		lock               string                // the lock body, "" for none
		partial            bool                  // the run and the cause are already stopped
		want               string                // the error; "busy" for the busy text
		stopped            bool
	}{
		{name: "dead owner", kind: "brief-write", status: "working", lock: fmt.Sprintf("%d T-1\n", deadPID), stopped: true},
		{name: "no lock", kind: "brief-write", status: "working", stopped: true},
		{name: "partial stop", kind: "brief-write", status: "working", partial: true, stopped: true},
		{name: "live owner", kind: "brief-write", status: "working", lock: live, want: "busy"},
		{name: "open task, live owner", kind: "brief-write", status: "open", lock: live, want: "busy"},
		{name: "open task, no lock", kind: "brief-write", status: "open"},
		{name: "alias out, live owner", kind: "brief-write", status: "working", lock: live, want: "busy",
			out: func(w *world) string {
				if err := os.MkdirAll(filepath.Join(w.dir, "sub", "inner"), 0o755); err != nil {
					w.t.Fatal(err)
				}
				symlink(w.t, w.dir, "link", filepath.Join(w.dir, "sub", "inner"))
				sep := string(os.PathSeparator)
				return w.dir + sep + "link" + sep + ".." + sep + "out.md"
			}},
		{name: "empty out", kind: "brief-write", status: "working", out: func(*world) string { return "" },
			want: "brief write: T-1 stored no output; its lock cannot be found"},
		{name: "relative out", kind: "brief-write", status: "working", out: func(*world) string { return "out.md" },
			want: "brief write: T-1 stored a relative output out.md; its lock cannot be found from here"},
		{name: "stopped task", kind: "brief-write", status: "stopped"},
		{name: "not a brief task", kind: "run", status: "working"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lock != "" && tc.want == "" && runtime.GOOS == "windows" {
				// proc_other.go: off Unix every positive pid counts as alive.
				t.Skip("the lock cannot tell a dead pid here")
			}
			w := newWorld(t)
			out := filepath.Join(w.dir, "out.md")
			if tc.out != nil {
				out = tc.out(w)
			}
			w.leftTask(tc.kind, tc.status, out, tc.lock)
			l := w.deps.Ledger
			if tc.partial {
				runs, err := l.Runs("T-1")
				if err != nil || len(runs) != 1 {
					t.Fatalf("Runs: %v (%d)", err, len(runs))
				}
				if err := l.EndRun(runs[0].ID, "stopped", "client gone"); err != nil {
					t.Fatal(err)
				}
				if err := l.AddEvent("T-1", "cause", "unset"); err != nil {
					t.Fatal(err)
				}
			}
			before, err := l.Runs("T-1")
			if err != nil {
				t.Fatal(err)
			}
			err = Abandon(l, "T-1", "client died")
			want := tc.want
			if want == "busy" {
				want = fmt.Sprintf("brief write: another call is writing %s (lock %s%s held by pid %d)", out, out, lockSuffix, os.Getpid())
			}
			if (err == nil) != (want == "") || (err != nil && err.Error() != want) {
				t.Fatalf("Abandon error = %v, want %q", err, want)
			}
			task, terr := l.Task("T-1")
			runs, rerr := l.Runs("T-1")
			if terr != nil || rerr != nil || len(runs) != 1 {
				t.Fatalf("Task %v, Runs %v (%d)", terr, rerr, len(runs))
			}
			wt := filepath.Join(w.deps.WorktreesDir, "T-1")
			switch {
			case tc.stopped:
				if task.Status != "stopped" || runs[0].Status != "stopped" || runs[0].Reason.String != "client gone" {
					t.Errorf("task %s, run %s %q; want stopped, stopped \"client gone\"", task.Status, runs[0].Status, runs[0].Reason.String)
				}
				if tc.partial && runs[0].EndedAt != before[0].EndedAt {
					t.Errorf("run ended again: %v, was %v", runs[0].EndedAt, before[0].EndedAt)
				}
				if got := w.event("T-1", "cause"); got != "unset" {
					t.Errorf("cause event = %q, want unset", got)
				}
				if got, wantLine := w.event("T-1", "escalate"), "the brief-writing client is gone: client died; worktree kept at "+wt; got != wantLine {
					t.Errorf("escalate event = %q, want %q", got, wantLine)
				}
			default:
				if task.Status != tc.status || runs[0].Status != "running" || w.event("T-1", "escalate") != "" {
					t.Errorf("task %s, run %s, escalate %q; want %s, running and none", task.Status, runs[0].Status, w.event("T-1", "escalate"), tc.status)
				}
			}
			if got, err := os.ReadFile(filepath.Join(w.dir, "out.md")); err != nil || string(got) != "the brief\n" {
				t.Errorf("output = %q (%v), want it unchanged", got, err)
			}
			if _, err := os.Stat(wt); err != nil {
				t.Errorf("worktree: %v", err)
			}
			if !filepath.IsAbs(out) {
				return
			}
			got, err := os.ReadFile(out + lockSuffix)
			if tc.want == "busy" {
				if err != nil || string(got) != tc.lock {
					t.Errorf("lock = %q (%v), want %q kept", got, err, tc.lock)
				}
			} else {
				w.wantsAbsent(out + lockSuffix)
			}
		})
	}
}
