package app

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/proc"
)

const stopStall = time.Minute

type stopEnv struct {
	repo    string
	ledger  *ledger.Ledger
	signals []string
	lists   int
	procs   []proc.Proc
	// releaseAfter releases the lock at the n-th list call (0: never).
	releaseAfter int
	out          bytes.Buffer
}

// newStopEnv makes a temp repository whose ledger holds a lock of pid 1234
// taken now.
func newStopEnv(t *testing.T, lock bool) *stopEnv {
	t.Helper()
	e := &stopEnv{repo: t.TempDir()}
	if !lock {
		return e
	}
	if err := os.MkdirAll(filepath.Join(e.repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(e.repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	e.ledger = l
	if ok, err := l.Claim(loop.LockKey, "1234:tok", 3*stopStall); err != nil || !ok {
		t.Fatalf("claim: %v %v", ok, err)
	}
	e.procs = []proc.Proc{{PID: 1234, Elapsed: time.Minute, Command: "/bin/anjir2 watchdog --repo " + e.repo}}
	return e
}

func (e *stopEnv) opts() StopOpts {
	return StopOpts{
		Out:   &e.out,
		Stall: stopStall,
		Poll:  time.Millisecond, Timeout: 100 * time.Millisecond,
		List: func(context.Context) ([]proc.Proc, error) {
			e.lists++
			if e.releaseAfter > 0 && e.lists >= e.releaseAfter {
				_, _ = e.ledger.ReleaseClaim(loop.LockKey, "1234:tok")
			}
			return e.procs, nil
		},
		Signal: func(pid int, sig os.Signal) error {
			e.signals = append(e.signals, fmt.Sprintf("%d %v", pid, sig))
			return nil
		},
	}
}

func (e *stopEnv) stop(t *testing.T) error {
	t.Helper()
	return New(Opts{}).WatchdogStop(context.Background(), e.repo, e.opts())
}

func (e *stopEnv) refused(t *testing.T, want string) {
	t.Helper()
	err := e.stop(t)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v, want it to contain %q", err, want)
	}
	if len(e.signals) != 0 {
		t.Fatalf("signals sent in a refusal: %v", e.signals)
	}
}

func TestWatchdogStopNoLedger(t *testing.T) {
	e := newStopEnv(t, false)
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if got := e.out.String(); got != "watchdog: not running (no lock)\n" {
		t.Errorf("out = %q", got)
	}
	if _, err := os.Stat(filepath.Join(e.repo, ".anjir2")); err == nil {
		t.Error("stop created .anjir2")
	}
	if len(e.signals) != 0 {
		t.Errorf("signals: %v", e.signals)
	}
}

func TestWatchdogStopNoLock(t *testing.T) {
	e := newStopEnv(t, true)
	if _, err := e.ledger.ReleaseClaim(loop.LockKey, "1234:tok"); err != nil {
		t.Fatal(err)
	}
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if got := e.out.String(); got != "watchdog: not running (no lock)\n" {
		t.Errorf("out = %q", got)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals: %v", e.signals)
	}
}

func TestWatchdogStopStops(t *testing.T) {
	e := newStopEnv(t, true)
	e.releaseAfter = 3 // the check list, then two polls
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if len(e.signals) != 1 || e.signals[0] != "1234 interrupt" {
		t.Errorf("signals = %v, want one SIGINT to 1234", e.signals)
	}
	if got := e.out.String(); got != "watchdog: stopped pid 1234\n" {
		t.Errorf("out = %q", got)
	}
}

func TestWatchdogStopPidGoneEndsWait(t *testing.T) {
	e := newStopEnv(t, true)
	o := e.opts()
	calls := 0
	o.List = func(context.Context) ([]proc.Proc, error) {
		calls++
		if calls > 1 {
			return nil, nil
		}
		return e.procs, nil
	}
	if err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o); err != nil {
		t.Fatal(err)
	}
	if len(e.signals) != 1 {
		t.Errorf("signals = %v", e.signals)
	}
}

func TestWatchdogStopPidNotListed(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs = []proc.Proc{{PID: 99, Command: "anjir2 watchdog"}}
	e.refused(t, "not in the process list")
}

func TestWatchdogStopOtherProgram(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "vim x"
	e.refused(t, `lock names pid 1234 but its command line is "vim x": not signalled`)
}

func TestWatchdogStopNotWatchdogCommand(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "/bin/anjir2 run something"
	e.refused(t, "its command line is")
}

func TestWatchdogStopOtherRepo(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "/bin/anjir2 watchdog --repo " + t.TempDir()
	e.refused(t, "not this repository")
}

func TestWatchdogStopRepoThroughSymlink(t *testing.T) {
	e := newStopEnv(t, true)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(e.repo, link); err != nil {
		t.Fatal(err)
	}
	e.procs[0].Command = "/bin/anjir2 watchdog --repo " + link
	e.releaseAfter = 2
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
}

func TestWatchdogStopStartedAfterLock(t *testing.T) {
	e := newStopEnv(t, true)
	// The lock was taken now; a process that started 2h ago did not start
	// later, but one with a clock far in the future of the lock did.
	o := e.opts()
	o.Now = func() time.Time { return time.Now().Add(3 * stopStall) }
	e.procs[0].Elapsed = time.Second // started 3 stall bounds + after the lock time
	err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o)
	if err == nil || !strings.Contains(err.Error(), "started after the lock") {
		t.Fatalf("error = %v", err)
	}
	if len(e.signals) != 0 {
		t.Errorf("signals: %v", e.signals)
	}
}

