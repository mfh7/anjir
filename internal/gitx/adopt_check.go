package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// sameCarriedChunk is the buffer size of SameFiles' byte compare, so a carried
// file of any size is read in fixed chunks and never held whole in memory.
const sameCarriedChunk = 32 << 10

// SameFiles compares each path of the main checkout repo with the same path of
// the worktree dir and returns the paths that differ, in input order; the
// answer is nil when every path is the same on both sides.
//
// Two entries are the same only when their kind and their content match: a
// regular file needs the same permission bits, the same size and the same
// bytes, and a symbolic link needs the same target text. A path absent on both
// sides is the same; a path absent on one side, a directory on either side and
// any other kind differ, because a carry writes only regular files and
// symbolic links, so any other kind means the entry changed.
//
// Every path must be local; the first that is not stops the call before any
// read. Every read goes through os.OpenRoot of repo and of dir, so a parent
// symbolic link that leaves either directory fails with the os.Root error.
// SameFiles writes nothing in either directory and runs no git.
func SameFiles(repo, dir string, paths []string) (differ []string, err error) {
	for _, path := range paths {
		if !filepath.IsLocal(path) {
			return nil, fmt.Errorf("compare %q: the path escapes %s", path, dir)
		}
	}
	repoRoot, err := os.OpenRoot(repo)
	if err != nil {
		return nil, fmt.Errorf("compare %s with %s: %w", repo, dir, err)
	}
	defer repoRoot.Close()
	dirRoot, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("compare %s with %s: %w", repo, dir, err)
	}
	defer dirRoot.Close()

	for _, path := range paths {
		same, err := sameCarriedEntry(repoRoot, dirRoot, path)
		if err != nil {
			return nil, fmt.Errorf("compare %q: %w", path, err)
		}
		if !same {
			differ = append(differ, path)
		}
	}
	return differ, nil
}

// sameCarriedEntry reports whether the entry of path is the same in both roots.
func sameCarriedEntry(repoRoot, dirRoot *os.Root, path string) (bool, error) {
	repoInfo, repoPresent, err := lstatCarried(repoRoot, path)
	if err != nil {
		return false, err
	}
	dirInfo, dirPresent, err := lstatCarried(dirRoot, path)
	if err != nil {
		return false, err
	}
	if !repoPresent || !dirPresent {
		return repoPresent == dirPresent, nil
	}
	switch {
	case repoInfo.Mode().IsRegular() && dirInfo.Mode().IsRegular():
		return sameCarriedBytes(repoRoot, dirRoot, path, repoInfo, dirInfo)
	case repoInfo.Mode()&fs.ModeSymlink != 0 && dirInfo.Mode()&fs.ModeSymlink != 0:
		repoTarget, err := repoRoot.Readlink(path)
		if err != nil {
			return false, err
		}
		dirTarget, err := dirRoot.Readlink(path)
		if err != nil {
			return false, err
		}
		return repoTarget == dirTarget, nil
	}
	return false, nil
}

// lstatCarried reads the entry of path in root and reports whether it exists;
// an absent entry is not an error.
func lstatCarried(root *os.Root, path string) (fs.FileInfo, bool, error) {
	info, err := root.Lstat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, false, nil
		}
		return nil, false, err
	}
	return info, true, nil
}

// sameCarriedBytes reports whether two regular files of the same permission
// bits and size hold the same bytes, read through both roots in chunks.
func sameCarriedBytes(repoRoot, dirRoot *os.Root, path string, repoInfo, dirInfo fs.FileInfo) (bool, error) {
	if repoInfo.Mode().Perm() != dirInfo.Mode().Perm() || repoInfo.Size() != dirInfo.Size() {
		return false, nil
	}
	repoFile, err := repoRoot.Open(path)
	if err != nil {
		return false, err
	}
	defer repoFile.Close()
	dirFile, err := dirRoot.Open(path)
	if err != nil {
		return false, err
	}
	defer dirFile.Close()

	repoBuf := make([]byte, sameCarriedChunk)
	dirBuf := make([]byte, sameCarriedChunk)
	for {
		n, err := io.ReadFull(repoFile, repoBuf)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return false, err
		}
		m, err := io.ReadFull(dirFile, dirBuf)
		if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
			return false, err
		}
		if n != m || !bytes.Equal(repoBuf[:n], dirBuf[:m]) {
			return false, nil
		}
		if n < sameCarriedChunk {
			return true, nil
		}
	}
}
