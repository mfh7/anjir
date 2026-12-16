package briefwrite

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// lockSuffix is the suffix the lock appends to an output path. The lock package
// keeps it unexported, so a test spells it here.
const lockSuffix = ".brief-write.lock"

// wantsTask fails unless task id has the given title, tier one-shot, status and
// the brief-writing branch.
func (w *world) wantsTask(id, title, status string) {
	w.t.Helper()
	task, err := w.deps.Ledger.Task(id)
	if err != nil {
		w.t.Fatalf("Task(%s): %v", id, err)
	}
	branch := "t/" + id + "-brief-write"
	if task.Title != title || task.Tier != "one-shot" || task.Status != status || task.Branch != branch {
		w.t.Fatalf("task %s = %+v, want title %q, tier one-shot, status %s, branch %q", id, task, title, status, branch)
	}
}

// runCount is how many run rows the ledger holds for task id.
func (w *world) runCount(id string) int {
	w.t.Helper()
	runs, err := w.deps.Ledger.Runs(id)
	if err != nil {
		w.t.Fatalf("Runs(%s): %v", id, err)
	}
	return len(runs)
}

// answeredLookup returns decision 7 with an answer, for a fix round that answers
// it.
func answeredLookup() ([]Decision, error) {
	return []Decision{{ID: 7, Answer: "use the short form"}}, nil
}

func TestRunCreatesTaskRow(t *testing.T) {
	tests := []struct {
		name  string
		build func(*world) (Request, Inputs)
		title string
	}{
		{
			name:  "new mode",
			build: func(w *world) (Request, Inputs) { return w.newRequest("note\n") },
			title: "brief write: note.md",
		},
		{
			name:  "fix mode",
			build: func(w *world) (Request, Inputs) { return w.fixRequest("old brief\n", "fix it\n") },
			title: "brief write: brief.md",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			req, in := tc.build(w)

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.ID != "T-1" {
				t.Fatalf("Result = %+v, want ID T-1", res)
			}
			w.wantsTask("T-1", tc.title, "closed")
			if got := w.taskCount(); got != 1 {
				t.Fatalf("task count = %d, want 1", got)
			}
			w.wantsAbsent(req.Out + lockSuffix)
		})
	}
}

func TestRunRefusesHeldLock(t *testing.T) {
	tests := []struct {
		name     string
		outFirst bool
	}{
		{name: "out absent"},
		// The output already exists and the test never called CheckOut, so a
		// CheckOut before Take would refuse with the exists text instead.
		{name: "out exists", outFirst: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			req := Request{
				Mode: ModeNew,
				From: writeInputFile(w.t, w.dir, "note.md", "note\n"),
				Out:  filepath.Join(w.dir, "out.md"),
			}
			in, err := Read(req, nil)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if tc.outFirst {
				writeInputFile(w.t, w.dir, "out.md", "taken\n")
			}
			held, err := lock.Take(req.Out)
			if err != nil {
				t.Fatalf("Take: %v", err)
			}
			t.Cleanup(func() { _ = held.Release() })

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			busy := fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)",
				req.Out, req.Out+lockSuffix, os.Getpid())
			wantsErr(t, err, busy)
			if res != (Result{}) {
				t.Fatalf("Result = %+v, want the zero Result", res)
			}
			if got := w.taskCount(); got != 0 {
				t.Fatalf("task count = %d, want 0", got)
			}
		})
	}
}

func TestRunRechecksOutputUnderLock(t *testing.T) {
	w := newWorld(t)
	req := Request{
		Mode: ModeNew,
		From: writeInputFile(w.t, w.dir, "note.md", "note\n"),
		Out:  filepath.Join(w.dir, "out.md"),
	}
	in, err := Read(req, nil)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if err := CheckOut(req); err != nil {
		t.Fatalf("CheckOut: %v", err)
	}
	// The output appears after the caller's check, before Run takes the lock.
	writeInputFile(w.t, w.dir, "out.md", "raced\n")

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	wantsExistsErr(t, err, req.Out)
	if res != (Result{}) {
		t.Fatalf("Result = %+v, want the zero Result", res)
	}
	if got := w.taskCount(); got != 0 {
		t.Fatalf("task count = %d, want 0", got)
	}
	w.wantsAbsent(req.Out + lockSuffix)
}

func TestRunRechecksBriefUnderLock(t *testing.T) {
	w := newWorld(t)
	req, in := w.fixRequest("old brief\n", "fix it\n")
	// The brief changes after Read, before Run takes the lock.
	writeInputFile(w.t, w.dir, "brief.md", "new brief\n")

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	wantsErr(t, err, "brief write: the brief "+req.Brief+" changed after it was read; call brief write again")
	if res != (Result{}) {
		t.Fatalf("Result = %+v, want the zero Result", res)
	}
	if got := w.taskCount(); got != 0 {
		t.Fatalf("task count = %d, want 0", got)
	}
	w.wantsAbsent(req.Out + lockSuffix)
}

