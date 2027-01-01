package app

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/gitx"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// gateFixture is a clean repository on main with a committed config.
type gateFixture struct {
	repo string
	head string
}

// gateGit runs git in dir and fails the test on an error.
func gateGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newGateFixture makes a repository whose project.toml has the given gate
// command; an empty command leaves [gate] out.
func newGateFixture(t *testing.T, command string) gateFixture {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "init", "-b", "main")
	gateGit(t, repo, "config", "user.name", "Test")
	gateGit(t, repo, "config", "user.email", "test@example.com")
	body := "test_cmd = \"true\"\nbase_branch = \"main\"\n"
	if command != "" {
		body += "[gate]\ncommand = '''" + command + "'''\n"
	}
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(".anjir2/ledger.db\n.anjir2/ledger.db-*\n.anjir2/gates/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "file.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "-A")
	gateGit(t, repo, "commit", "-m", "first")
	return gateFixture{repo: repo, head: gateGit(t, repo, "rev-parse", "HEAD")}
}

// setManagerPane writes the manager pane into the repository's ledger.
func setManagerPane(t *testing.T, repo string) {
	t.Helper()
	l, err := ledgerFor(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.SetSetting(managerPaneKey, "mgr-pane"); err != nil {
		t.Fatal(err)
	}
}

// fakeGateStarter records every start instead of running a process.
type fakeGateStarter struct {
	specs []StartSpec
	pid   int
	err   error
}

func (f *fakeGateStarter) StartGate(spec StartSpec) (int, error) {
	f.specs = append(f.specs, spec)
	if f.err != nil {
		return 0, f.err
	}
	if f.pid == 0 {
		return 4321, nil
	}
	return f.pid, nil
}

// gateLog reads the gate log of sha.
func gateLog(t *testing.T, repo, sha string) string {
	t.Helper()
	path, err := gateLogPath(repo, gateShortSHA(sha))
	if err != nil {
		t.Fatalf("gate log path: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read gate log: %v", err)
	}
	return string(data)
}

// gateStartedLog returns the log path of a "started (log ...)" line.
func gateStartedLog(t *testing.T, line string) string {
	t.Helper()
	const marker = "started (log "
	i := strings.Index(line, marker)
	if i < 0 || !strings.HasSuffix(line, ")") {
		t.Fatalf("line = %q, want a started line with a log path", line)
	}
	return line[i+len(marker) : len(line)-1]
}

// writeOldGitignore commits the .gitignore of a repository set up before the
// gates line was ignored: the ledger and the inbox, but no gates folder.
func writeOldGitignore(t *testing.T, repo string) {
	t.Helper()
	body := ".anjir2/ledger.db\n.anjir2/ledger.db-*\n.anjir2/inbox/\n"
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "-A")
	gateGit(t, repo, "commit", "-m", "old gitignore")
}

// TestGateRunPass: a passing command records pass, removes its worktree and
// sends one line to the manager.
func TestGateRunPass(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "exit 0")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != ledger.GatePass || gates[0].Detail != "" || gates[0].EndedAt.IsZero() {
		t.Fatalf("gates = %+v, %v; want one pass", gates, err)
	}
	p, err := config.Load(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(p.WorktreesDir, "gate-"+gateShortSHA(f.head))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("gate worktree %s remains after a pass", dir)
	}
}

// TestGateRunFail: a failing command records fail with the exit reason in the
// row and at the end of the log.
func TestGateRunFail(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	f := newGateFixture(t, "exit 3")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != ledger.GateFail || gates[0].Detail != "exit status 3" {
		t.Fatalf("gates = %+v, %v; want one fail with the exit reason", gates, err)
	}
	if log := gateLog(t, f.repo, f.head); !strings.Contains(log, "gate: exit status 3") {
		t.Errorf("log = %q, want the reason at the end", log)
	}
	if len(fake.notified) != 1 {
		t.Fatalf("sent %+v, want one message", fake.notified)
	}
	fields := strings.Fields(fake.notified[0].text)
	inbox, err := os.ReadFile(filepath.Join(f.repo, config.StateDir, "inbox", "manager", filepath.Base(fields[len(fields)-1])))
	if err != nil {
		t.Fatalf("read the manager inbox: %v", err)
	}
	if !strings.Contains(string(inbox), "gate FAIL "+gateShortSHA(f.head)+": exit status 3") {
		t.Errorf("message = %q, want one FAIL line", inbox)
	}
}

