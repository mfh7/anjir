// Package lock owns the collision lock of one brief-writing call: the lock file
// next to the output, taken before any task row exists, so a second call on one
// output refuses instead of writing beside the first. It imports the standard
// library only.
//
// A lock file holds one line: the owner's pid, a space, the task id and a
// newline. A call takes the lock by writing that line to a temp file in the
// lock's folder and linking it into place, so the lock never exists with half a
// line in it. A call with no live owner is refused and left as it is.
package lock

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
)

// suffix names the lock file of an output: the output path plus this suffix.
const suffix = ".brief-write.lock"

// maxOwnerBytes bounds the read of a lock file. A file longer than this holds
// no owner this package can parse, so a stale or corrupt file cannot cost a
// call an unbounded read.
const maxOwnerBytes = 256

// Lock is one held lock file. Release removes it while this call still owns
// it; after that the handle is spent and can never remove a lock a later call
// holds.
type Lock struct {
	out      string
	path     string
	pid      int
	released bool
}

// owner is what a lock file parses to. A zero owner is unparseable: the file
// is empty, longer than maxOwnerBytes, not one pid-and-task record, or not a
// regular file.
type owner struct {
	pid  int
	task string
	ok   bool
}

// Take takes the lock of out and returns it held by this call, or refuses. The
// lock path is out as the caller gave it plus suffix, never cleaned: the same
// spelling the caller's output move will use, so the lock sits beside the file
// that move writes.
//
// A lock that already exists is read. A live owner refuses with the busy text;
// anything else refuses because no live owner can be proven, and the lock is
// left exactly as it was. Neither case takes a lock over: the user removes a
// lock this package cannot justify holding.
func Take(out string) (*Lock, error) {
	path := out + suffix
	dir, base := splitRaw(path)
	pid := os.Getpid()

	tmp, err := os.CreateTemp(dir, "."+base+".*.tmp")
	if err != nil {
		return nil, lockErr(path, err)
	}
	tmpName := tmp.Name()
	_, writeErr := fmt.Fprintf(tmp, "%d \n", pid)
	if closeErr := tmp.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		os.Remove(tmpName)
		return nil, lockErr(path, writeErr)
	}

	linkErr := os.Link(tmpName, path)
	removeErr := os.Remove(tmpName)
	if linkErr == nil {
		if removeErr != nil {
			// The lock is taken and the temp cannot go: drop the lock rather
			// than leave two names of one file behind.
			os.Remove(path)
			return nil, lockErr(path, removeErr)
		}
		return &Lock{out: out, path: path, pid: pid}, nil
	}
	if removeErr != nil {
		return nil, lockErr(path, removeErr)
	}
	if !errors.Is(linkErr, fs.ErrExist) {
		return nil, lockErr(path, linkErr)
	}

	held, err := readOwner(path)
	if err != nil {
		return nil, err
	}
	if held.ok && processAlive(held.pid) {
		return nil, fmt.Errorf("brief write: another call is writing %s (lock %s held by pid %d)", out, path, held.pid)
	}
	return nil, fmt.Errorf("brief write: lock %s has no live owner; remove it if no brief write is running", path)
}

// Release removes the lock file this call holds. It reads the file first and
// confirms the owner is this call's pid, so a handle whose lock another call
// took can never remove that call's lock. A Release that fails marks nothing.
func (l *Lock) Release() error {
	if l.released {
		return fmt.Errorf("brief write: lock %s was already released by this call", l.path)
	}
	held, err := readOwner(l.path)
	if err != nil {
		return err
	}
	if !held.ok {
		return fmt.Errorf("brief write: lock %s has no readable owner, not this call (pid %d)", l.path, l.pid)
	}
	if held.pid != l.pid {
		return fmt.Errorf("brief write: lock %s is held by pid %d, not by this call (pid %d)", l.path, held.pid, l.pid)
	}
	if err := os.Remove(l.path); err != nil {
		return lockErr(l.path, err)
	}
	l.released = true
	return nil
}

// readOwner reads the owner of the lock at path. A non-regular file at the path
// is an unparseable owner, not a read error: a dangling symlink or a folder is
// a lock nobody can own.
func readOwner(path string) (owner, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	if !info.Mode().IsRegular() {
		return owner{}, nil
	}
	file, err := os.Open(path)
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, maxOwnerBytes+1))
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	return parseOwner(body), nil
}

// parseOwner parses a lock file's body: "<pid> <task>\n", one record on one
// line. Anything else has no readable owner.
func parseOwner(body []byte) owner {
	if len(body) > maxOwnerBytes || len(body) == 0 || body[len(body)-1] != '\n' {
		return owner{}
	}
	line := string(body[:len(body)-1])
	// A trailing newline alone does not prove one record: more than one record
	// must not be reduced to the first.
	if strings.Contains(line, "\n") {
		return owner{}
	}
	fields := strings.Split(line, " ")
	if len(fields) != 2 {
		return owner{}
	}
	pid, err := strconv.Atoi(fields[0])
	if err != nil || pid <= 0 {
		return owner{}
	}
	return owner{pid: pid, task: fields[1], ok: true}
}

// splitRaw cuts path at its last separator, which is os.PathSeparator and also
// '/' on windows, and returns the prefix up to and including it ('.' when there
// is none) and the suffix after it. It never cleans the path: filepath.Dir
// turns "link/.." into a folder the kernel does not use, and the temp file must
// land in the folder the lock itself lands in.
func splitRaw(path string) (dir, base string) {
	i := strings.LastIndexFunc(path, func(r rune) bool {
		return r == rune(os.PathSeparator) || r == '/'
	})
	if i < 0 {
		return ".", path
	}
	return path[:i+1], path[i+1:]
}

// lockErr is the one text of a failed filesystem call on the lock: what failed,
// on which lock path.
func lockErr(path string, err error) error {
	return fmt.Errorf("brief write: lock %s: %v", path, err)
}
