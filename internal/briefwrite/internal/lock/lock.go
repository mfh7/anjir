// Package lock owns the collision lock of one brief-writing call: the lock file
// next to the output, taken before any task row exists, so a second call on one
// output refuses instead of writing beside the first. It imports the standard
// library only.
//
// A lock file holds one line: the owner's pid, a space, the task id and a
// newline. A call takes the lock by writing that line to a temp file in the
// lock's folder and linking it into place, so the lock never exists with half a
// line in it. A lock with no live owner is refused and left as it is.
package lock

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"unicode"
)

// suffix names the lock file of an output: the output path plus this suffix.
const suffix = ".brief-write.lock"

// maxOwnerBytes bounds the read of a lock file. A file longer than this holds
// no owner this package can parse, so a stale or corrupt file cannot cost a
// call an unbounded read.
const maxOwnerBytes = 256

// Lock is one held lock file. Release removes it while this call still owns it,
// and SetTask writes the lock line again while it does; after that the handle is
// spent and can never touch a lock a later call holds.
type Lock struct {
	out      string
	path     string
	pid      int
	task     string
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
	pid := os.Getpid()

	tmpName, err := writeTemp(path, fmt.Sprintf("%d \n", pid))
	if err != nil {
		return nil, err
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

// checkOwned confirms that the lock file this handle names is this call's: not
// released, readable, and holding this call's pid and task. The task is compared
// always; before SetTask it is empty, which is what Take wrote. It changes
// nothing.
func (l *Lock) checkOwned() error {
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
	if held.pid != l.pid || held.task != l.task {
		return fmt.Errorf("brief write: lock %s is held by pid %d, not by this call (pid %d)", l.path, held.pid, l.pid)
	}
	return nil
}

// Release removes the lock file this call holds. It confirms the owner first, so
// a handle whose lock another call took can never remove that call's lock. A
// Release that fails marks nothing.
func (l *Lock) Release() error {
	if err := l.checkOwned(); err != nil {
		return err
	}
	if err := os.Remove(l.path); err != nil {
		return lockErr(l.path, err)
	}
	l.released = true
	return nil
}

// SetTask records id as the task of the lock this call holds, by writing the
// lock line again and renaming it over the lock, so a reader never sees half a
// line. A released handle, a lock this call does not hold, and an id the lock
// line cannot hold each refuse and change nothing.
func (l *Lock) SetTask(id string) error {
	if err := checkTaskID(l.path, l.pid, id); err != nil {
		return err
	}
	if err := l.checkOwned(); err != nil {
		return err
	}
	tmpName, err := writeTemp(l.path, fmt.Sprintf("%d %s\n", l.pid, id))
	if err != nil {
		return err
	}
	if err := os.Rename(tmpName, l.path); err != nil {
		os.Remove(tmpName)
		return lockErr(l.path, err)
	}
	l.task = id
	return nil
}

// checkTaskID refuses an id the lock line cannot hold: an empty one, one with
// whitespace in it, or one that makes the line longer than maxOwnerBytes. Each
// would write a lock this package reads as no owner, so this call's own Release
// would refuse to release the lock it just wrote. An id that passes always parses
// back, since a line of exactly maxOwnerBytes bytes is within the bound.
func checkTaskID(path string, pid int, id string) error {
	line := fmt.Sprintf("%d %s\n", pid, id)
	if id == "" || strings.ContainsFunc(id, unicode.IsSpace) || len(line) > maxOwnerBytes {
		return fmt.Errorf("brief write: task id %q cannot go in lock %s", id, path)
	}
	return nil
}

// writeTemp writes body to a new temp file ".<lock name>.*.tmp" in the raw folder
// of the lock path, and returns the temp's name. It leaves no temp file when it
// fails, and every error names the lock path, as the caller's text expects.
func writeTemp(path, body string) (string, error) {
	dir, base := splitRaw(path)
	tmp, err := os.CreateTemp(dir, "."+base+".*.tmp")
	if err != nil {
		return "", lockErr(path, err)
	}
	tmpName := tmp.Name()
	_, writeErr := io.WriteString(tmp, body)
	if closeErr := tmp.Close(); writeErr == nil {
		writeErr = closeErr
	}
	if writeErr != nil {
		os.Remove(tmpName)
		return "", lockErr(path, writeErr)
	}
	return tmpName, nil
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
