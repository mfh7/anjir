package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// continueNotifyGit runs git in dir and returns its trimmed output.
func continueNotifyGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// continueNotifySetup leaves task T-1 stopped by an outside stop after its
// tested checkpoint, in a real worktree, ready for a continue.
func continueNotifySetup(t *testing.T, testCmd, stage string, fixUsed bool) (repo, id, worktree string, l *ledger.Ledger, f *boardFake, a *App) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("HERDR_PANE_ID", "")

	repo = t.TempDir()
	continueNotifyGit(t, repo, "init", "-b", "main")
	continueNotifyGit(t, repo, "config", "user.name", "Test")
	continueNotifyGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "base.txt"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	continueNotifyGit(t, repo, "add", "base.txt")
	continueNotifyGit(t, repo, "commit", "-m", "base")

	worktrees := filepath.Join(t.TempDir(), "wt")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	project := fmt.Sprintf("test_cmd = %q\nworktrees_dir = %q\n", testCmd, worktrees)
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(project), 0o644); err != nil {
		t.Fatal(err)
	}
	bootstrap := New(Opts{})
	if _, err := bootstrap.Init(repo, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	if err := bootstrap.Set(repo, "watchdog", "off"); err != nil {
		t.Fatalf("Set watchdog: %v", err)
	}
	continueNotifyGit(t, repo, "add", "-A")
	// Init leaves the repository clean, so this commit may carry nothing.
	continueNotifyGit(t, repo, "commit", "--allow-empty", "-m", "config")

	worktree = filepath.Join(worktrees, "T-1")
	continueNotifyGit(t, repo, "worktree", "add", "-b", "t/1-continue-me", worktree, "main")
	if err := os.WriteFile(filepath.Join(worktree, "marker.txt"), []byte("worker work\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	continueNotifyGit(t, worktree, "add", "marker.txt")
	continueNotifyGit(t, worktree, "commit", "-m", "worker: marker")

	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	id, err = l.NewTask("Continue me", "one-shot", "t/1-continue-me")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	encoded, err := json.Marshal(flow.Request{Title: "Continue me", Prompt: "add marker", Harness: "pi", Model: "test/model"})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetTaskRequest(id, string(encoded), worktree); err != nil {
		t.Fatalf("SetTaskRequest: %v", err)
	}
	sha := continueNotifyGit(t, worktree, "rev-parse", "HEAD")
	checkpoint := fmt.Sprintf(`{"stage":%q,"sha":%q,"harness":"pi","model":"test/model","fix_used":%t}`, stage, sha, fixUsed)
	if err := l.AddEvent(id, "checkpoint", checkpoint); err != nil {
		t.Fatalf("AddEvent checkpoint: %v", err)
	}
	if err := l.AddEvent(id, "cause", "outside"); err != nil {
		t.Fatalf("AddEvent cause: %v", err)
	}
	if err := l.SetStatus(id, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	f = &boardFake{repo: repo, paneExists: true}
	a = New(Opts{Herdr: f})
	return repo, id, worktree, l, f, a
}

// TestContinueNotifiesStop: a continue this process claimed that ends stopped
// sends one stopped line to the manager.
func TestContinueNotifiesStop(t *testing.T) {
	repo, id, _, _, f, a := continueNotifySetup(t, "false", "fixed", true)
	t.Setenv("HERDR_PANE_ID", "w8:pM")

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err == nil {
		t.Fatal("Continue: want the stop")
	}
	if len(f.prompts) != 1 {
		t.Fatalf("prompts = %v, want exactly one stopped line", f.prompts)
	}
	if !strings.HasPrefix(f.prompts[0][1], "anjir2: "+id+" stopped: ") {
		t.Errorf("prompt text = %q, want the stopped line", f.prompts[0][1])
	}
}

// TestContinueRefusedSendsNothing: a refused plan changes no pid and sends no
// line. The same pid rule covers the loser of a concurrent claim.
func TestContinueRefusedSendsNothing(t *testing.T) {
	repo, id, worktree, l, f, a := continueNotifySetup(t, "true", "tested", false)
	t.Setenv("HERDR_PANE_ID", "w8:pM")
	if err := l.SetClientPID(id, 4242); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktree, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, false, flow.Lane{}, &out); err == nil {
		t.Fatal("Continue: want a refusal")
	}
	if len(f.prompts) != 0 {
		t.Fatalf("prompts = %v, want none on a refusal", f.prompts)
	}
	if pid, ok, err := l.ClientPID(id); err != nil || !ok || pid != 4242 {
		t.Fatalf("ClientPID = %d, %v, %v; want the other process's 4242", pid, ok, err)
	}
}

// TestContinueDryRunSendsNothing: a dry run claims nothing and sends no line.
func TestContinueDryRunSendsNothing(t *testing.T) {
	repo, id, _, _, f, a := continueNotifySetup(t, "true", "tested", false)
	t.Setenv("HERDR_PANE_ID", "w8:pM")

	var out bytes.Buffer
	if err := a.Continue(context.Background(), repo, id, true, flow.Lane{}, &out); err != nil {
		t.Fatalf("Continue: %v", err)
	}
	if len(f.prompts) != 0 {
		t.Fatalf("prompts = %v, want none on a dry run", f.prompts)
	}
}

// TestNotificationOutsideStopNamesNextStep: an outside stop names the dry-run
// continue line as its next step.
func TestNotificationOutsideStopNamesNextStep(t *testing.T) {
	repo, id, _, l, f, a := continueNotifySetup(t, "true", "tested", false)
	t.Setenv("HERDR_PANE_ID", "w8:pM")

	a.notifyResultIn(context.Background(), a.herdrClient(repo), l, repo, id)

	want := "anjir2: " + id + " stopped: no reason recorded. Next: anjir2 continue " + id +
		" (dry run: continue " + id + ": land after the tested checkpoint (1 of 3))"
	if len(f.prompts) != 1 || f.prompts[0][1] != want {
		t.Fatalf("prompts = %v, want %q", f.prompts, want)
	}
}

// TestNotificationOutsideStopContinueRefused: an outside stop whose continue
// refuses says so and tells the manager to close and relaunch.
func TestNotificationOutsideStopContinueRefused(t *testing.T) {
	repo, id, worktree, l, f, a := continueNotifySetup(t, "true", "tested", false)
	t.Setenv("HERDR_PANE_ID", "w8:pM")
	if err := os.WriteFile(filepath.Join(worktree, "dirty.txt"), []byte("dirty\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	a.notifyResultIn(context.Background(), a.herdrClient(repo), l, repo, id)

	if len(f.prompts) != 1 {
		t.Fatalf("prompts = %v, want one line", f.prompts)
	}
	got := f.prompts[0][1]
	if !strings.HasPrefix(got, "anjir2: "+id+" stopped: no reason recorded. Continue refused: the worktree ") {
		t.Errorf("prompt text = %q, want the continue refusal", got)
	}
	if !strings.HasSuffix(got, "; close it and relaunch") {
		t.Errorf("prompt text = %q, want the close-and-relaunch tail", got)
	}
}

// TestNotificationOtherCauseUnchanged: a cause other than outside keeps today's
// decision tail.
func TestNotificationOtherCauseUnchanged(t *testing.T) {
	t.Setenv("HERDR_PANE_ID", "w8:pM")
	a, f, l, id := notifyFixture(t, "stopped", Opts{})
	if err := l.AddEvent(id, "cause", "brief"); err != nil {
		t.Fatal(err)
	}
	if err := l.AddEvent(id, "escalate", "the brief has gaps"); err != nil {
		t.Fatal(err)
	}

	a.notifyResultIn(context.Background(), a.herdrClient(f.repo), l, f.repo, id)

	want := "anjir2: " + id + " stopped: the brief has gaps. It needs a decision: anjir2 show " + id
	if len(f.prompts) != 1 || f.prompts[0][1] != want {
		t.Fatalf("prompts = %v, want %q", f.prompts, want)
	}
}
