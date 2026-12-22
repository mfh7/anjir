package app

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// requireGateRow asserts that the only gate row of repo has status and detail.
func requireGateRow(t *testing.T, a *App, repo, status, detail string) {
	t.Helper()
	gates, err := a.Gates(repo)
	if err != nil || len(gates) != 1 || gates[0].Status != status || !strings.Contains(gates[0].Detail, detail) {
		t.Fatalf("gates = %+v, %v; want one %s row with %q", gates, err, status, detail)
	}
}

// TestGateRunTimeoutStopsOrphans: a child that left the process tree but stayed
// in the group is killed by the group kill at the timeout.
func TestGateRunTimeoutStopsOrphans(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	marker := filepath.Join(t.TempDir(), "marker")
	f := newGateFixture(t, "( (sleep 2; echo late > '"+marker+"') & ); sleep 5")
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}, GateTimeout: 100 * time.Millisecond})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	requireGateRow(t, a, f.repo, ledger.GateFail, "timeout after")
	time.Sleep(2500 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Error("an orphan wrote after the timeout")
	}
}

// TestGateRunUsesScratchTmpdir: the command runs with TMPDIR set to the run's
// scratch folder, which GateRun removes with everything made under it.
func TestGateRunUsesScratchTmpdir(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	out := t.TempDir()
	tmpdirFile := filepath.Join(out, "tmpdir.txt")
	madeFile := filepath.Join(out, "made.txt")
	command := "echo \"$TMPDIR\" > '" + tmpdirFile + "'; mktemp -d \"$TMPDIR/made.XXXXXX\" > '" + madeFile + "'"
	f := newGateFixture(t, command)
	setManagerPane(t, f.repo)
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	requireGateRow(t, a, f.repo, ledger.GatePass, "")

	scratchDir := scratch.Dir(f.repo, "gate-"+gateShortSHA(f.head))
	data, err := os.ReadFile(tmpdirFile)
	if err != nil {
		t.Fatalf("read TMPDIR: %v", err)
	}
	if got := strings.TrimSpace(string(data)); got != scratchDir {
		t.Errorf("TMPDIR = %q, want %q", got, scratchDir)
	}
	made, err := os.ReadFile(madeFile)
	if err != nil {
		t.Fatalf("read the made dir: %v", err)
	}
	madeDir := strings.TrimSpace(string(made))
	if _, err := os.Stat(madeDir); !os.IsNotExist(err) {
		t.Errorf("made dir %s remains", madeDir)
	}
	if _, err := os.Stat(scratchDir); !os.IsNotExist(err) {
		t.Errorf("scratch dir %s remains", scratchDir)
	}
}

// TestGateRunTimeoutRemovesScratch: a timed-out run still removes its scratch
// folder and what the command made under it.
func TestGateRunTimeoutRemovesScratch(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	// A machine too slow to make the directory within the gate timeout gives an
	// attempt that proves nothing, so it is repeated with twice the timeout.
	var (
		a    *App
		f    gateFixture
		made []byte
	)
	for timeout := 100 * time.Millisecond; len(made) == 0; timeout *= 2 {
		if timeout > 30*time.Second {
			t.Fatal("the gate command never made its directory")
		}
		madeFile := filepath.Join(t.TempDir(), "made.txt")
		f = newGateFixture(t, "mktemp -d \"$TMPDIR/made.XXXXXX\" > '"+madeFile+"'; sleep 30")
		setManagerPane(t, f.repo)
		a = New(Opts{Stderr: &bytes.Buffer{}, GateTimeout: timeout})
		if err := a.GateRun(f.repo, f.head); err != nil {
			t.Fatalf("GateRun: %v", err)
		}
		made, _ = os.ReadFile(madeFile) // missing or empty: too slow, try again
	}
	requireGateRow(t, a, f.repo, ledger.GateFail, "timeout after")

	scratchDir := scratch.Dir(f.repo, "gate-"+gateShortSHA(f.head))
	if _, err := os.Stat(scratchDir); !os.IsNotExist(err) {
		t.Errorf("scratch dir %s remains", scratchDir)
	}
	madeDir := strings.TrimSpace(string(made))
	if _, err := os.Stat(madeDir); !os.IsNotExist(err) {
		t.Errorf("made dir %s remains", madeDir)
	}
}

