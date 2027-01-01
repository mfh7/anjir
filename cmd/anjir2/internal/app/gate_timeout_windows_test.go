//go:build windows

package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The helper processes of these tests are the test binary itself, run in a
// role named by the environment. The roles build a command, a child and a
// grandchild for the job object of joinGateTree.
const (
	gateTreePrefix     = "ANJIR2_GATE_TREE_"
	gateTreeHelperEnv  = gateTreePrefix + "HELPER"
	gateTreeModeEnv    = gateTreePrefix + "MODE"
	gateTreePIDFileEnv = gateTreePrefix + "PID_FILE"
	gateTreeDelayEnv   = gateTreePrefix + "DELAY_MS"

	// gateTreeHelperLife bounds how long a helper waits before it ends by
	// itself. The test ends the helpers earlier; this is the fallback.
	gateTreeHelperLife = 30 * time.Second

	// gateTreeHelperDelay is the pause of the command helper before it starts
	// its child, long enough for the job join that follows cmd.Start.
	gateTreeHelperDelay = 200 * time.Millisecond
)

// gateTreeHelperExitCode is the code of the command helper that leaves a child
// behind.
const gateTreeHelperExitCode = 7

func init() {
	if os.Getenv(gateTreeHelperEnv) == "" {
		return
	}
	os.Exit(gateTreeHelper())
}

// gateTreeHelper runs one helper role and returns its exit code.
func gateTreeHelper() int {
	mode := os.Getenv(gateTreeModeEnv)
	switch mode {
	case "command", "exit":
		time.Sleep(gateTreeHelperDelayDuration())
		childMode := "child"
		if mode == "exit" {
			childMode = "grandchild"
		}
		if err := startGateTreeHelper(childMode); err != nil {
			return 2
		}
		if mode == "exit" {
			deadline := time.Now().Add(10 * time.Second)
			for time.Now().Before(deadline) {
				if _, ok := readGateTreePID(os.Getenv(gateTreePIDFileEnv)); ok {
					return gateTreeHelperExitCode
				}
				time.Sleep(10 * time.Millisecond)
			}
			return 4
		}
		time.Sleep(gateTreeHelperLife)
		return 0
	case "child":
		if err := startGateTreeHelper("grandchild"); err != nil {
			return 2
		}
		return 0
	case "grandchild":
		if err := writeGateTreePID(os.Getenv(gateTreePIDFileEnv)); err != nil {
			return 3
		}
		time.Sleep(gateTreeHelperLife)
		return 0
	default:
		return 5
	}
}

// gateTreeHelperDelayDuration reads the delay of the command helper.
func gateTreeHelperDelayDuration() time.Duration {
	ms, err := strconv.Atoi(os.Getenv(gateTreeDelayEnv))
	if err != nil || ms < 0 {
		return gateTreeHelperDelay
	}
	return time.Duration(ms) * time.Millisecond
}

// gateTreeEnv returns base without the helper variables, then adds kv, so a
// nested helper does not inherit the role of its parent.
func gateTreeEnv(base []string, kv ...string) []string {
	out := make([]string, 0, len(base)+len(kv))
	for _, e := range base {
		if strings.HasPrefix(e, gateTreePrefix) {
			continue
		}
		out = append(out, e)
	}
	return append(out, kv...)
}

// gateTreeHelperCommand returns the command of a test: the test binary in the
// named role. Its output goes nowhere.
func gateTreeHelperCommand(mode, pidFile string) *exec.Cmd {
	cmd := exec.Command(os.Args[0])
	cmd.Env = gateTreeEnv(os.Environ(),
		gateTreeHelperEnv+"=1",
		gateTreeModeEnv+"="+mode,
		gateTreePIDFileEnv+"="+pidFile,
		gateTreeDelayEnv+"="+strconv.Itoa(int(gateTreeHelperDelay/time.Millisecond)),
	)
	return cmd
}

