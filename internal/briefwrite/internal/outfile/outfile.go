// Package outfile puts an accepted brief at the output path the caller named.
// The bytes go to a temporary file in the output's own folder and one rename
// puts them at the output, so a reader sees the old file or the new one and
// never part of one. It imports the standard library only.
package outfile

import (
	"fmt"
	"os"
	"strings"
)

// Move writes draft at out, replacing whatever was there. The bytes go to a
// temporary file in out's own folder and one rename puts it at out, so a
// reader sees the old file or the new one and never part of one, and a failed
// Move leaves out exactly as it was.
//
// out gets mode 0o644, also when it replaces a file that had another mode: an
// in-place fix does not keep the old mode. The temporary file is removed on
// every failure path, and the error of that removal is dropped in favour of the
// step that failed.
//
// The replacement is atomic on unix only: on windows os.Rename is not atomic,
// so a reader may see no file or an error during the rename.
func Move(draft []byte, out string) error {
	dir, base := splitRaw(out)
	f, err := os.CreateTemp(dir, "."+base+".brief-write-*.tmp")
	if err != nil {
		return moveErr(out, err)
	}
	tmp := f.Name()
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		os.Remove(tmp)
		return moveErr(out, err)
	}
	if _, err := f.Write(draft); err != nil {
		f.Close()
		os.Remove(tmp)
		return moveErr(out, err)
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return moveErr(out, err)
	}
	if err := os.Rename(tmp, out); err != nil {
		os.Remove(tmp)
		return moveErr(out, err)
	}
	return nil
}

// splitRaw cuts path at its last separator, which is os.PathSeparator and also
// '/' on windows, and returns the prefix up to and including it ('.' when there
// is none) and the suffix after it. It never cleans the path: filepath.Dir
// turns "link/../b.md" into ".", a folder the kernel does not use for that
// name, and a bare name needs "." because an empty folder makes os.CreateTemp
// use os.TempDir, another folder and possibly another filesystem.
func splitRaw(path string) (dir, base string) {
	i := strings.LastIndexFunc(path, func(r rune) bool {
		return r == rune(os.PathSeparator) || r == '/'
	})
	if i < 0 {
		return ".", path
	}
	return path[:i+1], path[i+1:]
}

// moveErr is the one text of a failed Move: the out path as the caller gave it,
// and the error of the step that failed, which names the temp file, or both
// paths of the rename.
func moveErr(out string, err error) error {
	return fmt.Errorf("brief write: move the brief to %s: %v", out, err)
}
