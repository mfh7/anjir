//go:build windows

package app

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// detachConsoleHelperEnv carries the path of the pid file. The helper role
// starts only when it is set; in a normal test run it is empty and init
// returns at once.
const detachConsoleHelperEnv = "ANJIR2_DETACH_CONSOLE_PIDS"

var procGetConsoleProcessList = modKernel32.NewProc("GetConsoleProcessList")

func init() {
	path := os.Getenv(detachConsoleHelperEnv)
	if path == "" {
		return
	}
	os.Exit(detachConsoleHelper(path))
}

// detachConsoleHelper writes the pids of the processes on this process's
// console to path and returns its exit code.
func detachConsoleHelper(path string) int {
	const max = 64
	var pids [max]uint32
	n, _, _ := procGetConsoleProcessList.Call(uintptr(unsafe.Pointer(&pids[0])), max)
	if n == 0 || n > max {
		return 2
	}
	var b strings.Builder
	for _, pid := range pids[:n] {
		b.WriteString(strconv.FormatUint(uint64(pid), 10))
		b.WriteByte('\n')
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(b.String()), 0o600); err != nil {
		return 3
	}
	if err := os.Rename(tmp, path); err != nil {
		return 4
	}
	return 0
}

// readDetachConsolePIDs reads the pids the helper wrote.
func readDetachConsolePIDs(t *testing.T, path string) []int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read helper pids: %v", err)
	}
	var pids []int
	for _, field := range strings.Fields(string(data)) {
		pid, err := strconv.Atoi(field)
		if err != nil {
			t.Fatalf("helper pid %q: %v", field, err)
		}
		pids = append(pids, pid)
	}
	return pids
}

// TestDetachedAttrCarriesWindowsFlags: the child gets a hidden console of its
// own and its own process group, and both flags reach the command startCommand
// builds.
func TestDetachedAttrCarriesWindowsFlags(t *testing.T) {
	want := uint32(createNoWindow | syscall.CREATE_NEW_PROCESS_GROUP)
	attr := detachedAttr()
	if attr == nil || attr.CreationFlags != want {
		t.Fatalf("detachedAttr() = %+v, want CreationFlags 0x%x", attr, want)
	}
	cmd, log, err := startCommand(StartSpec{
		Argv: []string{"/x/anjir2", "watchdog"},
		Dir:  t.TempDir(),
		Log:  filepath.Join(t.TempDir(), "watchdog.log"),
	})
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}
	defer log.Close()
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags != want {
		t.Errorf("command SysProcAttr = %+v, want CreationFlags 0x%x", cmd.SysProcAttr, want)
	}
}

// TestDetachedChildHasOwnConsole: a child started with detachedAttr sits on a
// console that holds the child and not the test. The test binary runs as the
// helper and writes the pids of its console.
func TestDetachedChildHasOwnConsole(t *testing.T) {
	dir := t.TempDir()
	pidFile := filepath.Join(dir, "console.pids")
	cmd, log, err := startCommand(StartSpec{
		Argv: []string{os.Args[0]},
		Dir:  dir,
		Env:  append(os.Environ(), detachConsoleHelperEnv+"="+pidFile),
		Log:  filepath.Join(dir, "helper.log"),
	})
	if err != nil {
		t.Fatalf("startCommand: %v", err)
	}
	defer log.Close()
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	helperPID := cmd.Process.Pid
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	limit := time.NewTimer(10 * time.Second)
	defer limit.Stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("helper exited: %v", err)
		}
	case <-limit.C:
		_ = cmd.Process.Kill()
		t.Fatalf("helper %d did not leave within 10 s", helperPID)
	}
	pids := readDetachConsolePIDs(t, pidFile)
	if !slices.Contains(pids, helperPID) {
		t.Errorf("console pids %v do not hold the helper %d", pids, helperPID)
	}
	if slices.Contains(pids, os.Getpid()) {
		t.Errorf("console pids %v hold the test process %d, want a separate console", pids, os.Getpid())
	}
}
