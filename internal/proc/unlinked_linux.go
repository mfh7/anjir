package proc

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// oPath is O_PATH, which package syscall does not name: the open holds the
// folder and needs no permission on it.
const oPath = 0x200000

// procCwd returns the name of the folder link leads to. It holds the folder
// open, so every answer is about one folder even when the process moves on or
// the folder is removed between the reads.
func procCwd(link string) (string, error) {
	dir, err := os.OpenFile(link, oPath|syscall.O_DIRECTORY, 0)
	if err != nil {
		return "", err
	}
	defer dir.Close()
	held := fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), dir.Fd())
	return folderName(
		func() (string, error) { return os.Readlink(held) },
		func() bool {
			info, err := dir.Stat()
			if err != nil {
				return false
			}
			st, ok := info.Sys().(*syscall.Stat_t)
			return ok && st.Nlink == 0
		},
		func() (string, bool, error) { return pwdIn(held) },
	)
}

// pwdIn runs pwd in the folder held leads to, which needs no permission on its
// parents. pwd exits 1 when the folder has no name left; any other failure, such
// as a folder that cannot be entered, is an error.
func pwdIn(held string) (name string, gone bool, err error) {
	cmd := exec.Command("pwd", "-P")
	cmd.Dir = held
	out, err := cmd.Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", true, nil
	}
	return strings.TrimSuffix(string(out), "\n"), false, err
}
