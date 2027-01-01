// Package lock owns the collision lock of one brief-writing call: the lock file
// next to the output, taken before any task row exists, so a second call on one
// output refuses instead of writing beside the first. It imports internal/proc
// for the liveness probe.
//
// A lock file holds one line: the owner's pid, a space, the task id and a
// newline. A call takes the lock by writing that line to a temp file in the
// lock's folder and linking it into place, so the lock never exists with half a
// line in it. A lock with no live owner is taken over once, under a guard file
// made the same way as the lock.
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

	"github.com/mfh7/anjir/v2/internal/proc"
)

// suffix names the lock file of an output: the output path plus this suffix.
const suffix = ".brief-write.lock"

// guardSuffix names the guard file of a lock: the lock path plus this suffix.
const guardSuffix = ".takeover"

// maxOwnerBytes bounds the read of a lock file. A file longer than this holds
// no owner this package can parse, so a stale or corrupt file cannot cost a
// call an unbounded read.
const maxOwnerBytes = 256

// errExists reports that the target of the shared create step already exists.
var errExists = errors.New("exists")

// afterGuard runs after the guard is linked and before the takeover reads the
// lock again. Tests swap it to change the lock between the two reads.
var afterGuard = func() {}

// alive reports whether pid is a live process. Tests swap it to decide liveness
// themselves; production code leaves it as proc.Alive.
var alive = proc.Alive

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
// regular file. kind and raw record what was read: the file type from Lstat and
// the bytes read, which for a symlink is its target.
type owner struct {
	pid  int
	task string
	ok   bool
	kind fs.FileMode
	raw  []byte
}

// Take takes the lock of out and returns it held by this call, or refuses. The
// lock path is out as the caller gave it plus suffix, never cleaned: the same
// spelling the caller's output move will use, so the lock sits beside the file
// that move writes.
//
// A lock that already exists is read. A live owner refuses with the busy text.
// Any other lock is taken over once under a guard file beside it, so two calls
// cannot both remove the same stale lock; a guard held by a live call or left
// by an unfinished takeover refuses and changes nothing.
func Take(out string) (*Lock, error) {
	path := out + suffix
	pid := os.Getpid()
	body := fmt.Sprintf("%d \n", pid)

	err := createLockFile(path, path, body)
	if err == nil {
		return &Lock{out: out, path: path, pid: pid}, nil
	}
	if !errors.Is(err, errExists) {
		return nil, err
	}

	held, err := readOwner(path, path)
	if err != nil {
		return nil, err
	}
	if held.ok && alive(held.pid) {
		return nil, busyErr(out, path, held.pid)
	}
	return takeOver(out, path, pid, body, held)
}

// takeOver replaces a stale lock under its guard. The guard is linked first so
// only one call at a time removes the stale lock; the re-read then confirms the
// lock still holds what the first read saw.
func takeOver(out, path string, pid int, body string, stale owner) (*Lock, error) {
	guard := path + guardSuffix
	if err := createLockFile(path, guard, body); err != nil {
		if !errors.Is(err, errExists) {
			return nil, err
		}
		return nil, guardRefusal(path, guard)
	}

	held, resultErr := recheckAndReplace(out, path, pid, body, stale)
	guardErr := os.Remove(guard)
	if guardErr != nil {
		if held != nil {
			os.Remove(path)
		}
		return nil, lockErr(path, guardErr)
	}
	if resultErr != nil {
		return nil, resultErr
	}
	return held, nil
}

// guardRefusal answers a takeover whose guard already exists: a live creator
// gets the taking-over text, and any other guard gets the did-not-finish text.
func guardRefusal(path, guard string) error {
	held, err := readOwner(path, guard)
	if err != nil {
		return err
	}
	if held.ok && alive(held.pid) {
		return fmt.Errorf("brief write: another call is taking over lock %s (guard %s held by pid %d)", path, guard, held.pid)
	}
	return fmt.Errorf("brief write: a takeover of lock %s did not finish (%s exists); remove both files if no brief write is running", path, guard)
}

