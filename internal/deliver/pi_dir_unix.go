//go:build unix

package deliver

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// checkPiDir refuses a socket directory the receiver would not listen in: it
// must be absolute, a real directory (not a symlink), owned by this user and
// closed to every other user. The receiver's checkDir is the same list.
func checkPiDir(dir string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("the socket directory %q is not absolute", dir)
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("the socket directory %q: %w", dir, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("the socket directory %q is a symlink", dir)
	}
	if !st.IsDir() {
		return fmt.Errorf("the socket directory %q is not a directory", dir)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("the socket directory %q is not owner-only", dir)
	}
	if uid, ok := fileUID(st); !ok || uid != uint32(os.Getuid()) {
		return fmt.Errorf("the socket directory %q is not owned by this user", dir)
	}
	return nil
}

// checkPiEndpoint refuses an endpoint that is not the private socket the
// receiver leaves: a symlink, a plain file, a socket another user owns, or one
// another user may connect to. The receiver creates the socket and chmods it
// 0600, so anything else is foreign.
func checkPiEndpoint(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("the Pi endpoint %q is not there: %w", path, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("the Pi endpoint %q is a symlink", path)
	}
	if st.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("the Pi endpoint %q is not a socket", path)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("the Pi endpoint %q is not owner-only", path)
	}
	if uid, ok := fileUID(st); !ok || uid != uint32(os.Getuid()) {
		return fmt.Errorf("the Pi endpoint %q is not owned by this user", path)
	}
	return nil
}

// fileUID is the owner of a file, when the platform reports one.
func fileUID(st os.FileInfo) (uint32, bool) {
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, false
	}
	return sys.Uid, true
}
