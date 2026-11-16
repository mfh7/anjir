// Package exewatch tells whether the running executable's file changed, and
// replaces the process with the new file.
package exewatch

import (
	"errors"
	"io/fs"
	"os"
)

// ErrNoReexec is returned by Reexec where a process cannot be replaced in place.
var ErrNoReexec = errors.New("exewatch: cannot re-exec on this platform")

// Watch reports when the file at path changed since New.
type Watch struct {
	path string
	stat func(string) (fs.FileInfo, error)
	// first is the FileInfo at New; nil when the first stat failed.
	first fs.FileInfo
	// pending is the changed FileInfo seen on the last call, nil when none.
	pending fs.FileInfo
}

// New records the first FileInfo of path. A nil stat means os.Stat. A failed
// first stat gives a Watch that never reports a change.
func New(path string, stat func(string) (fs.FileInfo, error)) *Watch {
	if stat == nil {
		stat = os.Stat
	}
	w := &Watch{path: path, stat: stat}
	if fi, err := stat(path); err == nil {
		w.first = fi
	}
	return w
}

// Updated reports whether the file changed and the same changed FileInfo was
// seen on two consecutive calls. A stat error is no change.
func (w *Watch) Updated() bool {
	if w.first == nil {
		return false
	}
	fi, err := w.stat(w.path)
	if err != nil {
		w.pending = nil
		return false
	}
	if !changed(w.first, fi) {
		w.pending = nil
		return false
	}
	if w.pending != nil && same(w.pending, fi) {
		return true
	}
	w.pending = fi
	return false
}

// changed reports whether b differs from a in identity, modification time or size.
func changed(a, b fs.FileInfo) bool {
	return !os.SameFile(a, b) || !a.ModTime().Equal(b.ModTime()) || a.Size() != b.Size()
}

// same reports whether a and b are the same file with the same time and size.
func same(a, b fs.FileInfo) bool {
	return os.SameFile(a, b) && a.ModTime().Equal(b.ModTime()) && a.Size() == b.Size()
}

// Reexec replaces the process with path, argv and env through exec. It returns
// only when exec fails.
func Reexec(path string, argv, env []string, exec func(string, []string, []string) error) error {
	return exec(path, argv, env)
}