// startGateTreeHelper starts the test binary in another role and lets go of
// its handle. The helper ends on its own or with the job of its parent.
func startGateTreeHelper(mode string) error {
	cmd := exec.Command(os.Args[0])
	cmd.Env = gateTreeEnv(os.Environ(),
		gateTreeHelperEnv+"=1",
		gateTreeModeEnv+"="+mode,
		gateTreePIDFileEnv+"="+os.Getenv(gateTreePIDFileEnv),
		gateTreeDelayEnv+"="+os.Getenv(gateTreeDelayEnv),
	)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// writeGateTreePID writes the pid of this process to path through a rename, so
// a reader never sees a partial number.
func writeGateTreePID(path string) error {
	if path == "" {
		return errors.New("gate tree helper: no pid file")
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// readGateTreePID reads the pid in path.
func readGateTreePID(path string) (int, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || pid <= 0 {
		return 0, false
	}
	return pid, true
}

// gateTreeWatch holds a process handle opened while its process runs.
type gateTreeWatch struct {
	handle syscall.Handle
	pid    int
}

// openGateTreeWatch opens a handle to pid. It reports ok only when the process
// still runs, so the test watches a live helper.
func openGateTreeWatch(pid int) (gateTreeWatch, bool) {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE|syscall.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return gateTreeWatch{}, false
	}
	w := gateTreeWatch{handle: h, pid: pid}
	if !w.alive() {
		_ = syscall.CloseHandle(h)
		return gateTreeWatch{}, false
	}
	return w, true
}

// alive reports whether the process is still running.
func (w gateTreeWatch) alive() bool {
	event, err := syscall.WaitForSingleObject(w.handle, 0)
	return err == nil && event == syscall.WAIT_TIMEOUT
}

// waitEnded waits up to limit for the process to end.
func (w gateTreeWatch) waitEnded(limit time.Duration) bool {
	event, err := syscall.WaitForSingleObject(w.handle, uint32(limit/time.Millisecond))
	return err == nil && event == syscall.WAIT_OBJECT_0
}

// close ends the process if it still runs and closes the handle.
func (w *gateTreeWatch) close() {
	if w.handle == 0 {
		return
	}
	_ = syscall.TerminateProcess(w.handle, 1)
	_ = syscall.CloseHandle(w.handle)
	w.handle = 0
}

// gateTreeResult is the outcome of one runTreeCtx call.
type gateTreeResult struct {
	timedOut bool
	err      error
}

// runGateTreeAsync runs cmd through runTreeCtx and delivers its result on the
// returned channel.
func runGateTreeAsync(ctx context.Context, cmd *exec.Cmd, timeout time.Duration) <-chan gateTreeResult {
	done := make(chan gateTreeResult, 1)
	go func() {
		timedOut, err := runTreeCtx(ctx, cmd, timeout)
		done <- gateTreeResult{timedOut: timedOut, err: err}
	}()
	return done
}

// awaitGateTreePID polls pidFile until it names a pid, the run ends, or limit
// passes. ended reports that the channel was read, so res holds the outcome
// and the caller must not read done again.
func awaitGateTreePID(pidFile string, done <-chan gateTreeResult, limit time.Duration) (pid int, got bool, res gateTreeResult, ended bool) {
	deadline := time.NewTimer(limit)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		if p, ok := readGateTreePID(pidFile); ok {
			return p, true, gateTreeResult{}, false
		}
		select {
		case r := <-done:
			// The pid file may have appeared just before the run ended.
			if p, ok := readGateTreePID(pidFile); ok {
				return p, true, r, true
			}
			return 0, false, r, true
		case <-deadline.C:
			return 0, false, gateTreeResult{}, false
		case <-tick.C:
		}
	}
}

// TestGateTreeTimeoutEndsGrandchild: the command starts a child that starts a
// grandchild and ends. At the timeout the job ends the grandchild too. The
// timeout starts short and doubles when the machine was too slow to start the
// grandchild and open its handle before the timeout.
func TestGateTreeTimeoutEndsGrandchild(t *testing.T) {
	var watch gateTreeWatch
	t.Cleanup(func() { watch.close() })
	for attempt, timeout := 1, 2*time.Second; ; attempt, timeout = attempt+1, timeout*2 {
		pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
		cmd := gateTreeHelperCommand("command", pidFile)
		done := runGateTreeAsync(context.Background(), cmd, timeout)
		pid, got, res, ended := awaitGateTreePID(pidFile, done, timeout+5*time.Second)
		if got {
			var ok bool
			watch, ok = openGateTreeWatch(pid)
			got = ok
		}
		if got {
			if !ended {
				res = <-done
			}
			if !res.timedOut || res.err != nil {
				watch.close()
				t.Fatalf("runTreeCtx = timedOut %v, err %v; want a timeout with no error", res.timedOut, res.err)
			}
			if !watch.waitEnded(5 * time.Second) {
				watch.close()
				t.Fatalf("grandchild %d still runs 5 s after the timeout", pid)
			}
			watch.close()
			return
		}
		if !ended {
			res = <-done
		}
		if attempt == 3 {
			t.Fatalf("the grandchild did not start before the timeout of %s: timedOut %v, err %v", timeout, res.timedOut, res.err)
		}
	}
}

// TestGateTreeCancelEndsGrandchild: a canceled context ends the grandchild of
// the same tree and returns the context error.
func TestGateTreeCancelEndsGrandchild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "grandchild.pid")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd := gateTreeHelperCommand("command", pidFile)
	done := runGateTreeAsync(ctx, cmd, 30*time.Second)
	pid, got, res, ended := awaitGateTreePID(pidFile, done, 10*time.Second)
	if !got {
		cancel()
		if !ended {
			res = <-done
		}
		t.Fatalf("the grandchild did not start: timedOut %v, err %v", res.timedOut, res.err)
	}
	watch, ok := openGateTreeWatch(pid)
	if !ok {
		cancel()
		if !ended {
			res = <-done
		}
		t.Fatalf("grandchild %d ended before the cancel: timedOut %v, err %v", pid, res.timedOut, res.err)
	}
	t.Cleanup(func() { watch.close() })
	cancel()
	if !ended {
		res = <-done
	}
	if res.timedOut {
		t.Errorf("timedOut = true, want false")
	}
	if !errors.Is(res.err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", res.err)
	}
	if !watch.waitEnded(5 * time.Second) {
		t.Errorf("grandchild %d still runs 5 s after the cancel", pid)
	}
}