// recheckAndReplace runs under the linked guard: it reads the lock again, checks
// the guard still covers a stale lock, then removes the stale lock and links
// this call's own. It returns the held lock when the link succeeded.
func recheckAndReplace(out, path string, pid int, body string, stale owner) (*Lock, error) {
	afterGuard()
	now, err := readOwner(path, path)
	if err != nil {
		return nil, err
	}
	if now.kind != stale.kind || string(now.raw) != string(stale.raw) {
		if now.ok {
			return nil, busyErr(out, path, now.pid)
		}
		return nil, fmt.Errorf("brief write: another call is writing %s (lock %s has no readable owner)", out, path)
	}
	if now.ok && alive(now.pid) {
		return nil, busyErr(out, path, now.pid)
	}

	if err := os.Remove(path); err != nil {
		return nil, lockErr(path, err)
	}
	err = createLockFile(path, path, body)
	if err == nil {
		return &Lock{out: out, path: path, pid: pid}, nil
	}
	if !errors.Is(err, errExists) {
		return nil, err
	}

	again, err := readOwner(path, path)
	if err != nil {
		return nil, err
	}
	if again.ok {
		return nil, busyErr(out, path, again.pid)
	}
	return nil, fmt.Errorf("brief write: another call is writing %s (lock %s has no readable owner)", out, path)
}

// busyErr is the refusal of a live owner of the lock.
func busyErr(out, path string, pid int) error {
	return fmt.Errorf("brief write: another call is writing %s (lock %s held by pid %d)", out, path, pid)
}

// createLockFile writes body to a temp file and links it at target, so target
// appears with its whole body at once. It returns errExists when target already
// exists. Every other error names the lock path.
func createLockFile(path, target, body string) error {
	tmpName, err := writeTemp(path, target, body)
	if err != nil {
		return err
	}
	linkErr := os.Link(tmpName, target)
	removeErr := os.Remove(tmpName)
	if linkErr == nil {
		if removeErr != nil {
			// The target is taken and the temp cannot go: drop it rather than
			// leave two names of one file behind.
			os.Remove(target)
			return lockErr(path, removeErr)
		}
		return nil
	}
	if removeErr != nil {
		return lockErr(path, removeErr)
	}
	if errors.Is(linkErr, fs.ErrExist) {
		return errExists
	}
	return lockErr(path, linkErr)
}

// checkOwned confirms that the lock file this handle names is this call's: not
// released, readable, and holding this call's pid and task. The task is compared
// always; before SetTask it is empty, which is what Take wrote. It changes
// nothing.
func (l *Lock) checkOwned() error {
	if l.released {
		return fmt.Errorf("brief write: lock %s was already released by this call", l.path)
	}
	held, err := readOwner(l.path, l.path)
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
	tmpName, err := writeTemp(l.path, l.path, fmt.Sprintf("%d %s\n", l.pid, id))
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

// writeTemp writes body to a new temp file ".<target name>.*.tmp" in the raw
// folder of target, and returns the temp's name. It leaves no temp file when it
// fails, and every error names the lock path, as the caller's text expects.
func writeTemp(path, target, body string) (string, error) {
	dir, base := splitRaw(target)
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

// readOwner reads the owner of the file file, naming path in every error. A
// non-regular file is an unparseable owner, not a read error: a dangling
// symlink or a folder is a lock nobody can own. The owner records the file type
// and the bytes read, so a takeover can tell whether the lock changed; for a
// symlink those bytes are its target.
func readOwner(path, file string) (owner, error) {
	info, err := os.Lstat(file)
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	kind := info.Mode().Type()
	if !info.Mode().IsRegular() {
		if kind == fs.ModeSymlink {
			target, err := os.Readlink(file)
			if err != nil {
				return owner{}, lockErr(path, err)
			}
			return owner{kind: kind, raw: []byte(target)}, nil
		}
		return owner{kind: kind}, nil
	}
	f, err := os.Open(file)
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	defer f.Close()
	body, err := io.ReadAll(io.LimitReader(f, maxOwnerBytes+1))
	if err != nil {
		return owner{}, lockErr(path, err)
	}
	held := parseOwner(body)
	held.kind = kind
	held.raw = body
	return held, nil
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
