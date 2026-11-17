package app

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// rewriteProject writes a project.toml body, commits it and returns the new head.
func rewriteProject(t *testing.T, repo, body string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "-A")
	gateGit(t, repo, "commit", "-m", "project")
	return gateGit(t, repo, "rev-parse", "HEAD")
}

// readPID reads a pid from path, or 0 when the file is missing or unreadable.
func readPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}

// waitPID waits up to five seconds for path to hold a pid.
func waitPID(t *testing.T, path string) int {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if pid := readPID(path); pid > 0 {
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no pid in %s", path)
	return 0
}

// TestDirtyFilesKeepsOnlyPathLines: a repository with one modified and one
// untracked file lists exactly those two paths, without the status prefix.
func TestDirtyFilesKeepsOnlyPathLines(t *testing.T) {
	repo := t.TempDir()
	gateGit(t, repo, "init", "-b", "main")
	gateGit(t, repo, "config", "user.name", "Test")
	gateGit(t, repo, "config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gateGit(t, repo, "add", "-A")
	gateGit(t, repo, "commit", "-m", "first")
	if err := os.WriteFile(filepath.Join(repo, "tracked.txt"), []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "new.txt"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	files, err := dirtyFiles(repo)
	if err != nil {
		t.Fatalf("dirtyFiles: %v", err)
	}
	got := slices.Clone(files)
	slices.Sort(got)
	want := []string{"new.txt", "tracked.txt"}
	if !slices.Equal(got, want) {
		t.Fatalf("dirtyFiles = %v, want %v", files, want)
	}
}

// TestCheckFreeDiskAtTheFloor: free space exactly at the floor on either path
// does not refuse; one byte below on either path refuses.
func TestCheckFreeDiskAtTheFloor(t *testing.T) {
	wt := filepath.Join(t.TempDir(), "worktrees")
	p := config.Project{WorktreesDir: wt, MinFreeDiskGB: 5}
	floor := uint64(5) * diskGiB

	fakeFree(t, wt, floor, 50*diskGiB)
	if err := checkFreeDisk(p); err != nil {
		t.Fatalf("worktrees dir exactly at the floor refused: %v", err)
	}
	fakeFree(t, wt, floor-1, 50*diskGiB)
	if err := checkFreeDisk(p); err == nil {
		t.Fatal("worktrees dir one byte below the floor did not refuse")
	}
	fakeFree(t, wt, 50*diskGiB, floor)
	if err := checkFreeDisk(p); err != nil {
		t.Fatalf("TMPDIR exactly at the floor refused: %v", err)
	}
	fakeFree(t, wt, 50*diskGiB, floor-1)
	if err := checkFreeDisk(p); err == nil {
		t.Fatal("TMPDIR one byte below the floor did not refuse")
	}
}

// TestGibTextOneDecimal: 1.5 GiB of bytes prints "1.5 GiB", and a read error
// prints "unknown".
func TestGibTextOneDecimal(t *testing.T) {
	if got := gibText(3*diskGiB/2, nil); got != "1.5 GiB" {
		t.Errorf("gibText(1.5 GiB) = %q, want %q", got, "1.5 GiB")
	}
	if got := gibText(0, errors.New("no such path")); got != "unknown" {
		t.Errorf("gibText with a read error = %q, want %q", got, "unknown")
	}
}

// TestGateAliveEdges: with no injected seam, pid 0 and a negative pid are not
// alive and this process is.
func TestGateAliveEdges(t *testing.T) {
	a := New(Opts{})
	if a.gateAlive(0) {
		t.Error("gateAlive(0) = true, want false")
	}
	if a.gateAlive(-1) {
		t.Error("gateAlive(-1) = true, want false")
	}
	if !a.gateAlive(os.Getpid()) {
		t.Error("gateAlive(this process) = false, want true")
	}
}

// TestGateShortSHAEdges: seven characters are returned whole, eight are cut to
// seven, and six are returned whole.
func TestGateShortSHAEdges(t *testing.T) {
	seven := "1234567"
	if got := gateShortSHA(seven); got != seven {
		t.Errorf("gateShortSHA(%q) = %q, want the whole sha", seven, got)
	}
	eight := "12345678"
	if got := gateShortSHA(eight); got != "1234567" {
		t.Errorf("gateShortSHA(%q) = %q, want the first seven", eight, got)
	}
	six := "123456"
	if got := gateShortSHA(six); got != six {
		t.Errorf("gateShortSHA(%q) = %q, want the whole sha", six, got)
	}
}

// TestGateDefaultsBaseToCurrentBranch: with no base_branch the gate runs on the
// current branch's tip; with base_branch set it runs on that branch's tip.
func TestGateDefaultsBaseToCurrentBranch(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	head := rewriteProject(t, f.repo, "test_cmd = \"true\"\n[gate]\ncommand = '''exit 0'''\n")
	fake := &fakeGateStarter{}
	a := New(Opts{GateStarter: fake})
	line, err := a.Gate(f.repo, false)
	if err != nil {
		t.Fatalf("Gate with no base_branch: %v", err)
	}
	if !strings.Contains(line, "started") || !strings.Contains(line, gateShortSHA(head)) {
		t.Fatalf("line = %q, want a start naming %s", line, gateShortSHA(head))
	}
	if len(fake.specs) != 1 || !strings.Contains(strings.Join(fake.specs[0].Argv, " "), "gate --run "+head) {
		t.Fatalf("specs = %+v, want gate --run %s", fake.specs, head)
	}

	g := newGateFixture(t, "exit 0")
	fake = &fakeGateStarter{}
	a = New(Opts{GateStarter: fake})
	line, err = a.Gate(g.repo, false)
	if err != nil {
		t.Fatalf("Gate with base_branch: %v", err)
	}
	if !strings.Contains(line, "started") || !strings.Contains(line, gateShortSHA(g.head)) {
		t.Fatalf("line = %q, want a start naming %s", line, gateShortSHA(g.head))
	}
	if len(fake.specs) != 1 || !strings.Contains(strings.Join(fake.specs[0].Argv, " "), "gate --run "+g.head) {
		t.Fatalf("specs = %+v, want gate --run %s", fake.specs, g.head)
	}
}

// TestGateRunNoCleanupWarningWhenCleanupWorks: a passing run whose scratch
// folder and worktree are removed logs no warning.
func TestGateRunNoCleanupWarningWhenCleanupWorks(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "exit 0")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	if log := gateLog(t, f.repo, f.head); strings.Contains(log, "gate: warning:") {
		t.Errorf("a clean run logged a warning:\n%s", log)
	}
}

// TestGateRowTakesTheNamedRunningRow: the row named by gateRowEnv is taken by
// this process; "0", an empty value and a non-number do not take a row by id.
func TestGateRowTakesTheNamedRunningRow(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	id, err := l.StartGate(f.head, 99999)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(gateRowEnv, strconv.FormatInt(id, 10))
	a := New(Opts{Alive: func(int) bool { return false }})
	got, err := a.gateRow(l, f.head, gateShortSHA(f.head))
	if err != nil || got != id {
		t.Fatalf("gateRow with the claimed id = %d, %v; want %d", got, err, id)
	}
	latest, found, err := l.LatestGate(f.head)
	if err != nil || !found || latest.ID != id || latest.Pid != os.Getpid() || latest.Status != ledger.GateRunning {
		t.Fatalf("row = %+v, %v; want the claimed row taken by this process", latest, err)
	}

	other := "0123456789abcdef0123456789abcdef01234567"
	own, err := l.StartGate(other, os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	for _, env := range []string{"0", "", "not-a-number"} {
		t.Setenv(gateRowEnv, env)
		got, err := a.gateRow(l, other, gateShortSHA(other))
		if err != nil || got != own {
			t.Errorf("gateRow with %s=%q = %d, %v; want the owned row %d", gateRowEnv, env, got, err, own)
		}
	}
}

// TestGateRowRetiresALostRowAndStartsANewOne: a running row whose pid is gone
// is ended as failed with the lost reason, and gateRow returns a new row.
func TestGateRowRetiresALostRowAndStartsANewOne(t *testing.T) {
	f := newGateFixture(t, "exit 0")
	l, err := ledgerFor(f.repo)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()

	old, err := l.StartGate(f.head, 99999)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(gateRowEnv, "")
	a := New(Opts{Alive: func(int) bool { return false }})
	got, err := a.gateRow(l, f.head, gateShortSHA(f.head))
	if err != nil {
		t.Fatalf("gateRow over a lost row: %v", err)
	}
	if got == 0 || got == old {
		t.Fatalf("gateRow = %d, want a new row after %d", got, old)
	}
	gates, err := l.Gates()
	if err != nil {
		t.Fatal(err)
	}
	var retired, started *ledger.Gate
	for i := range gates {
		switch gates[i].ID {
		case old:
			retired = &gates[i]
		case got:
			started = &gates[i]
		}
	}
	if retired == nil || retired.Status != ledger.GateFail || retired.Detail != "lost: pid 99999 gone" {
		t.Fatalf("retired row = %+v, want fail with the lost reason", retired)
	}
	if started == nil || started.Status != ledger.GateRunning || started.Pid != os.Getpid() {
		t.Fatalf("new row = %+v, want a running row with this pid", started)
	}
}

// TestKillGateTreeKillsDescendants: a child in its own process group and the
// gate pid itself are both gone after killGateTree. The gate pid is not a group
// leader here, so the group kill misses it and the final kill is what stops it.
func TestKillGateTreeKillsDescendants(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not found")
	}
	dir := t.TempDir()
	childFile := filepath.Join(dir, "child.pid")
	marker := filepath.Join(dir, "marker")
	perl := "perl -MPOSIX -e 'setpgid(0,0) or die; " +
		"open(P,\">\",\"" + childFile + "\") or die; print P getpid(); close P; " +
		"select(undef,undef,undef,5); " +
		"open(F,\">\",\"" + marker + "\") or die; print F \"late\"'"
	cmd := exec.Command("sh", "-c", perl+" & exec sleep 30")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the tree: %v", err)
	}
	parent := cmd.Process.Pid
	waited := make(chan struct{})
	go func() { _ = cmd.Wait(); close(waited) }()
	t.Cleanup(func() {
		_ = syscall.Kill(parent, syscall.SIGKILL)
		if pid := readPID(childFile); pid > 0 {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})

	child := waitPID(t, childFile)
	if pgid, err := syscall.Getpgid(child); err != nil || pgid != child {
		t.Fatalf("child pgid = %d, %v; want its own group %d", pgid, err, child)
	}
	if pgid, err := syscall.Getpgid(parent); err != nil || pgid == parent {
		t.Fatalf("parent pgid = %d, %v; want a group other than its own pid", pgid, err)
	}

	killGateTree(parent)
	select {
	case <-waited:
	case <-time.After(5 * time.Second):
		t.Fatal("the parent did not exit after killGateTree")
	}
	if err := syscall.Kill(parent, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("parent %d is still alive after killGateTree: %v", parent, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(child, 0); errors.Is(err, syscall.ESRCH) {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := syscall.Kill(child, 0); !errors.Is(err, syscall.ESRCH) {
		t.Errorf("child %d is still alive after killGateTree: %v", child, err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("the child wrote its marker after killGateTree")
	}
}