// TestGateRunTimeoutStopsOwnGroupChild: a child in its own process group is
// killed through the descendant snapshot at the timeout, not the group kill.
// Every check is made from the moment GateRun returns, so a slow process listing
// between the timeout and the kill cannot fail it.
func TestGateRunTimeoutStopsOwnGroupChild(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not found")
	}
	installSayFake(t, &fakeSayPanes{})
	// The child is ready once it has left the gate's group and written its pg
	// file. A machine too slow for that within the gate timeout gives an attempt
	// that proves nothing, so it is repeated with twice the timeout.
	var (
		a        *App
		repo     string
		pgFile   string
		ticks    string
		returned time.Time
		before   []byte
	)
	for attempt, timeout := 1, 2*time.Second; ; attempt, timeout = attempt+1, timeout*2 {
		out := t.TempDir()
		pgFile = filepath.Join(out, "pg")
		ticks = filepath.Join(out, "ticks")
		f := newGateFixture(t, ownGroupTicker(pgFile, ticks)+" & wait")
		setManagerPane(t, f.repo)
		pg, tk := pgFile, ticks
		t.Cleanup(func() { killTicker(t, pg, tk) })
		a = New(Opts{Stderr: &bytes.Buffer{}, GateTimeout: timeout})
		if err := a.GateRun(f.repo, f.head); err != nil {
			t.Fatalf("GateRun: %v", err)
		}
		returned = time.Now()
		before, _ = os.ReadFile(ticks)
		if _, err := os.Stat(pgFile); err == nil {
			repo = f.repo
			break
		}
		if attempt == 3 {
			t.Fatalf("the child did not leave the gate's group within the gate timeout of %s", timeout)
		}
	}
	requireGateRow(t, a, repo, ledger.GateFail, "timeout after")

	data, err := os.ReadFile(pgFile)
	if err != nil {
		t.Fatalf("read the pg file: %v", err)
	}
	ids := strings.Fields(string(data))
	if len(ids) != 2 || ids[0] == ids[1] {
		t.Fatalf("pg file = %q, want two different pgids", data)
	}
	time.Sleep(time.Until(returned.Add(500 * time.Millisecond)))
	after, err := os.ReadFile(ticks)
	if err != nil {
		t.Fatalf("read the ticks: %v", err)
	}
	if len(after) != len(before) {
		t.Errorf("a child in its own group still ran after GateRun returned: %d ticks at the return, %d 500 ms later", len(before)/2, len(after)/2)
	}
	// The child leads its own group, so its pid is its pgid. A child that was
	// stopped but never killed writes no tick but stays.
	child, err := strconv.Atoi(ids[0])
	if err != nil {
		t.Fatalf("child pid %q: %v", ids[0], err)
	}
	for deadline := returned.Add(10 * time.Second); ; {
		present, err := tickerPresent(child, ticks)
		if err != nil {
			t.Fatalf("probe the child: %v", err)
		}
		if !present {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("child %d in its own group is still there %s after GateRun returned", child, time.Since(returned).Round(time.Millisecond))
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// ownGroupTicker is a perl child that leaves its parent's process group, writes
// its own and its parent's pgid to pgFile, then appends one line to ticks every
// 50 ms. It stops by itself after 1200 ticks, so a child that no cleanup reaches
// ends within about a minute and writes at most 2400 bytes.
func ownGroupTicker(pgFile, ticks string) string {
	return "perl -MPOSIX -e 'setpgid(0,0) or die; " +
		"open(P,\">\",\"" + pgFile + "\") or die; " +
		"print P getpgrp(0),\" \",getpgrp(getppid()),\"\\n\"; close P; " +
		"for (1..1200) { open(F,\">>\",\"" + ticks + "\") or die; print F \"t\\n\"; close F; " +
		"select(undef,undef,undef,0.05) }'"
}

// tickerPresent reports whether pid still runs the ticker that writes ticks.
// A pid that no process has is gone (ESRCH). A pid that exists, ours (nil) or
// another user's (EPERM), counts only when its command line names ticks, so a
// reused pid is gone too. A pid that is not positive is an error, because
// kill(0) and kill(-n) address process groups.
func tickerPresent(pid int, ticks string) (bool, error) {
	if pid <= 0 {
		return false, fmt.Errorf("pid %d is not a process id", pid)
	}
	switch err := syscall.Kill(pid, 0); {
	case err == nil, errors.Is(err, syscall.EPERM):
	case errors.Is(err, syscall.ESRCH):
		return false, nil
	default:
		return false, fmt.Errorf("signal 0 to pid %d: %w", pid, err)
	}
	out, err := exec.Command("ps", "-p", strconv.Itoa(pid), "-o", "command=").Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return false, nil // the pid ended between the signal and the listing
	}
	if err != nil {
		return false, fmt.Errorf("ps -p %d: %w", pid, err)
	}
	return strings.Contains(string(out), ticks), nil
}

// killTicker kills the ticker of pgFile and ticks if it still runs. It is armed
// before GateRun, so a test that stops early leaves no child behind; it kills
// only a pid whose command line names ticks.
func killTicker(t *testing.T, pgFile, ticks string) {
	data, err := os.ReadFile(pgFile)
	if err != nil {
		return // the child never left the gate's group; the group kill ended it
	}
	ids := strings.Fields(string(data))
	if len(ids) == 0 {
		return
	}
	pid, err := strconv.Atoi(ids[0])
	if err != nil {
		return
	}
	if present, err := tickerPresent(pid, ticks); err == nil && present {
		if err := syscall.Kill(pid, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
			t.Logf("kill the ticker %d: %v", pid, err)
		}
	}
}

// TestTickerPresent: the probe refuses a pid that is not positive, finds a live
// ticker, and counts a dead pid, a pid with another command and another user's
// pid as gone.
func TestTickerPresent(t *testing.T) {
	if _, err := exec.LookPath("perl"); err != nil {
		t.Skip("perl not found")
	}
	for _, pid := range []int{0, -1} {
		if _, err := tickerPresent(pid, "x"); err == nil {
			t.Errorf("tickerPresent(%d) gave no error", pid)
		}
	}
	if present, err := tickerPresent(os.Getpid(), "no-such-ticks-file"); err != nil || present {
		t.Errorf("own pid with another command = %v, %v; want false, nil", present, err)
	}
	if present, err := tickerPresent(1, "no-such-ticks-file"); err != nil || present {
		t.Errorf("pid 1 (another user's process) = %v, %v; want false, nil", present, err)
	}
	dead := exec.Command("true")
	if err := dead.Run(); err != nil {
		t.Fatalf("run true: %v", err)
	}
	if present, err := tickerPresent(dead.Process.Pid, "x"); err != nil || present {
		t.Errorf("ended pid = %v, %v; want false, nil", present, err)
	}
	out := t.TempDir()
	pgFile, ticks := filepath.Join(out, "pg"), filepath.Join(out, "ticks")
	live := exec.Command("sh", "-c", ownGroupTicker(pgFile, ticks))
	if err := live.Start(); err != nil {
		t.Fatalf("start the ticker: %v", err)
	}
	t.Cleanup(func() { _ = live.Process.Kill(); _ = live.Wait() })
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(ticks); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the ticker wrote no tick within 10 s")
		}
	}
	if present, err := tickerPresent(live.Process.Pid, ticks); err != nil || !present {
		t.Errorf("live ticker = %v, %v; want true, nil", present, err)
	}
}

// TestGateRunCreateFailureLogsOnlyNoScratch: a scratch folder that cannot be
// made logs one warning, and no removal warning for a folder never made.
func TestGateRunCreateFailureLogsOnlyNoScratch(t *testing.T) {
	installSayFake(t, &fakeSayPanes{})
	f := newGateFixture(t, "true")
	setManagerPane(t, f.repo)
	if err := os.WriteFile(scratch.Root(f.repo), []byte("not a dir"), 0o644); err != nil {
		t.Fatalf("write the scratch root file: %v", err)
	}
	a := New(Opts{Stderr: &bytes.Buffer{}})
	if err := a.GateRun(f.repo, f.head); err != nil {
		t.Fatalf("GateRun: %v", err)
	}
	requireGateRow(t, a, f.repo, ledger.GatePass, "")
	log := gateLog(t, f.repo, f.head)
	if !strings.Contains(log, "gate: warning: no scratch dir:") {
		t.Errorf("gate log lacks the no-scratch warning:\n%s", log)
	}
	if strings.Contains(log, "scratch dir not removed") {
		t.Errorf("gate log holds a removal warning for a folder never made:\n%s", log)
	}
}
