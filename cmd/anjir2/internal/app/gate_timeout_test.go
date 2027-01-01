package app

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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
	if runtime.GOOS == "windows" {
		// Git's sh shows TMPDIR and the mktemp result in its own slash form;
		// cygpath -w gives back the Windows path Go compares with and stats.
		command = "cygpath -w \"$TMPDIR\" > '" + tmpdirFile + "'; cygpath -w \"$(mktemp -d \"$TMPDIR/made.XXXXXX\")\" > '" + madeFile + "'"
	}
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
		command := "mktemp -d \"$TMPDIR/made.XXXXXX\" > '" + madeFile + "'; sleep 30"
		if runtime.GOOS == "windows" {
			// cygpath -w turns mktemp's slash path into the Windows path the
			// os.Stat below can see.
			command = "cygpath -w \"$(mktemp -d \"$TMPDIR/made.XXXXXX\")\" > '" + madeFile + "'; sleep 30"
		}
		f = newGateFixture(t, command)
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