// TestGateTreeOwnExitLeavesChild: a command that starts a child and ends with
// its own code before the timeout leaves the child running, and runTreeCtx
// returns that code with timedOut false.
func TestGateTreeOwnExitLeavesChild(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	cmd := gateTreeHelperCommand("exit", pidFile)
	done := runGateTreeAsync(context.Background(), cmd, 10*time.Second)
	pid, got, res, ended := awaitGateTreePID(pidFile, done, 10*time.Second)
	if !got {
		if !ended {
			res = <-done
		}
		t.Fatalf("the child did not start: timedOut %v, err %v", res.timedOut, res.err)
	}
	watch, ok := openGateTreeWatch(pid)
	if !ok {
		if !ended {
			res = <-done
		}
		t.Fatalf("child %d ended before the command's own exit: timedOut %v, err %v", pid, res.timedOut, res.err)
	}
	t.Cleanup(func() { watch.close() })
	if !ended {
		res = <-done
	}
	if res.timedOut {
		t.Errorf("timedOut = true, want false")
	}
	var exitErr *exec.ExitError
	if !errors.As(res.err, &exitErr) {
		t.Fatalf("err = %v, want an *exec.ExitError", res.err)
	}
	if code := exitErr.ExitCode(); code != gateTreeHelperExitCode {
		t.Errorf("exit code = %d, want %d", code, gateTreeHelperExitCode)
	}
	// A job with kill-on-close would end the child when release closes the job
	// handle; give that a moment before checking that the child still runs.
	time.Sleep(500 * time.Millisecond)
	if !watch.alive() {
		t.Errorf("child %d ended with the command, want it still running", pid)
	}
}
