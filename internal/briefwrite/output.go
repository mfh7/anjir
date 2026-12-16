package briefwrite

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// CheckOut refuses an output path that the later move must not replace. It
// reads the filesystem only: it creates, removes and locks nothing, so a
// refusal and an acceptance both leave the output path as it was.
//
// New mode never overwrites an existing output. Fix mode accepts one existing
// file only, the file req.Brief names, so an in-place fix passes and any other
// existing output is refused. Missing and non-folder parents are refused
// before the output itself is looked at.
//
// Every path is used as the caller gave it and no two paths are compared as
// text: the same-file test is os.SameFile on the output's os.Lstat and the
// brief's os.Stat, the two names the later move acts on. A relative path
// resolves against the process working directory. Every refusal prints the path
// as given.
func CheckOut(req Request) error {
	switch req.Mode {
	case ModeNew, ModeFix:
	default:
		return fmt.Errorf("brief write: unknown mode %q", req.Mode)
	}

	folder := filepath.Dir(req.Out)
	folderInfo, err := os.Stat(folder)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("brief write: the output folder %s does not exist", folder)
		}
		return fmt.Errorf("brief write: check the output %s: %v", req.Out, err)
	}
	if !folderInfo.IsDir() {
		return fmt.Errorf("brief write: the output folder %s is not a folder", folder)
	}

	// Lstat, not Stat: rename replaces a symlink itself, not its target, so a
	// symlink at the output is never the file the caller named.
	outInfo, err := os.Lstat(req.Out)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("brief write: check the output %s: %v", req.Out, err)
	}
	if outInfo.Mode()&fs.ModeSymlink != 0 {
		return fmt.Errorf("brief write: the output %s is a symbolic link", req.Out)
	}
	if req.Mode == ModeNew {
		return errOutExists(req.Out)
	}

	// The brief is looked at only here: an in-place fix of a missing output
	// never reaches this point.
	briefInfo, err := os.Stat(req.Brief)
	if err != nil {
		return fmt.Errorf("brief write: check the output %s: %v", req.Out, err)
	}
	if os.SameFile(outInfo, briefInfo) {
		return nil
	}
	return errOutExists(req.Out)
}

// errOutExists refuses an existing output path that the later move would
// replace.
func errOutExists(out string) error {
	return fmt.Errorf("brief write: the output file %s exists; new mode never overwrites (use --fix with --out equal to --brief for a rewrite)", out)
}

// checkOutTrees refuses an output inside one of roots, the folders whose task
// subfolders a brief-writing call removes on success, because that cleanup
// would delete the brief. A root is matched by file identity, so a symlinked
// or case-aliased name of a root counts as the root, and a sibling whose name
// only starts like a root does not. A root that does not exist holds no output.
// The refusal prints both paths as given.
func checkOutTrees(out string, roots ...string) error {
	checkErr := func(err error) error {
		return fmt.Errorf("brief write: check the output %s: %v", out, err)
	}
	// The folder is cut from out without cleaning, as the move cuts it
	// (outfile.splitRaw): filepath.Dir turns "link/../b.md" into ".", while the
	// kernel resolves link first.
	dir := "."
	if i := strings.LastIndexFunc(out, func(r rune) bool {
		return r == rune(os.PathSeparator) || r == '/'
	}); i >= 0 {
		dir = out[:i+1]
	}
	folder, err := filepath.EvalSymlinks(dir)
	if err == nil {
		folder, err = filepath.Abs(folder)
	}
	if err != nil {
		return checkErr(err)
	}
	type root struct {
		name string
		info fs.FileInfo
	}
	var existing []root
	for _, name := range roots {
		info, err := os.Stat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return checkErr(err)
		}
		existing = append(existing, root{name, info})
	}
	for f := folder; ; f = filepath.Dir(f) {
		info, err := os.Stat(f)
		if err != nil {
			return checkErr(err)
		}
		for _, r := range existing {
			if os.SameFile(info, r.info) {
				return fmt.Errorf("brief write: the output %s is inside %s, which brief write cleans up", out, r.name)
			}
		}
		if filepath.Dir(f) == f {
			return nil
		}
	}
}