// TestGateRunTimeout: a command that outlives the timeout records fail with
// the timeout reason.
func TestGateRunTimeout(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "sleep 5")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}, GateTimeout: 100 * time.Millisecond})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != ledger.GateFail || !strings.Contains(gates[0].Detail, "timeout after") {
		t.Fatalf("gates = %+v, %v; want one timeout fail", gates, err)
	}
	if log := gateLog(t, f.repo, f.head); !strings.Contains(log, "gate: timeout after") {
		t.Errorf("log = %q, want the timeout reason", log)
	}
}

// TestGateStartSkipsRunningAndPassed: a running gate and a passed gate start
// nothing; --again reruns the passed one.
func TestGateStartSkipsRunningAndPassed(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	id, err := l.StartGate(f.head, os.Getpid())
	if err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	fake := &fakeGateStarter{}
	a := New(Opts{GateStarter: fake, Alive: func(int) bool { return true }})
	line, err := a.Gate(f.repo, false)
	if err != nil || !strings.Contains(line, "is running since") {
		t.Fatalf("Gate with a running row = %q, %v; want the running line", line, err)
	}
	if len(fake.specs) != 0 {
		t.Fatalf("started %d runs over a running gate, want none", len(fake.specs))
	}

	l, err = ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.EndGate(id, ledger.GatePass, ""); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	line, err = a.Gate(f.repo, false)
	if err != nil || !strings.Contains(line, "passed at") {
		t.Fatalf("Gate over a passed gate = %q, %v; want the passed line", line, err)
	}
	if len(fake.specs) != 0 {
		t.Fatalf("started %d runs over a passed gate, want none", len(fake.specs))
	}
	logPath, err := gateLogPath(f.repo, gateShortSHA(f.head))
	if err != nil {
		t.Fatal(err)
	}
	line, err = a.Gate(f.repo, true)
	if err != nil || !strings.Contains(line, "started (log "+logPath+")") {
		t.Fatalf("Gate --again = %q, %v; want a start", line, err)
	}
	if len(fake.specs) != 1 || !strings.Contains(strings.Join(fake.specs[0].Argv, " "), "gate --run "+f.head) {
		t.Fatalf("start specs = %+v, want one gate --run", fake.specs)
	}
}

// TestGateLostWhenPidDead: a running row whose pid is gone reads as lost.
func TestGateLostWhenPidDead(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartGate(f.head, 99999); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	a := New(Opts{Alive: func(int) bool { return false }})
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != gateLost {
		t.Fatalf("gates = %+v, %v; want one lost row", gates, err)
	}
}

