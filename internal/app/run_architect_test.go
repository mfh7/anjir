package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/architect"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// These tests drive App.Run through the production path: a real flow, a real
// (temporary) git repository and ledger, and a fake herdr runner. They are in
// package app so they can shorten the package-level feed interval.

// archReportRef finds the task ID in a launch command's report instruction.
var archReportRef = regexp.MustCompile(`report (T-\d+)`)

// archGit runs a git command in dir and fails the test on error.
func archGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// archRepo creates a clean temporary repository ready for App.Run, with the
// worktrees directory inside the test's temp space.
func archRepo(t *testing.T) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_SYSTEM", os.DevNull)
	// A worktree commit must not need the machine's identity either.
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	dir := t.TempDir()
	archGit(t, dir, "init", "-b", "main")
	archGit(t, dir, "config", "user.name", "Test")
	archGit(t, dir, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(dir, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	archGit(t, dir, "add", "base.txt")
	archGit(t, dir, "commit", "-m", "base")
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := fmt.Sprintf("test_cmd = %q\nworktrees_dir = %q\n", "true", filepath.Join(t.TempDir(), "wt"))
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	ignore := ".anjir2/ledger.db\n.anjir2/ledger.db-*\n.anjir2/inbox/\n"
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(ignore), 0o644); err != nil {
		t.Fatal(err)
	}
	archGit(t, dir, "add", "-A")
	archGit(t, dir, "commit", "-m", "config")
	return dir
}

// archHerdr is a herdr runner that lets a fake worker finish the flow and
// records every agent prompt, so the test can see what the architect feed and
// the result notification sent.
type archPrompt struct {
	text string
	at   time.Time
}

type archHerdr struct {
	mu       sync.Mutex
	cwd      string
	repo     string // set by archRunTask; pane get reports it as the panes' cwd
	onRun    func(cwd, cmd string)
	notifies []archPrompt
}