func TestRunStoresTaskBeforePane(t *testing.T) {
	w := newWorld(t)
	req, in := w.newRequest("note\n")
	scratchDir := scratch.Dir(w.repo, "T-1")
	wtDir := filepath.Join(w.deps.WorktreesDir, "T-1")

	paneChecked, seatChecked := false, false
	w.herdr.onNewPane = func() {
		paneChecked = true
		w.wantsTask("T-1", "brief write: note.md", "working")
		stored, storedWT := w.request("T-1")
		want := map[string]any{"kind": "brief-write", "mode": "new", "from": req.From, "out": req.Out}
		if !reflect.DeepEqual(stored, want) {
			t.Errorf("stored request = %v, want %v", stored, want)
		}
		if storedWT != wtDir {
			t.Errorf("stored worktree = %q, want %q", storedWT, wtDir)
		}
		if branch, err := gitx.CurrentBranch(wtDir); err != nil || branch != "t/T-1-brief-write" {
			t.Errorf("worktree branch = %q, %v, want t/T-1-brief-write", branch, err)
		}
		entries, err := os.ReadDir(scratchDir)
		if err != nil {
			t.Errorf("read scratch folder: %v", err)
		} else if len(entries) != 0 {
			t.Errorf("scratch folder holds %d entries, want none", len(entries))
		}
	}
	w.herdr.seat = func([]string) {
		seatChecked = true
		line, err := os.ReadFile(req.Out + lockSuffix)
		if err != nil {
			t.Errorf("read lock: %v", err)
		} else if want := fmt.Sprintf("%d T-1\n", os.Getpid()); string(line) != want {
			t.Errorf("lock line = %q, want %q", line, want)
		}
		w.wantsAbsent(req.Out)
		if got := w.runCount("T-1"); got != 0 {
			t.Errorf("run count = %d while the command runs, want 0", got)
		}
	}

	res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !paneChecked || !seatChecked {
		t.Fatalf("callbacks ran = %v/%v, want both", paneChecked, seatChecked)
	}
	if res.ID != "T-1" {
		t.Fatalf("Result = %+v, want ID T-1", res)
	}
	wantArgv := []string{"env", "TMPDIR=" + scratchDir, "agent", "--model", "fake-model", "--effort", "high"}
	if len(w.herdr.argv) != len(wantArgv)+1 {
		t.Fatalf("argv = %q, want %d words and one prompt", w.herdr.argv, len(wantArgv))
	}
	if !reflect.DeepEqual(w.herdr.argv[:len(wantArgv)], wantArgv) {
		t.Fatalf("argv = %q, want prefix %q", w.herdr.argv, wantArgv)
	}
	promptText := w.herdr.argv[len(wantArgv)]
	for _, want := range []string{
		filepath.Join(scratchDir, "brief.md"),
		wtDir,
		req.From,
		"'/opt/anjir2' report T-1 -",
	} {
		if !strings.Contains(promptText, want) {
			t.Errorf("prompt does not hold %q", want)
		}
	}
	if w.herdr.cwd != wtDir {
		t.Fatalf("pane cwd = %q, want %q", w.herdr.cwd, wtDir)
	}
	runs, err := w.deps.Ledger.Runs("T-1")
	if err != nil {
		t.Fatalf("Runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("run count = %d, want 1", len(runs))
	}
	run := runs[0]
	if run.Role != role || run.Harness != "fake" || run.Model != "fake-model" ||
		run.Pane != "p1" || run.Status != "done" || run.Actor.String != "brief-writer" {
		t.Fatalf("run = %+v, want role brief-writer, harness fake, model fake-model, pane p1, status done, actor brief-writer", run)
	}
	if got := w.event("T-1", "dispatch"); got != "seat brief-writer on fake fake-model" {
		t.Fatalf("dispatch event = %q", got)
	}
	if got := w.event("T-1", "watchdog"); got != "" {
		t.Fatalf("watchdog event = %q, want none", got)
	}
	w.wantsAbsent(req.Out + lockSuffix)
}

func TestRunFixModeDispatch(t *testing.T) {
	tests := []struct {
		name     string
		decision bool
	}{
		{name: "decision", decision: true},
		{name: "fix list"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			briefPath := writeInputFile(t, w.dir, "brief.md", "old brief\n")
			fix, wantLine := "D-7", "The fix answers decision D-7, whose answer is: use the short form"
			if !tc.decision {
				fix = writeInputFile(t, w.dir, "fixes.md", "fix it\n")
				wantLine = "The fix list is the file at " + fix + "."
			}
			req := Request{Mode: ModeFix, Brief: briefPath, Fix: fix, Out: briefPath}
			in, err := Read(req, answeredLookup)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}

			if _, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in); err != nil {
				t.Fatalf("Run: %v", err)
			}
			w.wantsTask("T-1", "brief write: brief.md", "closed")
			stored, _ := w.request("T-1")
			want := map[string]any{"kind": "brief-write", "mode": "fix", "brief": briefPath, "fix": fix, "out": briefPath}
			if !reflect.DeepEqual(stored, want) {
				t.Fatalf("stored request = %v, want %v", stored, want)
			}
			promptText := w.herdr.argv[len(w.herdr.argv)-1]
			for _, text := range []string{"Fix the brief at " + briefPath + ".", wantLine} {
				if !strings.Contains(promptText, text) {
					t.Errorf("prompt does not hold %q", text)
				}
			}
		})
	}
}

