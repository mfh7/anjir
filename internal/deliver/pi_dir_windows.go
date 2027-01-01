//go:build windows

package deliver

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// checkPiDir applies the Windows folder contract: the folder is absolute, a
// real directory, not a link or junction, and strictly below the user's home
// folder. Every part between home and the folder is checked with Lstat as
// well; the home folder's own path is not examined. There is no owner or mode
// to read here: a folder under home is private by its inherited rights.
func checkPiDir(dir string) error {
	home, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("the Pi socket directory %q: the home folder: %w", dir, err)
	}
	parts, err := piWindowsDirParts(dir, home)
	if err != nil {
		return err
	}
	facts := make([]piPathFacts, len(parts))
	for i, part := range parts {
		st, lerr := os.Lstat(part)
		if lerr != nil {
			facts[i] = piPathFacts{Err: lerr}
			continue
		}
		facts[i] = piPathFacts{IsDir: st.IsDir(), Mode: st.Mode()}
	}
	return piWindowsDirRule(parts, facts)
}

// checkPiEndpoint checks the Windows address file at path: a regular file, not
// a link or reparse point, holding the exact 52-byte pipe line. A missing file
// keeps fs.ErrNotExist so the receiver cure is offered; an empty or foreign
// file is refused without that cure.
func checkPiEndpoint(path string) error {
	if _, err := readPiPipeAddress(path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("the Pi endpoint %q is not there: %w", path, err)
		}
		return fmt.Errorf("the Pi endpoint %q: %w", path, err)
	}
	return nil
}

// checkPrivateDir and checkPrivateSocket keep refusing on Windows: Claude
// delivery needs a unix socket, which this platform has not.
func checkPrivateDir(string, string) error    { return errNoPiSockets }
func checkPrivateSocket(string, string) error { return errNoPiSockets }
