//go:build windows

package stopreq

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	stopreqHelperEnv     = "ANJIR2_STOPREQ_TEST_HELPER"
	stopreqHelperModeEnv = "ANJIR2_STOPREQ_TEST_MODE"
	stopreqHelperReady   = "stopreq helper ready"
)

func init() {
	if os.Getenv(stopreqHelperEnv) == "" {
		return
	}
	if os.Getenv(stopreqHelperModeEnv) != "sleep" {
		os.Exit(2)
	}
	fmt.Fprintln(os.Stdout, stopreqHelperReady)
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

// startSleepHelper starts the test binary as a helper that never calls Listen
// and reports its pid once it is ready.
func startSleepHelper(t *testing.T) (cmd *exec.Cmd, pid int) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cmd = exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), stopreqHelperEnv+"=1", stopreqHelperModeEnv+"=sleep")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	reader := bufio.NewReader(stdout)
	line, err := reader.ReadString('\n')
	if err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("helper ready line: %v", err)
	}
	if strings.TrimSpace(line) != stopreqHelperReady {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("helper first line = %q, want %q", line, stopreqHelperReady)
	}
	return cmd, cmd.Process.Pid
}

func stopHelper(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("kill helper: %v", err)
	}
	_ = cmd.Wait()
}

func windowsProcessAlive(pid int) bool {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer syscall.CloseHandle(h)
	event, err := syscall.WaitForSingleObject(h, 0)
	return err == nil && event == syscall.WAIT_TIMEOUT
}

// TestSendWithoutAnEventIsAnError: a process that never listens has no stop
// event, so Send errors and the process stays alive.
func TestSendWithoutAnEventIsAnError(t *testing.T) {
	cmd, pid := startSleepHelper(t)
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	err := Send(pid, syscall.SIGTERM)
	if err == nil {
		t.Fatal("Send to a process without a stop event returned nil, want an error")
	}
	if !strings.Contains(err.Error(), "stop request could not be delivered to pid") || !strings.Contains(err.Error(), "no stop event") {
		t.Errorf("Send error = %v, want the undelivered stop request error", err)
	}
	if !windowsProcessAlive(pid) {
		t.Fatalf("helper pid %d ended after a failed Send", pid)
	}
	stopHelper(t, cmd)
}

// TestSecondListenIsRefused: the second Listen of this process errors with the
// existing event, leaves it alone and the first listener still receives a stop
// request.
func TestSecondListenIsRefused(t *testing.T) {
	requested, closeFn, err := Listen()
	if err != nil {
		t.Fatalf("first Listen: %v", err)
	}
	defer closeFn()

	requested2, closeFn2, err := Listen()
	if err == nil {
		if closeFn2 != nil {
			closeFn2()
		}
		t.Fatal("second Listen succeeded, want an error")
	}
	if !errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		t.Errorf("second Listen error = %v, want ERROR_ALREADY_EXISTS", err)
	}
	if requested2 != nil {
		t.Errorf("second Listen requested = %v, want nil", requested2)
	}
	if err := Send(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatalf("Send after refused second Listen: %v", err)
	}
	select {
	case <-requested:
	case <-time.After(5 * time.Second):
		t.Fatal("the first listener did not receive the stop request")
	}
}

// TestCloseRemovesTheEvent: close ends the waiter and closes the event handle,
// so a later Send finds no stop event. close is safe to call twice and is not
// a stop request itself.
func TestCloseRemovesTheEvent(t *testing.T) {
	requested, closeFn, err := Listen()
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	closeFn()
	closeFn()
	select {
	case <-requested:
		t.Error("close closed requested, want wake without a stop request")
	default:
	}
	if err := Send(os.Getpid(), syscall.SIGTERM); err == nil {
		t.Fatal("Send after close succeeded, want an error")
	}
}
