//go:build windows

package proc

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"syscall"
	"time"
	"unsafe"
)

const (
	processQueryLimitedInformation = 0x1000
	th32csSnapProcess              = syscall.TH32CS_SNAPPROCESS
)

// List lists the processes of the machine on Windows. It does not call run: it
// reads a Toolhelp snapshot for pids, parents and program names, opens each
// process with PROCESS_QUERY_LIMITED_INFORMATION for its CPU time and start
// time, and asks NtQueryInformationProcess class 60 for its command line.
// Command falls back to the program name when the command line cannot be read.
// A process that ends before its own read stays in the list with what the
// snapshot gave. List takes the system time just before the snapshot and leaves
// out a process created after it, whose pid may have been reused.
func List(ctx context.Context, run func(ctx context.Context, name string, args ...string) (string, error)) ([]Proc, error) {
	snapshot := time.Now()
	snap, err := syscall.CreateToolhelp32Snapshot(th32csSnapProcess, 0)
	if err != nil {
		return nil, fmt.Errorf("process snapshot: %w", err)
	}
	defer syscall.CloseHandle(snap)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	if err := syscall.Process32First(snap, &entry); err != nil {
		return nil, fmt.Errorf("process snapshot: %w", err)
	}
	var procs []Proc
	created := make(map[int]time.Time)
	for {
		if entry.ProcessID != 0 {
			exe := syscall.UTF16ToString(entry.ExeFile[:])
			if exe == "" {
				exe = fmt.Sprintf("pid %d", entry.ProcessID)
			}
			cpu, elapsed, cmd, createdAt := readProcess(entry.ProcessID, exe)
			pid := int(entry.ProcessID)
			procs = append(procs, Proc{
				PID:     pid,
				PPID:    int(entry.ParentProcessID),
				CPU:     cpu,
				Elapsed: elapsed,
				Command: cmd,
			})
			if !createdAt.IsZero() {
				created[pid] = createdAt
			}
		}
		if err := syscall.Process32Next(snap, &entry); err != nil {
			if errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
				break
			}
			return nil, fmt.Errorf("process snapshot: %w", err)
		}
	}
	procs = slices.DeleteFunc(procs, func(p Proc) bool {
		if createdAfterSnapshot(created[p.PID], snapshot) {
			delete(created, p.PID)
			return true
		}
		return false
	})
	return fixParents(procs, created), nil
}

// readProcess reads what can be read of one process. When it cannot be opened,
// CPU and Elapsed are 0, Command is the snapshot's program name, and the
// creation time is zero, which means unknown.
func readProcess(pid uint32, exe string) (cpu, elapsed time.Duration, cmd string, createdAt time.Time) {
	cmd = exe
	h, err := syscall.OpenProcess(processQueryLimitedInformation, false, pid)
	if err != nil {
		return 0, 0, cmd, time.Time{}
	}
	defer syscall.CloseHandle(h)
	if line, ok := processCommandLine(h); ok && line != "" {
		cmd = line
	}
	var creation, exit, kernel, user syscall.Filetime
	if err := syscall.GetProcessTimes(h, &creation, &exit, &kernel, &user); err != nil {
		return 0, 0, cmd, time.Time{}
	}
	cpu = filetimeDuration(kernel) + filetimeDuration(user)
	createdAt = filetimeTime(creation)
	elapsed = creationElapsed(createdAt, time.Now())
	return cpu, elapsed, cmd, createdAt
}

// filetimeTicks returns the 100ns ticks of a FILETIME.
func filetimeTicks(ft syscall.Filetime) uint64 {
	return uint64(ft.HighDateTime)<<32 | uint64(ft.LowDateTime)
}

// filetimeDuration converts a FILETIME length to a duration.
func filetimeDuration(ft syscall.Filetime) time.Duration {
	return time.Duration(filetimeTicks(ft)) * 100
}

// filetimeTime converts a FILETIME instant to a time.
func filetimeTime(ft syscall.Filetime) time.Time {
	return creationTime(filetimeTicks(ft))
}
