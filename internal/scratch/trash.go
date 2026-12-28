package scratch

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"
	"time"
)

// trashPrefix is the name prefix of a scratch folder waiting to be deleted.
const trashPrefix = "trash-"

// CheckRoot reports whether the scratch root of repo may be used. An absent
// root is no error; a root that is a link is refused with ErrRefused.
func CheckRoot(repo string) error {
	root, ok, err := openRoot(repo)
	if err != nil || !ok {
		return err
	}
	return root.Close()
}

// Discard moves the scratch folder of name out of the way under the scratch
// root, renaming it to trash-<name>-<unix nanoseconds>. It reports whether
// something moved: an absent folder is no error and moves nothing, and the
// rename moves a link itself, never its target. A linked scratch root is
// refused with ErrRefused.
func Discard(repo, name string) (bool, error) {
	root, ok, err := openRoot(repo)
	if err != nil || !ok {
		return false, err
	}
	defer root.Close()
	dst := trashPrefix + name + "-" + strconv.FormatInt(time.Now().UnixNano(), 10)
	if err := root.Rename(name, dst); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return false, nil
		}
		return false, fmt.Errorf("discard scratch dir: %w", err)
	}
	return true, nil
}

// EmptyTrash deletes every entry of the scratch root whose name starts with
// trash-, and nothing else. A folder is made writable and removed recursively;
// any other entry, a link included, is removed with Remove. No link is
// followed and every operation stays in the verified root directory. An entry
// that is gone after the attempt is no error, so two watchdogs may delete the
// same trash. An absent root is no error and a linked root is refused with
// ErrRefused.
func EmptyTrash(repo string) error {
	root, ok, err := openRoot(repo)
	if err != nil || !ok {
		return err
	}
	defer root.Close()
	dir, err := root.Open(".")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read scratch trash: %w", err)
	}
	entries, readErr := dir.ReadDir(-1)
	closeErr := dir.Close()
	if readErr != nil {
		return fmt.Errorf("read scratch trash: %w", errors.Join(readErr, closeErr))
	}
	if closeErr != nil {
		return fmt.Errorf("read scratch trash: %w", closeErr)
	}
	var errs []error
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, trashPrefix) {
			continue
		}
		var removeErr error
		if entry.IsDir() {
			removeErr = errors.Join(makeWritableInRoot(root, name), root.RemoveAll(name))
		} else {
			removeErr = root.Remove(name)
		}
		if removeErr == nil {
			continue
		}
		if _, statErr := root.Lstat(name); errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		errs = append(errs, removeErr)
	}
	return errors.Join(errs...)
}

// makeWritableInRoot adds the owner's write bit to every folder (and read and
// execute, so its entries can be listed and removed) and every regular file
// under name in root. Symlinks are left alone and not followed.
func makeWritableInRoot(root *os.Root, name string) error {
	var errs []error
	var walk func(string)
	walk = func(path string) {
		info, err := root.Lstat(path)
		if err != nil {
			errs = append(errs, err)
			return
		}
		var mode os.FileMode
		switch {
		case info.IsDir():
			mode = info.Mode().Perm() | 0o700
		case info.Mode().IsRegular():
			mode = info.Mode().Perm() | 0o600
		default:
			return
		}
		if err := root.Chmod(path, mode); err != nil {
			errs = append(errs, err)
		}
		if !info.IsDir() {
			return
		}
		f, err := root.Open(path)
		if err != nil {
			errs = append(errs, err)
			return
		}
		entries, readErr := f.ReadDir(-1)
		closeErr := f.Close()
		if readErr != nil {
			errs = append(errs, readErr)
		}
		if closeErr != nil {
			errs = append(errs, closeErr)
		}
		for _, entry := range entries {
			walk(path + "/" + entry.Name())
		}
	}
	walk(name)
	return errors.Join(errs...)
}

// openRoot opens the scratch root of repo as an anchored directory and returns
// it with whether it is there. An absent root is not an error; a root that is
// a link, not a folder, or changed while it was opened is refused.
func openRoot(repo string) (*os.Root, bool, error) {
	root := Root(repo)
	before, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("inspect scratch root: %w", err)
	}
	if before.Mode()&os.ModeSymlink != 0 {
		return nil, false, fmt.Errorf("%w: scratch root %s is a link", ErrRefused, root)
	}
	if !before.IsDir() {
		return nil, false, fmt.Errorf("%w: scratch root %s is not a folder", ErrRefused, root)
	}
	opened, err := os.OpenRoot(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("open scratch root: %w", err)
	}
	after, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		opened.Close()
		return nil, false, nil
	}
	if err != nil {
		opened.Close()
		return nil, false, fmt.Errorf("inspect scratch root: %w", err)
	}
	dir, err := opened.Stat(".")
	if err != nil {
		opened.Close()
		return nil, false, fmt.Errorf("inspect scratch root: %w", err)
	}
	if after.Mode()&os.ModeSymlink != 0 || !after.IsDir() || !os.SameFile(before, after) || !os.SameFile(after, dir) {
		opened.Close()
		return nil, false, fmt.Errorf("%w: scratch root %s changed while opening", ErrRefused, root)
	}
	return opened, true, nil
}
