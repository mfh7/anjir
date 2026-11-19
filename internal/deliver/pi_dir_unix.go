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
	return checkPrivateDir(dir, "the socket directory")
}

// checkPrivateDir is checkPiDir with the name of the directory in its reasons,
// so a Claude socket directory reads as itself.
func checkPrivateDir(dir, label string) error {
	if !filepath.IsAbs(dir) {
		return fmt.Errorf("%s %q is not absolute", label, dir)
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("%s %q: %w", label, dir, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s %q is a symlink", label, dir)
	}
	if !st.IsDir() {
		return fmt.Errorf("%s %q is not a directory", label, dir)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s %q is not owner-only", label, dir)
	}
	if uid, ok := fileUID(st); !ok || uid != uint32(os.Getuid()) {
		return fmt.Errorf("%s %q is not owned by this user", label, dir)
	}
	return nil
}

// checkPiEndpoint refuses an endpoint that is not the private socket the
// receiver leaves: a symlink, a plain file, a socket another user owns, or one
// another user may connect to. The receiver creates the socket and chmods it
// 0600, so anything else is foreign.
func checkPiEndpoint(path string) error {
	return checkPrivateSocket(path, "the Pi endpoint")
}

// checkPrivateSocket is checkPiEndpoint with the name of the socket in its
// reasons, so a Claude socket reads as itself.
func checkPrivateSocket(path, label string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return fmt.Errorf("%s %q is not there: %w", label, path, err)
	}
	if st.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s %q is a symlink", label, path)
	}
	if st.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s %q is not a socket", label, path)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s %q is not owner-only", label, path)
	}
	if uid, ok := fileUID(st); !ok || uid != uint32(os.Getuid()) {
		return fmt.Errorf("%s %q is not owned by this user", label, path)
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