// TestGateStartRetiresLostRow: a lost row is stored as fail before a new run
// starts.
func TestGateStartRetiresLostRow(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartGate(f.head, 99999); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	fake := &fakeGateStarter{pid: 4321}
	a := New(Opts{GateStarter: fake, Alive: func(pid int) bool { return pid == 4321 }})
	line, err := a.Gate(f.repo, false)
	if err != nil || !strings.Contains(line, "started") {
		t.Fatalf("Gate over a lost row = %q, %v; want a start", line, err)
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 2 {
		t.Fatalf("gates = %+v, %v; want the retired row and the new one", gates, err)
	}
	if gates[0].Status != ledger.GateFail || gates[0].Detail != "lost: pid 99999 gone" || gates[1].Status != ledger.GateRunning || gates[1].Pid != 4321 {
		t.Errorf("gates = %+v, want fail with lost detail then a running row", gates)
	}
}

// TestGateRunCleansCrashedLeftover: a registered worktree and branch left by a
// crashed gate do not stop the next run, which removes them at the end.
func TestGateRunCleansCrashedLeftover(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "exit 0")
	setManagerPane(t, f.repo)
	p, err := config.Load(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	sha7 := gateShortSHA(f.head)
	dir := filepath.Join(p.WorktreesDir, "gate-"+sha7)
	branch := "anjir2/gate-" + sha7
	if err := gitx.AddLandWorktree(f.repo, dir, branch, f.head); err != nil {
		t.Fatalf("leave a crashed gate worktree: %v", err)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("leftover worktree missing before the run: %v", err)
	}
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun over a leftover: %v", err)
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != ledger.GatePass {
		t.Fatalf("gates = %+v, %v; want one pass", gates, err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("leftover worktree %s remains", dir)
	}
	if got := gateGit(t, f.repo, "branch", "--list", branch); got != "" {
		t.Errorf("leftover branch %s remains: %q", branch, got)
	}
}

// TestGateNoCommand: no [gate] command is an error and records nothing.
func TestGateNoCommand(t *testing.T) {
	f := newGateFixture(t, "")
	a := New(Opts{})
	_, err := a.Gate(f.repo, false)
	if err == nil || !strings.Contains(err.Error(), "no [gate] command in project.toml") {
		t.Fatalf("Gate with no command = %v, want the no-command error", err)
	}
	if _, err := os.Stat(filepath.Join(f.repo, ledgerPath)); !os.IsNotExist(err) {
		t.Errorf("a ledger was made for a repository with no gate command")
	}
	if err := a.GateRun(f.repo, f.head); err == nil || !strings.Contains(err.Error(), "no [gate] command in project.toml") {
		t.Errorf("GateRun with no command = %v, want the no-command error", err)
	}
}

// TestGateConcurrentStartsOnlyOne: two starts of one sha claim one row and
// launch one process.
func TestGateConcurrentStartsOnlyOne(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	fake := &fakeGateStarter{}
	a := New(Opts{GateStarter: fake, Alive: func(int) bool { return true }})
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := a.Gate(f.repo, false); err != nil {
				t.Errorf("Gate: %v", err)
			}
		}()
	}
	wg.Wait()
	if len(fake.specs) != 1 {
		t.Fatalf("started %d runs, want one", len(fake.specs))
	}
	gates, err := a.Gates(f.repo)
	if err != nil || len(gates) != 1 || gates[0].Status != ledger.GateRunning {
		t.Fatalf("gates = %+v, %v; want one running row", gates, err)
	}
}

// TestGateRunRejectedKeepsLog: a duplicate run leaves the existing log alone.
func TestGateRunRejectedKeepsLog(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	sha7 := gateShortSHA(f.head)
	logPath, err := gateLogPath(f.repo, sha7)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(logPath, []byte("old output\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.StartGate(f.head, 99999); err != nil {
		l.Close()
		t.Fatal(err)
	}
	l.Close()
	a := New(Opts{Alive: func(int) bool { return true }})
	if err := a.GateRun(f.repo, f.head); err == nil {
		t.Fatal("GateRun accepted a duplicate run")
	}
	data, err := os.ReadFile(logPath)
	if err != nil || string(data) != "old output\n" {
		t.Fatalf("log = %q, %v; want the old output", data, err)
	}
}

// TestGateLogOutsideRepository: a repository set up before the gates line was
// ignored stays clean after a gate run, and the log lives under the home.
func TestGateLogOutsideRepository(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "exit 0")
	setManagerPane(t, f.repo)
	writeOldGitignore(t, f.repo)
	f.head = gateGit(t, f.repo, "rev-parse", "HEAD")

	a := New(Opts{Stderr: &bytes.Buffer{}, GateStarter: &fakeGateStarter{}, Alive: func(int) bool { return false }})
	line, err := a.Gate(f.repo, false)
	if err != nil {
		t.Fatalf("Gate: %v", err)
	}
	logPath := gateStartedLog(t, line)
	if !filepath.IsAbs(logPath) {
		t.Fatalf("started line names %q, want an absolute path", logPath)
	}
	if rel, err := filepath.Rel(f.repo, logPath); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatalf("gate log %q is inside the repository", logPath)
	}
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	if out := gateGit(t, f.repo, "status", "--porcelain", "--untracked-files=all"); out != "" {
		t.Errorf("git status after a gate run = %q, want empty", out)
	}
	if _, err := os.Stat(filepath.Join(f.repo, config.StateDir, "gates")); !os.IsNotExist(err) {
		t.Errorf(".anjir2/gates exists in the repository: %v", err)
	}
}

// TestGateRunTimeoutStopsDescendants: a timed-out gate leaves no child that
// writes after the run ended.
func TestGateRunTimeoutStopsDescendants(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	marker := filepath.Join(t.TempDir(), "marker")
	f := newGateFixture(t, "(sleep 0.5; echo late > '"+marker+"') & wait")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}, GateTimeout: 100 * time.Millisecond})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	time.Sleep(700 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("a descendant wrote after the timeout")
	}
}