func TestRunResolvesRelativeInputs(t *testing.T) {
	tests := []struct {
		name string
		req  Request
		keys []string
	}{
		{
			name: "new mode",
			req:  Request{Mode: ModeNew, From: "note.md", Out: "out.md"},
			keys: []string{"from"},
		},
		{
			name: "fix mode",
			req:  Request{Mode: ModeFix, Brief: "brief.md", Fix: "fixes.md", Out: "brief.md"},
			keys: []string{"brief", "fix"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			caller := filepath.Join(w.dir, "caller")
			if err := os.MkdirAll(caller, 0o755); err != nil {
				t.Fatalf("MkdirAll: %v", err)
			}
			writeInputFile(t, caller, "note.md", "note\n")
			writeInputFile(t, caller, "brief.md", "old brief\n")
			writeInputFile(t, caller, "fixes.md", "fix it\n")
			t.Chdir(caller)

			in, err := Read(tc.req, answeredLookup)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if _, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", tc.req, in); err != nil {
				t.Fatalf("Run: %v", err)
			}
			stored, _ := w.request("T-1")
			if got := stored["out"]; got != tc.req.Out {
				t.Errorf("stored out = %v, want %q as given", got, tc.req.Out)
			}
			wantDir, err := filepath.EvalSymlinks(caller)
			if err != nil {
				t.Fatalf("EvalSymlinks(%s): %v", caller, err)
			}
			promptText := w.herdr.argv[len(w.herdr.argv)-1]
			for _, key := range tc.keys {
				path, ok := stored[key].(string)
				if !ok {
					t.Fatalf("stored %s = %v, want a path", key, stored[key])
				}
				gotDir, err := filepath.EvalSymlinks(filepath.Dir(path))
				if err != nil || gotDir != wantDir {
					t.Errorf("stored %s = %q, want a file in %q (%v)", key, path, caller, err)
				}
				if _, err := os.Stat(path); err != nil {
					t.Errorf("stored %s = %q: %v", key, path, err)
				}
				if !strings.Contains(promptText, path) {
					t.Errorf("prompt does not hold %q", path)
				}
			}
		})
	}
}

func TestRunWorktreeBase(t *testing.T) {
	tests := []struct {
		name string
		base string
		// want names the branch whose commit the worktree must hold.
		want string
	}{
		{name: "current branch", want: "feature"},
		{name: "configured branch", base: "other", want: "other"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			runGit(t, w.repo, "branch", "other")
			otherHead := runGit(t, w.repo, "rev-parse", "other")
			mainHead := commit(t, w.repo, "main work")
			runGit(t, w.repo, "checkout", "-q", "-b", "feature")
			featureHead := commit(t, w.repo, "feature work")
			if otherHead == mainHead || mainHead == featureHead || otherHead == featureHead {
				t.Fatalf("setup: the three branch heads must differ")
			}
			w.deps.BaseBranch = tc.base
			req, in := w.newRequest("note\n")
			wtDir := filepath.Join(w.deps.WorktreesDir, "T-1")
			// The worktree is removed once the call succeeds, so its HEAD is read
			// while the pane starts.
			var head string
			w.herdr.onNewPane = func() {
				head = runGit(t, wtDir, "rev-parse", "HEAD")
			}

			if _, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in); err != nil {
				t.Fatalf("Run: %v", err)
			}
			heads := map[string]string{"other": otherHead, "feature": featureHead}
			if want := heads[tc.want]; head != want {
				t.Fatalf("worktree HEAD = %q, want %q (branch %q)", head, want, tc.want)
			}
		})
	}
}

func TestRunLabelFailureIsWarning(t *testing.T) {
	w := newWorld(t)
	w.herdr.renameErr = errors.New("no label")
	req, in := w.newRequest("note\n")

	if _, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in); err != nil {
		t.Fatalf("Run: %v", err)
	}
	want := `warning: pane p1 not labeled "T-1 brief-writer": no label`
	if got := w.event("T-1", "watchdog"); got != want {
		t.Fatalf("watchdog event = %q, want %q", got, want)
	}
	if w.herdr.argv == nil {
		t.Fatal("the pane command did not run")
	}
	if got := w.event("T-1", "dispatch"); got != "seat brief-writer on fake fake-model" {
		t.Fatalf("dispatch event = %q", got)
	}
}