func (f *archHerdr) Run(_ context.Context, args ...string) (string, error) {
	switch {
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		return `{"result":{"pane":{"pane_id":"` + args[2] + `","cwd":"` + f.repo + `"}}}`, nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "split":
		return "", errors.New("no workspace to split")
	case len(args) >= 2 && args[0] == "tab" && args[1] == "create":
		for i, a := range args {
			if a == "--cwd" && i+1 < len(args) {
				f.mu.Lock()
				f.cwd = args[i+1]
				f.mu.Unlock()
			}
		}
		return `{"result":{"root_pane":{"pane_id":"p1"}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "layout":
		return `{"result":{"layout":{"panes":[{"pane_id":"p1","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`, nil
	case len(args) >= 4 && args[0] == "pane" && args[1] == "run":
		f.mu.Lock()
		onRun := f.onRun
		cwd := f.cwd
		cmd := args[3]
		f.mu.Unlock()
		if onRun != nil {
			onRun(cwd, cmd)
		}
		return "", nil
	case len(args) >= 4 && args[0] == "agent" && args[1] == "prompt":
		f.mu.Lock()
		f.notifies = append(f.notifies, archPrompt{text: args[3], at: time.Now()})
		f.mu.Unlock()
		return "", nil
	case len(args) >= 3 && args[0] == "agent" && args[1] == "wait":
		return `{"result":{"agent":{"agent_status":"working"}}}`, nil
	case len(args) >= 3 && args[0] == "pane" && args[1] == "close":
		return "", nil
	}
	return "", nil
}

func (f *archHerdr) prompts() []archPrompt {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]archPrompt(nil), f.notifies...)
}

// archHasPrompt reports whether one of the prompts contains sub.
func archHasPrompt(prompts []archPrompt, sub string) bool {
	for _, p := range prompts {
		if strings.Contains(p.text, sub) {
			return true
		}
	}
	return false
}

// archWorker returns an onRun that commits the worker's marker, runs extra
// while the flow is in flight, and files the task's report as the prompt asks.
func archWorker(t *testing.T, a *App, repo string, extra func(repo, id string)) func(cwd, cmd string) {
	return func(cwd, cmd string) {
		t.Helper()
		m := archReportRef.FindStringSubmatch(cmd)
		if m == nil {
			t.Fatalf("launch command has no report instruction: %s", cmd)
		}
		if err := os.WriteFile(filepath.Join(cwd, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		archGit(t, cwd, "add", "marker.txt")
		archGit(t, cwd, "commit", "-m", "worker: marker")
		if extra != nil {
			extra(repo, m[1])
		}
		if err := a.Report(repo, m[1], "done: added marker\nverify: project test"); err != nil {
			t.Fatalf("worker report: %v", err)
		}
	}
}

// archRunTask builds the App, stores the worker lane and the architect
// settings, and runs one task through App.Run.
func archRunTask(t *testing.T, o Opts, pane, cursor string, f *archHerdr, extra func(repo, id string)) (string, *bytes.Buffer) {
	t.Helper()
	repo := archRepo(t)
	f.repo = repo
	var stderr bytes.Buffer
	o.Herdr = f
	o.HerdrBin = "/nonexistent/anjir2-tests-must-not-run-herdr"
	o.Stderr = &stderr
	o.NoBoard = true
	o.NoWatchdog = true
	a := New(o)
	if err := a.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := a.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	if err := a.Set(repo, architectPaneKey, pane); err != nil {
		t.Fatalf("Set architect.pane: %v", err)
	}
	if cursor != "" {
		if err := a.Set(repo, architect.CursorKey, cursor); err != nil {
			t.Fatalf("Set architect.cursor: %v", err)
		}
	}
	f.onRun = archWorker(t, a, repo, extra)
	if _, err := a.Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return repo, &stderr
}

// TestRunArchitectFeedWiring checks the production run path: events written
// during the run reach the architect pane in order, the final flush pushes the
// last event before the result notification, one identical error is logged once
// across the ticks and the flush, and NoNotify sends nothing.
func TestRunArchitectFeedWiring(t *testing.T) {
	testenv.TempDir(t)
	t.Run("events in order before the result", func(t *testing.T) {
		old := architectFeedInterval
		architectFeedInterval = time.Second
		defer func() { architectFeedInterval = old }()

		f := &archHerdr{}
		var task string
		var secondWritten time.Time
		extra := func(repo, id string) {
			task = id
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if err := l.AddEvent(id, "merge", "first"); err != nil {
				t.Fatal(err)
			}
			// Wait until an interval tick has pushed the first event. The wait
			// ends on the real condition, not on a fixed sleep, so a late tick
			// under load does not change what the test checks.
			deadline := time.Now().Add(30 * time.Second)
			for !archHasPrompt(f.prompts(), task+" merge: first") {
				if time.Now().After(deadline) {
					t.Fatalf("interval feed did not push the first event within 30s; prompts = %v", f.prompts())
				}
				time.Sleep(10 * time.Millisecond)
			}
			// The second event is written just before the flow ends, so only
			// the final flush can push it.
			if err := l.AddEvent(id, "merge", "second"); err != nil {
				t.Fatal(err)
			}
			secondWritten = time.Now()
		}
		_, stderr := archRunTask(t, Opts{}, "arch:pane", "0", f, extra)

		prompts := f.prompts()
		index := func(sub string) int {
			for i, p := range prompts {
				if strings.Contains(p.text, sub) {
					return i
				}
			}
			return -1
		}
		first := index(task + " merge: first")
		second := index(task + " merge: second")
		result := index("anjir2: " + task + " done")
		if first < 0 {
			t.Fatalf("first event was not pushed; prompts = %v", prompts)
		}
		if second < 0 {
			t.Fatalf("second event was not pushed by the final flush; prompts = %v", prompts)
		}
		if first > second {
			t.Errorf("events out of order: first at %d, second at %d; prompts = %v", first, second, prompts)
		}
		// The first event was pushed by an interval tick, before the second
		// event was even written; the final flush alone would be too late.
		if !prompts[first].at.Before(secondWritten) {
			t.Errorf("first event pushed at %v, after the second was written at %v; the interval feed did not run", prompts[first].at, secondWritten)
		}
		if result < 0 {
			t.Fatalf("result notification missing; prompts = %v", prompts)
		}
		if result < second {
			t.Errorf("result notification at %d came before the final flush event at %d; prompts = %v", result, second, prompts)
		}
		if strings.Contains(stderr.String(), "architect feed") {
			t.Errorf("unexpected feed error: %s", stderr.String())
		}
	})

	t.Run("one error episode across ticks and the flush", func(t *testing.T) {
		old := architectFeedInterval
		architectFeedInterval = 40 * time.Millisecond
		defer func() { architectFeedInterval = old }()

		f := &archHerdr{}
		extra := func(repo, id string) {
			// Keep the run alive for several ticks of the same error.
			time.Sleep(200 * time.Millisecond)
		}
		_, stderr := archRunTask(t, Opts{}, "arch:pane", "bad", f, extra)
		got := strings.Count(stderr.String(), "anjir2: architect feed: ")
		if got != 1 {
			t.Errorf("feed error lines = %d, want 1; stderr = %q", got, stderr.String())
		}
		if !strings.Contains(stderr.String(), "invalid syntax") {
			t.Errorf("stderr = %q, want the cursor parse error", stderr.String())
		}
	})

	t.Run("no-notify sends nothing", func(t *testing.T) {
		f := &archHerdr{}
		extra := func(repo, id string) {
			l, err := ledgerFor(repo)
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			if err := l.AddEvent(id, "merge", "quiet"); err != nil {
				t.Fatal(err)
			}
			time.Sleep(20 * time.Millisecond)
		}
		archRunTask(t, Opts{NoNotify: true}, "arch:pane", "0", f, extra)
		if prompts := f.prompts(); len(prompts) != 0 {
			t.Errorf("sender saw %v, want nothing under NoNotify", prompts)
		}
	})
}
