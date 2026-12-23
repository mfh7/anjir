package proc

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// deletedMarker is what Linux adds to the /proc link text of an unlinked folder.
const deletedMarker = " (deleted)"

// Cwds reads each pid's working folder, read-only: /proc links on Linux, one
// lsof call through run on macOS, an empty map elsewhere. A missing entry is
// an unknown folder.
func Cwds(ctx context.Context, run func(ctx context.Context, name string, args ...string) (string, error), pids []int) (map[int]string, error) {
	switch runtime.GOOS {
	case "linux":
		out := make(map[int]string, len(pids))
		for _, pid := range pids {
			if path, err := procCwd(filepath.Join("/proc", strconv.Itoa(pid), "cwd")); err == nil {
				out[pid] = path
			}
		}
		return out, nil
	case "darwin":
		return lsofCwds(ctx, run, pids)
	}
	return map[int]string{}, nil
}

// folderName returns the name of one held folder without the kernel's
// " (deleted)" marker. read gives the link text, unlinked says the link count is
// zero, and getcwd asks the kernel from inside the folder: its name, or gone. The
// link count reaches zero before the marker is there, and a folder may really be
// named "x (deleted)", so only gone, which comes with the marker, lets the text
// read after it lose one marker.
func folderName(read func() (string, error), unlinked func() bool, getcwd func() (name string, gone bool, err error)) (string, error) {
	path, err := read()
	if err != nil || !strings.HasSuffix(path, deletedMarker) || !unlinked() {
		return path, err
	}
	name, gone, err := getcwd()
	if err != nil || !gone {
		return name, err
	}
	path, err = read()
	return strings.TrimSuffix(path, deletedMarker), err
}

// lsofCwds reads working folders with one lsof call through run. It prints
// p<pid>, f<fd> and n<path> lines and exits 1 when a pid is gone while printing
// the others; only exit 1 with entries is used, and any other failure is an
// error. A name holding a backslash is escaped and gets no entry.
func lsofCwds(ctx context.Context, run func(ctx context.Context, name string, args ...string) (string, error), pids []int) (map[int]string, error) {
	if len(pids) == 0 {
		return map[int]string{}, nil
	}
	args := make([]string, len(pids))
	for i, pid := range pids {
		args[i] = strconv.Itoa(pid)
	}
	out, err := run(ctx, "lsof", "-w", "-n", "-P", "-a", "-d", "cwd", "-p", strings.Join(args, ","), "-Fpn")
	cwds := parseLsof(out)
	if err != nil {
		var exit interface{ ExitCode() int }
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(cwds) == 0 {
			return nil, fmt.Errorf("lsof: %w", err)
		}
	}
	return cwds, nil
}

// parseLsof reads the -Fpn output; an escaped name with a backslash is dropped
// with its pid.
func parseLsof(out string) map[int]string {
	cwds := map[int]string{}
	pid := 0
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n"):
			if path := line[1:]; pid != 0 && path != "" && !strings.Contains(path, `\`) {
				cwds[pid] = path
			}
		}
	}
	return cwds
}
