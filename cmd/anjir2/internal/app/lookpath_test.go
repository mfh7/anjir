package app

import "os/exec"

// init makes the package's tests find no harness for a seat's lanes entry
// unless a test sets Opts.LookPath, so no test depends on the harnesses the
// machine has installed.
func init() {
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
}
