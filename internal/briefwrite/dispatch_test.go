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

	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// answeredLookup returns decision 7 with an answer, for a fix round that answers
// it.
func answeredLookup() ([]Decision, error) {
	return []Decision{{ID: 7, Answer: "use the short form"}}, nil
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
		{
			name: "out through a link and dot-dot",
			req:  Request{Mode: ModeNew, From: "note.md", Out: "link/../b.md"},
			keys: []string{"from"},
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
			if err := os.MkdirAll(filepath.Join(caller, "sub", "inner"), 0o755); err != nil {
				t.Fatal(err)
			}
			symlink(t, caller, "link", filepath.Join(caller, "sub", "inner"))
			t.Chdir(caller)

			in, err := Read(tc.req, answeredLookup)
			if err != nil {
				t.Fatalf("Read: %v", err)
			}
			if _, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", tc.req, in); err != nil {
				t.Fatalf("Run: %v", err)
			}
			stored, _ := w.request("T-1")
			wantDir, err := filepath.EvalSymlinks(caller)
			if err != nil {
				t.Fatalf("EvalSymlinks(%s): %v", caller, err)
			}
			// The output is stored absolute and uncleaned, the working folder
			// joined to the raw out, so Abandon takes the lock this call took.
			cwd, err := os.Getwd()
			if want := cwd + string(os.PathSeparator) + tc.req.Out; err != nil || stored["out"] != want {
				t.Errorf("stored out = %v (%v), want %q", stored["out"], err, want)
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