func TestWatchdogStopTimeout(t *testing.T) {
	e := newStopEnv(t, true)
	err := e.stop(t)
	want := "sent SIGINT to pid 1234 but it is still running after"
	if runtime.GOOS == "windows" {
		want = "sent stop request to pid 1234 but it is still running after"
	}
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("error = %v", err)
	}
	const cure = `; it releases its lock when its current tick ends: run anjir2 watchdog stop again, and start a new watchdog only after it prints "stopped pid" or "not running (no lock)"`
	if !strings.HasSuffix(err.Error(), cure) {
		t.Errorf("error = %q, want it to end with the next step %q", err, cure)
	}
	if len(e.signals) != 1 {
		t.Errorf("signals = %v", e.signals)
	}
}

func TestWatchdogStopInvalidLock(t *testing.T) {
	for _, value := range []string{"garbage", "99999999999:nopid:tok", "1:1:tok"} {
		e := newStopEnv(t, true)
		if err := e.ledger.SetSetting(loop.LockKey, value); err != nil {
			t.Fatal(err)
		}
		e.refused(t, "is not a lock")
	}
}

func TestWatchdogStopSameOwnerRenewalIsNotRelease(t *testing.T) {
	e := newStopEnv(t, true)
	o := e.opts()
	o.List = func(context.Context) ([]proc.Proc, error) {
		// The live watchdog keeps renewing its lock after the signal.
		_, _ = e.ledger.RenewClaim(loop.LockKey, "1234:tok", 4*stopStall)
		return e.procs, nil
	}
	err := New(Opts{}).WatchdogStop(context.Background(), e.repo, o)
	if err == nil || !strings.Contains(err.Error(), "still running") {
		t.Fatalf("error = %v, want still running", err)
	}
	if strings.Contains(e.out.String(), "stopped") {
		t.Errorf("out = %q", e.out.String())
	}
}

func TestWatchdogStopDuplicateRepoRefused(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "/bin/anjir2 watchdog --repo " + e.repo + " --repo " + t.TempDir()
	e.refused(t, "more than once")
	e.procs[0].Command = "/bin/anjir2 watchdog --repo=" + e.repo + " --repo " + t.TempDir()
	e.refused(t, "more than once")
}

func TestWatchdogStopRelativeRepoRefused(t *testing.T) {
	e := newStopEnv(t, true)
	t.Chdir(e.repo)
	e.procs[0].Command = "/bin/anjir2 watchdog --repo ."
	e.refused(t, "is relative")
}

func TestWatchdogStopBinaryNameExact(t *testing.T) {
	e := newStopEnv(t, true)
	for _, cmd := range []string{
		"/bin/anjir2-old watchdog --repo " + e.repo,
		"anjir2x watchdog --repo " + e.repo,
		"/bin/xanjir2 watchdog --repo " + e.repo,
	} {
		e.procs[0].Command = cmd
		e.refused(t, "its command line is")
	}
}

