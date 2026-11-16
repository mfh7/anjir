package app_test

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// recordingStarter records the watchdog starts a run asks for. The real
// starter refuses inside a test, so every run test injects this one.
type recordingStarter struct {
	mu    sync.Mutex
	specs []app.StartSpec
}

func (s *recordingStarter) Start(spec app.StartSpec) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.specs = append(s.specs, spec)
	return nil
}

func (s *recordingStarter) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.specs)
}

// runStarts returns the starts a run made, with the harness and model stored
// so the fake worker can finish.
func runStarts(t *testing.T, opts func(*app.Opts), setting string) (*recordingStarter, string) {
	t.Helper()
	isolateSessions(t)
	_, f, repo := readyRepo(t)
	t.Setenv("HERDR_PANE_ID", "w8:pA")
	st := &recordingStarter{}
	o := app.Opts{Herdr: f, HerdrBin: noRealHerdr, Starter: st, Stderr: io.Discard, Handoff: 50 * time.Millisecond}
	wiring := app.New(o)
	if err := wiring.Set(repo, "worker.harness", "pi"); err != nil {
		t.Fatalf("Set harness: %v", err)
	}
	if err := wiring.Set(repo, "worker.model", "test/model"); err != nil {
		t.Fatalf("Set model: %v", err)
	}
	if setting == "" {
		setting = "on"
	}
	if err := wiring.Set(repo, "watchdog", setting); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	if opts != nil {
		opts(&o)
	}
	f.onRun = workerCommitsAndReports(t, app.New(o), repo)
	if _, err := app.New(o).Run(context.Background(), repo, flow.Request{Title: "Wired", Prompt: "work"}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	return st, repo
}

// TestRunStartsTheWatchdogDetached: a run inside herdr starts one watchdog with
// the watchdog argv, and neither the start nor the run leaves a file in the
// repository that git would show.
func TestRunStartsTheWatchdogDetached(t *testing.T) {
	testenv.TempDir(t)
	st, repo := runStarts(t, nil, "")
	if got := st.count(); got != 1 {
		t.Fatalf("watchdog starts = %d, want 1", got)
	}
	spec := st.specs[0]
	if len(spec.Argv) < 2 || spec.Argv[1] != "watchdog" {
		t.Errorf("argv = %v, want the watchdog command", spec.Argv)
	}
	if spec.Dir != repo {
		t.Errorf("dir = %q, want the repository %q", spec.Dir, repo)
	}
	if !filepath.IsAbs(spec.Log) {
		t.Errorf("log = %q, want an absolute path", spec.Log)
	}
	if strings.HasPrefix(spec.Log, repo) {
		t.Errorf("log %q is inside the repository", spec.Log)
	}
	if status := git(t, repo, "status", "--porcelain"); status != "" {
		t.Errorf("repository is dirty after the run:\n%s", status)
	}
}

// TestRunHonoursTheWatchdogSwitches: --no-watchdog and the off setting each
// start nothing, and the dry-run setting starts one with --dry-run.
func TestRunHonoursTheWatchdogSwitches(t *testing.T) {
	testenv.TempDir(t)
	t.Run("no-watchdog flag", func(t *testing.T) {
		st, _ := runStarts(t, func(o *app.Opts) { o.NoWatchdog = true }, "")
		if got := st.count(); got != 0 {
			t.Errorf("watchdog starts = %d, want 0", got)
		}
	})
	t.Run("off setting", func(t *testing.T) {
		st, _ := runStarts(t, nil, "off")
		if got := st.count(); got != 0 {
			t.Errorf("watchdog starts = %d, want 0", got)
		}
	})
	t.Run("dry-run setting", func(t *testing.T) {
		st, _ := runStarts(t, nil, "dry-run")
		if got := st.count(); got != 1 {
			t.Fatalf("watchdog starts = %d, want 1", got)
		}
		if argv := strings.Join(st.specs[0].Argv, " "); !strings.HasSuffix(argv, " --dry-run") {
			t.Errorf("argv = %q, want --dry-run", argv)
		}
	})
}