func TestWatchdogStopWatchdogMustBeFirstArgument(t *testing.T) {
	e := newStopEnv(t, true)
	for _, cmd := range []string{
		"/bin/anjir2 run watchdog --repo " + e.repo,
		"/bin/anjir2 --repo " + e.repo + " watchdog",
		"/bin/anjir2",
	} {
		e.procs[0].Command = cmd
		e.refused(t, "its command line is")
	}
}

func TestWatchdogStopRepoRequired(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "/bin/anjir2 watchdog"
	e.refused(t, "has no --repo")
}

func TestWatchdogStopAcceptsExactLine(t *testing.T) {
	e := newStopEnv(t, true)
	e.procs[0].Command = "/path/anjir2 watchdog --repo " + e.repo
	e.releaseAfter = 2
	if err := e.stop(t); err != nil {
		t.Fatal(err)
	}
	if len(e.signals) != 1 {
		t.Errorf("signals = %v, want one", e.signals)
	}
}

// TestWatchdogStopCancelledWait: a cancelled ctx ends the wait at once with the
// ctx error, although the lock is never released, and prints no success.
func TestWatchdogStopCancelledWait(t *testing.T) {
	e := newStopEnv(t, true)
	ctx, cancel := context.WithCancel(context.Background())
	o := e.opts()
	o.Timeout = 2 * time.Second
	o.Poll = time.Millisecond
	signal := o.Signal
	o.Signal = func(pid int, sig os.Signal) error {
		cancel()
		return signal(pid, sig)
	}
	start := time.Now()
	err := New(Opts{}).WatchdogStop(ctx, e.repo, o)
	if err == nil || !strings.Contains(err.Error(), "cancel") {
		t.Fatalf("error = %v, want a cancel error", err)
	}
	if time.Since(start) > time.Second {
		t.Errorf("wait took %s after cancel", time.Since(start))
	}
	if e.out.Len() != 0 {
		t.Errorf("out = %q, want nothing", e.out.String())
	}
}

// TestWatchdogStopWaitDefaults: a zero poll and timeout mean 200ms and 60s; a
// set value is kept.
func TestWatchdogStopWaitDefaults(t *testing.T) {
	poll, timeout := StopOpts{}.waits()
	if poll != 200*time.Millisecond || timeout != 60*time.Second {
		t.Errorf("zero options wait %s, %s; want 200ms, 1m0s", poll, timeout)
	}
	poll, timeout = StopOpts{Poll: time.Millisecond, Timeout: 3 * time.Second}.waits()
	if poll != time.Millisecond || timeout != 3*time.Second {
		t.Errorf("set options wait %s, %s; want 1ms, 3s", poll, timeout)
	}
}

// TestWatchdogStopRetryAfterTimeout: the two outcomes the timeout error names
// are what a retry prints. A watchdog that released its lock after the first
// stop gave up leaves "not running (no lock)" and no second signal; one still
// listed that releases during the retry's wait leaves "stopped pid".
func TestWatchdogStopRetryAfterTimeout(t *testing.T) {
	t.Run("released between the two stops", func(t *testing.T) {
		e := newStopEnv(t, true)
		if err := e.stop(t); err == nil || !strings.Contains(err.Error(), `"not running (no lock)"`) {
			t.Fatalf("first stop error = %v, want the timeout naming the retry outcomes", err)
		}
		if _, err := e.ledger.ReleaseClaim(loop.LockKey, "1234:tok"); err != nil {
			t.Fatal(err)
		}
		e.out.Reset()
		if err := e.stop(t); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.out.String(); got != "watchdog: not running (no lock)\n" {
			t.Errorf("retry out = %q, want the no-lock line", got)
		}
		if len(e.signals) != 1 {
			t.Errorf("signals = %v, want only the first stop's", e.signals)
		}
	})
	t.Run("released during the retry", func(t *testing.T) {
		e := newStopEnv(t, true)
		if err := e.stop(t); err == nil || !strings.Contains(err.Error(), `"stopped pid"`) {
			t.Fatalf("first stop error = %v, want the timeout naming the retry outcomes", err)
		}
		e.out.Reset()
		e.releaseAfter = e.lists + 2
		if err := e.stop(t); err != nil {
			t.Fatalf("retry: %v", err)
		}
		if got := e.out.String(); got != "watchdog: stopped pid 1234\n" {
			t.Errorf("retry out = %q, want the stopped line", got)
		}
	})
}
