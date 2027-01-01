package gitx

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// The fixture's edited bodies, used by more than one test.
const (
	halfConf  = "main conf\n<<<<<<< HEAD\nhalf\n"
	autoEdit  = "l1\nl2\nl3\nl4\nl5\nl6\nMAIN7\nedited\n"
	firstEdit = "edited first\n"
)

// gName is the fixture path that also matches gy.txt when a git call reads it
// as a pattern. Windows forbids "*" in a file name, so it uses g[y].txt there.
func gName() string {
	if runtime.GOOS == "windows" {
		return "g[y].txt"
	}
	return "g*.txt"
}

// midMergeRepo builds a repository that stops on a conflict, with probe 8's
// paths: an auto-merged file, a content conflict, a delete/modify conflict, a
// second content conflict, a merge-added file, a symbolic link, an executable
// that both sides changed and a file the merge does not touch. It returns the
// repository and the sha merged into it.
func midMergeRepo(t *testing.T) (r, merged string) {
	t.Helper()
	r = repo(t)
	writeFile(t, r, "a-first.txt", "base first\n")
	writeFile(t, r, "conf.txt", "base conf\n")
	writeFile(t, r, "auto.txt", "l1\nl2\nl3\nl4\nl5\nl6\nl7\n")
	writeFile(t, r, "res.txt", "base res\n")
	writeFile(t, r, "dm.txt", "base dm\n")
	writeFile(t, r, "run.sh", "#!/bin/sh\necho base\n")
	writeFile(t, r, "unrel.txt", "unrel\n")
	writeFile(t, r, "gy.txt", "gy base\n")
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "fixture")

	git(t, r, "checkout", "-b", "upstream")
	writeFile(t, r, "conf.txt", "upstream conf\n")
	writeFile(t, r, "auto.txt", "UP1\nl2\nl3\nl4\nl5\nl6\nl7\n")
	writeFile(t, r, "res.txt", "upstream res\n")
	writeFile(t, r, "dm.txt", "upstream dm\n")
	writeFile(t, r, "run.sh", "#!/bin/sh\necho upstream\n")
	if err := os.Chmod(filepath.Join(r, "run.sh"), 0o755); err != nil {
		t.Fatalf("chmod run.sh: %v", err)
	}
	writeFile(t, r, "newup.txt", "newup\n")
	if err := os.Symlink("run.sh", filepath.Join(r, "link")); err != nil {
		t.Fatalf("symlink link: %v", err)
	}
	writeFile(t, r, gName(), "gx\n")
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "upstream work")
	merged = git(t, r, "rev-parse", "HEAD")

	git(t, r, "checkout", "main")
	writeFile(t, r, "conf.txt", "main conf\n")
	writeFile(t, r, "auto.txt", "l1\nl2\nl3\nl4\nl5\nl6\nMAIN7\n")
	writeFile(t, r, "res.txt", "main res\n")
	git(t, r, "rm", "-q", "--", "dm.txt")
	git(t, r, "add", "-A")
	git(t, r, "commit", "-m", "main work")

	if err := MergeInto(r, merged); err != nil {
		t.Fatalf("MergeInto on the fixture: %v, want a conflict", err)
	}
	return r, merged
}

// TestMergeStateClassifies pins every status code of the parser: the three
// lists, git's order, the raw path, the skipped old path of a rename and a
// copy, and each fail-closed record.
func TestMergeStateClassifies(t *testing.T) {
	fields := []string{
		"## main",
		"DD dd.txt", "AU au.txt", "UD ud.txt", "UA ua.txt", "DU du.txt", "AA aa.txt", "UU uu.txt",
		"M  m.txt", "A  a.txt", "D  d.txt",
		" M sp.txt", "MM mm.txt", "AM am.txt", "AD ad.txt", " D sd.txt", "MD md.txt",
		"?? n.txt", "!! i.txt",
		"R  new.txt", "old.txt", "C  cp.txt", "src.txt",
		" T t.txt", "T  t2.txt",
		"M  a b*c\nz.txt",
	}
	unmerged, changed, refused, err := parseMergeStatus(strings.Join(fields, "\x00") + "\x00")
	if err != nil {
		t.Fatalf("parseMergeStatus: %v", err)
	}
	wantUnmerged := []string{"dd.txt", "au.txt", "ud.txt", "ua.txt", "du.txt", "aa.txt", "uu.txt"}
	wantChanged := []string{"m.txt", "a.txt", "d.txt", "a b*c\nz.txt"}
	wantRefused := []string{
		" M sp.txt", "MM mm.txt", "AM am.txt", "AD ad.txt", " D sd.txt", "MD md.txt",
		"?? n.txt", "!! i.txt", "R  new.txt", "C  cp.txt", " T t.txt", "T  t2.txt",
	}
	if !slices.Equal(unmerged, wantUnmerged) {
		t.Fatalf("unmerged = %q, want %q", unmerged, wantUnmerged)
	}
	if !slices.Equal(changed, wantChanged) {
		t.Fatalf("changed = %q, want %q", changed, wantChanged)
	}
	if !slices.Equal(refused, wantRefused) {
		t.Fatalf("refused = %q, want %q", refused, wantRefused)
	}

	if unmerged, changed, refused, err := parseMergeStatus("M  a.txt\x00"); err == nil ||
		!strings.Contains(err.Error(), "the status has no branch header") {
		t.Fatalf("status without a header = %q, %q, %q, %v; want the header error", unmerged, changed, refused, err)
	}
	for _, bad := range []string{
		"## main\x00M  \x00",
		"## main\x00MMx.txt\x00",
		"## main\x00R  new.txt\x00",
	} {
		_, _, _, err := parseMergeStatus(bad)
		if err == nil || !strings.Contains(err.Error(), "malformed status entry") {
			t.Fatalf("parseMergeStatus(%q) = %v, want a malformed entry error", bad, err)
		}
		if want := strings.TrimSuffix(bad, "\x00"); !strings.Contains(err.Error(), fmt.Sprintf("%q", strings.Split(want, "\x00")[1])) {
			t.Fatalf("parseMergeStatus(%q) = %v, want the entry quoted", bad, err)
		}
	}
}

// TestMergeStateReadsMainCheckout reads the classified state of the fixture
// after the after-merge edits: unstaged, staged, conflicting, untracked and
// odd-named paths, in git's order.
func TestMergeStateReadsMainCheckout(t *testing.T) {
	r, _ := midMergeRepo(t)
	writeFile(t, r, "conf.txt", halfConf)
	writeFile(t, r, "res.txt", "resolved\n")
	git(t, r, "add", "res.txt")
	writeFile(t, r, "auto.txt", autoEdit)
	git(t, r, "add", "auto.txt")
	writeFile(t, r, "a-first.txt", firstEdit)
	writeFile(t, r, gName(), "gx edited\n")
	writeFile(t, r, "notes.txt", "notes\n")
	if runtime.GOOS != "windows" {
		writeFile(t, r, "z\nname.txt", "odd\n")
	}

	unmerged, changed, refused, err := MergeState(r)
	if err != nil {
		t.Fatalf("MergeState: %v", err)
	}
	wantUnmerged := []string{"conf.txt", "dm.txt"}
	wantChanged := []string{"auto.txt", "link", "newup.txt", "res.txt", "run.sh"}
	wantRefused := []string{" M a-first.txt", "AM " + gName(), "?? notes.txt"}
	if runtime.GOOS != "windows" {
		wantRefused = append(wantRefused, "?? z\nname.txt")
	}
	if !slices.Equal(unmerged, wantUnmerged) {
		t.Fatalf("unmerged = %q, want %q", unmerged, wantUnmerged)
	}
	if !slices.Equal(changed, wantChanged) {
		t.Fatalf("changed = %q, want %q", changed, wantChanged)
	}
	if !slices.Equal(refused, wantRefused) {
		t.Fatalf("refused = %q, want %q", refused, wantRefused)
	}
}

// snapshotPaths records the working state of each path of dir: its permission
// bits and bytes, a symbolic link's target, or its absence.
func snapshotPaths(t *testing.T, dir string, paths []string) []string {
	t.Helper()
	var got []string
	for _, path := range paths {
		full := filepath.Join(dir, path)
		info, err := os.Lstat(full)
		switch {
		case errors.Is(err, os.ErrNotExist):
			got = append(got, path+": absent")
		case err != nil:
			t.Fatalf("lstat %s: %v", path, err)
		case info.Mode()&os.ModeSymlink != 0:
			target, err := os.Readlink(full)
			if err != nil {
				t.Fatalf("readlink %s: %v", path, err)
			}
			got = append(got, fmt.Sprintf("%s: link to %s", path, target))
		default:
			data, err := os.ReadFile(full)
			if err != nil {
				t.Fatalf("read %s: %v", path, err)
			}
			got = append(got, fmt.Sprintf("%s: %v %s", path, info.Mode().Perm(), data))
		}
	}
	return got
}

// TestCarryMergePaths carries a staged main checkout into the worktree of a
// replay of the same merge, and proves both sides: the worktree holds main's
// bytes and index state, and main is byte-for-byte unchanged.
func TestCarryMergePaths(t *testing.T) {
	t.Run("carry", func(t *testing.T) {
		r, merged := midMergeRepo(t)
		writeFile(t, r, "conf.txt", halfConf)
		writeFile(t, r, "res.txt", "resolved\n")
		git(t, r, "add", "res.txt")
		writeFile(t, r, "auto.txt", autoEdit)
		git(t, r, "add", "auto.txt")
		writeFile(t, r, "a-first.txt", firstEdit)
		git(t, r, "add", "a-first.txt")
		git(t, r, "rm", "-q", "--", "unrel.txt")
		if err := os.Remove(filepath.Join(r, "link")); err != nil {
			t.Fatalf("remove link: %v", err)
		}
		if err := os.Symlink("conf.txt", filepath.Join(r, "link")); err != nil {
			t.Fatalf("retarget link: %v", err)
		}
		git(t, r, "add", "link")
		writeFile(t, r, gName(), "gx edited\n")
		git(t, r, "--literal-pathspecs", "add", "--", gName())

		unmerged, changed, refused, err := MergeState(r)
		if err != nil {
			t.Fatalf("MergeState: %v", err)
		}
		if len(refused) != 0 {
			t.Fatalf("refused = %q, want none before a carry", refused)
		}
		paths := slices.Concat(unmerged, changed)
		wantPaths := []string{"conf.txt", "dm.txt", "a-first.txt", "auto.txt", gName(), "link", "newup.txt", "res.txt", "run.sh", "unrel.txt"}
		if !slices.Equal(paths, wantPaths) {
			t.Fatalf("carried paths = %q, want %q", paths, wantPaths)
		}
		mainBefore := snapshotPaths(t, r, wantPaths)
		indexBefore := git(t, r, "ls-files", "-s")
		unmergedBefore := git(t, r, "ls-files", "-u")

		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "HEAD"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		base := git(t, wt, "rev-parse", "HEAD")
		if err := MergeInto(wt, merged); err != nil {
			t.Fatalf("MergeInto in the worktree: %v", err)
		}
		writeFile(t, wt, "gy.txt", "gy base\nstray\n")

		if err := CarryMergePaths(r, wt, base, unmerged, changed); err != nil {
			t.Fatalf("CarryMergePaths: %v", err)
		}

		if got := snapshotPaths(t, wt, wantPaths); !slices.Equal(got, mainBefore) {
			t.Fatalf("worktree paths = %q, want main's %q", got, mainBefore)
		}
		for _, path := range []string{"conf.txt", "dm.txt"} {
			if staged := git(t, wt, "--literal-pathspecs", "ls-files", "-u", "--", path); staged == "" {
				t.Fatalf("%s = %q in the worktree index, want it unmerged", path, staged)
			}
		}
		if got := git(t, wt, "show", ":res.txt"); got != "resolved" {
			t.Fatalf("worktree :res.txt = %q, want resolved", got)
		}
		if got := git(t, wt, "show", ":auto.txt"); got != strings.TrimSpace(autoEdit) {
			t.Fatalf("worktree :auto.txt = %q, want main's edited bytes", got)
		}
		if got := git(t, wt, "show", ":a-first.txt"); got != strings.TrimSpace(firstEdit) {
			t.Fatalf("worktree :a-first.txt = %q, want main's edited bytes", got)
		}
		if got := git(t, wt, "--literal-pathspecs", "show", ":"+gName()); got != "gx edited" {
			t.Fatalf("worktree :%s = %q, want main's bytes", gName(), got)
		}
		if got := git(t, wt, "diff", "--name-only"); !strings.Contains(got, "gy.txt") {
			t.Fatalf("worktree diff = %q, want the unstaged gy.txt named", got)
		}
		if got := git(t, wt, "--literal-pathspecs", "ls-files", "--", "unrel.txt"); got != "" {
			t.Fatalf("worktree ls-files unrel.txt = %q, want it gone", got)
		}
		// Git for Windows defaults to core.filemode=false, so the index and the
		// file carry no executable bit there.
		if runtime.GOOS != "windows" {
			if got := git(t, wt, "ls-files", "-s", "run.sh"); !strings.HasPrefix(got, "100755") {
				t.Fatalf("worktree run.sh index = %q, want mode 100755", got)
			}
			info, err := os.Stat(filepath.Join(wt, "run.sh"))
			if err != nil || info.Mode().Perm()&0o111 == 0 {
				t.Fatalf("worktree run.sh mode = %v, %v; want it executable", info, err)
			}
		}
		target, err := os.Readlink(filepath.Join(wt, "link"))
		if err != nil || target != "conf.txt" {
			t.Fatalf("worktree link = %q, %v; want conf.txt", target, err)
		}
		if got := git(t, wt, "ls-files", "-s", "link"); !strings.HasPrefix(got, "120000") {
			t.Fatalf("worktree link index = %q, want mode 120000", got)
		}

		if got := snapshotPaths(t, r, wantPaths); !slices.Equal(got, mainBefore) {
			t.Fatalf("main paths = %q, want the untouched %q", got, mainBefore)
		}
		if got := git(t, r, "ls-files", "-s"); got != indexBefore {
			t.Fatalf("main index = %q, want the untouched %q", got, indexBefore)
		}
		if got := git(t, r, "ls-files", "-u"); got != unmergedBefore {
			t.Fatalf("main unmerged = %q, want the untouched %q", got, unmergedBefore)
		}
	})

	// A path the replay changed but main no longer shows (a staged rm -f of a
	// merge-added path, a staged revert to HEAD) is a merge path on its own and
	// gets HEAD's state in the worktree.
	t.Run("clean in main", func(t *testing.T) {
		r, merged := midMergeRepo(t)
		git(t, r, "rm", "-f", "--", "newup.txt")
		git(t, r, "checkout", "HEAD", "--", "run.sh")

		unmerged, changed, refused, err := MergeState(r)
		if err != nil {
			t.Fatalf("MergeState: %v", err)
		}
		if len(refused) != 0 {
			t.Fatalf("refused = %q, want none", refused)
		}
		for _, path := range []string{"newup.txt", "run.sh"} {
			if slices.Contains(unmerged, path) || slices.Contains(changed, path) {
				t.Fatalf("%s is in main's state %q, %q; want it clean there", path, unmerged, changed)
			}
		}

		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "HEAD"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		base := git(t, wt, "rev-parse", "HEAD")
		if err := MergeInto(wt, merged); err != nil {
			t.Fatalf("MergeInto in the worktree: %v", err)
		}
		if err := CarryMergePaths(r, wt, base, unmerged, changed); err != nil {
			t.Fatalf("CarryMergePaths: %v", err)
		}

		if _, err := os.Lstat(filepath.Join(wt, "newup.txt")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("worktree newup.txt = %v, want it absent", err)
		}
		if got := git(t, wt, "--literal-pathspecs", "ls-files", "--", "newup.txt"); got != "" {
			t.Fatalf("worktree ls-files newup.txt = %q, want it gone", got)
		}
		head := git(t, r, "show", "HEAD:run.sh")
		data, err := os.ReadFile(filepath.Join(wt, "run.sh"))
		if err != nil || strings.TrimSpace(string(data)) != head {
			t.Fatalf("worktree run.sh = %q, %v; want HEAD's %q", data, err, head)
		}
		if got := git(t, wt, "show", ":run.sh"); got != head {
			t.Fatalf("worktree :run.sh = %q, want HEAD's %q", got, head)
		}
		if got := git(t, wt, "ls-files", "-s", "run.sh"); !strings.HasPrefix(got, "100644") {
			t.Fatalf("worktree run.sh index = %q, want HEAD's mode 100644", got)
		}
		info, err := os.Stat(filepath.Join(wt, "run.sh"))
		if err != nil || info.Mode().Perm()&0o111 != 0 {
			t.Fatalf("worktree run.sh mode = %v, %v; want it not executable", info, err)
		}
	})

	// A replay that met no conflict commits the merge by itself, so the
	// worktree lists no merge path against its own HEAD any more. The carry
	// diffs against the base the merge started from and still sees every path
	// main changed, including one main staged back to its base content.
	t.Run("clean replay", func(t *testing.T) {
		r := repo(t)
		writeFile(t, r, "f.txt", "base\n")
		writeFile(t, r, "g.txt", "base g\n")
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "base files")
		base := git(t, r, "rev-parse", "HEAD")

		git(t, r, "checkout", "-b", "up")
		writeFile(t, r, "f.txt", "up\n")
		writeFile(t, r, "g.txt", "up g\n")
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "up work")
		up := git(t, r, "rev-parse", "HEAD")

		git(t, r, "checkout", "main")
		writeFile(t, r, "other.txt", "other\n")
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "main work")
		git(t, r, "merge", "--no-ff", "--no-commit", "up")
		git(t, r, "checkout", "HEAD", "--", "f.txt")

		unmerged, changed, refused, err := MergeState(r)
		if err != nil {
			t.Fatalf("MergeState: %v", err)
		}
		if len(unmerged) != 0 || len(refused) != 0 || !slices.Equal(changed, []string{"g.txt"}) {
			t.Fatalf("state = %q, %q, %q; want g.txt changed only", unmerged, changed, refused)
		}

		wt := filepath.Join(t.TempDir(), "wt")
		if err := AddWorktree(r, wt, "ticket", "HEAD"); err != nil {
			t.Fatalf("AddWorktree: %v", err)
		}
		if err := MergeInto(wt, up); err != nil {
			t.Fatalf("MergeInto in the worktree: %v", err)
		}
		if _, present, err := MergeHead(wt); err != nil || present {
			t.Fatalf("MergeHead = %v, %v; want no open merge after a clean replay", present, err)
		}
		if err := CarryMergePaths(r, wt, base, unmerged, changed); err != nil {
			t.Fatalf("CarryMergePaths: %v", err)
		}

		for _, want := range []struct{ path, content string }{
			{"f.txt", "base"},
			{"g.txt", "up g"},
		} {
			if got := git(t, wt, "show", ":"+want.path); got != want.content {
				t.Fatalf("worktree :%s = %q, want %q", want.path, got, want.content)
			}
			data, err := os.ReadFile(filepath.Join(wt, want.path))
			if err != nil || strings.TrimSpace(string(data)) != want.content {
				t.Fatalf("worktree %s = %q, %v; want %q", want.path, data, err, want.content)
			}
		}
	})
}

// TestCarryMergePathsRefusals pins every refusal of a carry, and that each one
// happens before a write.
func TestCarryMergePathsRefusals(t *testing.T) {
	t.Run("escapes", func(t *testing.T) {
		r, w := repo(t), repo(t)
		writeFile(t, w, "file.txt", "worktree\n")
		err := CarryMergePaths(r, w, git(t, w, "rev-parse", "HEAD"), nil, []string{"file.txt", "../x"})
		if err == nil || !strings.Contains(err.Error(), "the path escapes") {
			t.Fatalf("carry of ../x = %v, want the escape error", err)
		}
		data, readErr := os.ReadFile(filepath.Join(w, "file.txt"))
		if readErr != nil || string(data) != "worktree\n" {
			t.Fatalf("worktree file.txt = %q, %v; want it untouched", data, readErr)
		}
	})

	t.Run("absolute", func(t *testing.T) {
		r, w := repo(t), repo(t)
		err := CarryMergePaths(r, w, git(t, w, "rev-parse", "HEAD"), nil, []string{"/etc/passwd"})
		if err == nil || !strings.Contains(err.Error(), "the path escapes") {
			t.Fatalf("carry of an absolute path = %v, want the escape error", err)
		}
	})

	t.Run("symlinked parent", func(t *testing.T) {
		r := repo(t)
		if err := os.MkdirAll(filepath.Join(r, "out"), 0o755); err != nil {
			t.Fatalf("mkdir out: %v", err)
		}
		writeFile(t, r, "out/f", "f\n")
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "out")
		w := repo(t)
		elsewhere := t.TempDir()
		if err := os.Symlink(elsewhere, filepath.Join(w, "out")); err != nil {
			t.Fatalf("symlink out: %v", err)
		}
		err := CarryMergePaths(r, w, git(t, w, "rev-parse", "HEAD"), nil, []string{"out/f"})
		if err == nil || !strings.Contains(err.Error(), "path escapes from parent") {
			t.Fatalf("carry through a symlinked parent = %v, want the escape error", err)
		}
		entries, readErr := os.ReadDir(elsewhere)
		if readErr != nil || len(entries) != 0 {
			t.Fatalf("entries in the link target = %v, %v; want nothing written", entries, readErr)
		}
	})

	t.Run("directory", func(t *testing.T) {
		r := repo(t)
		if err := os.MkdirAll(filepath.Join(r, "sub"), 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}
		writeFile(t, r, "sub/inner.txt", "inner\n")
		git(t, r, "add", "-A")
		git(t, r, "commit", "-m", "sub")
		w := repo(t)
		err := CarryMergePaths(r, w, git(t, w, "rev-parse", "HEAD"), nil, []string{"sub"})
		if err == nil || !strings.Contains(err.Error(), "not a file or a symbolic link") {
			t.Fatalf("carry of a directory = %v, want the kind refusal", err)
		}
	})

	t.Run("overlap", func(t *testing.T) {
		r := repo(t)
		sub := filepath.Join(r, "sub")
		if err := os.MkdirAll(sub, 0o755); err != nil {
			t.Fatalf("mkdir sub: %v", err)
		}
		err := CarryMergePaths(r, sub, git(t, r, "rev-parse", "HEAD"), nil, []string{"file.txt"})
		if err == nil || !strings.Contains(err.Error(), "the worktree and the main checkout") ||
			!strings.Contains(err.Error(), "overlap") {
			t.Fatalf("carry into a subdirectory of repo = %v, want the overlap refusal", err)
		}
		entries, readErr := os.ReadDir(sub)
		if readErr != nil || len(entries) != 0 {
			t.Fatalf("entries in the subdirectory = %v, %v; want nothing created", entries, readErr)
		}
	})

	t.Run("base", func(t *testing.T) {
		r, w := repo(t), repo(t)
		err := CarryMergePaths(r, w, "--help", nil, []string{"file.txt"})
		if err == nil || !strings.Contains(err.Error(), `carry base: "--help" is not a full hex object id`) {
			t.Fatalf("carry with --help as base = %v, want the base refusal", err)
		}
		if got := git(t, w, "status", "--porcelain=v1"); got != "" {
			t.Fatalf("worktree status = %q, want nothing created", got)
		}
	})

	t.Run("guard", func(t *testing.T) {
		withUnderTest(t, true)
		r := repo(t)
		base := git(t, r, "rev-parse", "HEAD")
		wantRefusal(t, CarryMergePaths(r, outsidePath(t), base, nil, []string{"file.txt"}), outsidePath(t))
		outside := outsideDirUnder(t)
		t.Cleanup(func() { _ = os.RemoveAll(outside) })
		wantRefusal(t, CarryMergePaths(r, outside, base, nil, []string{"file.txt"}), outside)
		if _, err := os.Stat(outside); !os.IsNotExist(err) {
			t.Fatalf("the carry created %q, want no write there", outside)
		}
	})
}

// TestAbortMerge pins each outcome of the abort and what it leaves: the merge
// ended, git's refusal with the main checkout untouched, an entry left after a
// successful abort, a partial abort whose entries stay, and the two-line
// MERGE_HEAD an octopus leaves behind.
func TestAbortMerge(t *testing.T) {
	// statusBytes reads the raw classified status, so a call can be proved to
	// leave the main checkout byte for byte as it was.
	statusBytes := func(t *testing.T, dir string) string {
		t.Helper()
		return git(t, dir, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--branch", "--untracked-files=all")
	}
	removeMergeHead := func(t *testing.T, dir string) {
		t.Helper()
		path := git(t, dir, "rev-parse", "--git-path", "MERGE_HEAD")
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		if err := os.Remove(path); err != nil {
			t.Fatalf("remove MERGE_HEAD: %v", err)
		}
	}

	t.Run("aborted", func(t *testing.T) {
		r, _ := midMergeRepo(t)
		writeFile(t, r, "conf.txt", "half\n")
		writeFile(t, r, "res.txt", "resolved\n")
		git(t, r, "add", "res.txt")
		writeFile(t, r, "auto.txt", autoEdit)
		writeFile(t, r, "newup.txt", "newup\nedit\n")
		git(t, r, "--literal-pathspecs", "add", "--", "auto.txt", "newup.txt")
		if err := AbortMerge(r); err != nil {
			t.Fatalf("AbortMerge: %v", err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead = %v, %v; want absent", present, err)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after the abort = %v, %v; want a clean checkout", clean, err)
		}
	})

	t.Run("edited merge path", func(t *testing.T) {
		r, _ := midMergeRepo(t)
		writeFile(t, r, "auto.txt", autoEdit)
		before := statusBytes(t, r)
		err := AbortMerge(r)
		if err == nil || !strings.Contains(err.Error(), "abort the merge in "+r) ||
			!strings.Contains(err.Error(), "not uptodate") {
			t.Fatalf("AbortMerge with an edited merge path = %v, want git's not uptodate", err)
		}
		if _, present, err := MergeHead(r); err != nil || !present {
			t.Fatalf("MergeHead = %v, %v; want it kept", present, err)
		}
		if got := statusBytes(t, r); got != before {
			t.Fatalf("status = %q, want the untouched %q", got, before)
		}
	})

	t.Run("unrelated edit left", func(t *testing.T) {
		r, _ := midMergeRepo(t)
		writeFile(t, r, "conf.txt", "half\n")
		writeFile(t, r, "unrel.txt", "unrel\nedit\n")
		err := AbortMerge(r)
		want := "the merge abort in " + r + " left changes:  M unrel.txt"
		if err == nil || err.Error() != want {
			t.Fatalf("AbortMerge with an unrelated edit = %v, want %q", err, want)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead = %v, %v; want absent", present, err)
		}
	})

	t.Run("partial abort", func(t *testing.T) {
		r, _ := midMergeRepo(t)
		writeFile(t, r, "conf.txt", "half\n")
		removeMergeHead(t, r)
		before := statusBytes(t, r)
		err := AbortMerge(r)
		if err == nil || !strings.Contains(err.Error(), "abort the merge in "+r) ||
			!strings.Contains(err.Error(), "no merge to abort") ||
			!strings.Contains(err.Error(), "left changes: conf.txt, dm.txt, res.txt, auto.txt, "+gName()+", link, newup.txt, run.sh") {
			t.Fatalf("AbortMerge of a partial abort = %v, want git's line and every entry left", err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead = %v, %v; want absent", present, err)
		}
		if got := statusBytes(t, r); got != before {
			t.Fatalf("status = %q, want the untouched %q", got, before)
		}
	})

	t.Run("no merge", func(t *testing.T) {
		r := repo(t)
		err := AbortMerge(r)
		if err == nil || !strings.Contains(err.Error(), "abort the merge in") ||
			!strings.Contains(err.Error(), "no merge to abort") {
			t.Fatalf("AbortMerge without a merge = %v, want git's refusal", err)
		}
	})

	t.Run("two-line MERGE_HEAD", func(t *testing.T) {
		r := repo(t)
		path := git(t, r, "rev-parse", "--git-path", "MERGE_HEAD")
		body := strings.Repeat("a", 40) + "\n" + strings.Repeat("b", 40) + "\n"
		writeFile(t, r, path, body)
		if err := AbortMerge(r); err != nil {
			t.Fatalf("AbortMerge of a two-line MERGE_HEAD: %v", err)
		}
		if _, present, err := MergeHead(r); err != nil || present {
			t.Fatalf("MergeHead = %v, %v; want absent", present, err)
		}
		if clean, err := Clean(r); err != nil || !clean {
			t.Fatalf("Clean after the abort = %v, %v; want a clean checkout", clean, err)
		}
	})

	t.Run("guard", func(t *testing.T) {
		withUnderTest(t, true)
		wantRefusal(t, AbortMerge(outsidePath(t)), outsidePath(t))
	})
}

// TestAdoptReadsTimeout proves each function is bounded by mergeReadTimeout:
// under an already passed bound the first git command of each names itself.
func TestAdoptReadsTimeout(t *testing.T) {
	old := mergeReadTimeout
	mergeReadTimeout = time.Nanosecond
	t.Cleanup(func() { mergeReadTimeout = old })

	if _, _, _, err := MergeState(repo(t)); err == nil ||
		err.Error() != "git --no-optional-locks status --porcelain=v1 -z --branch --untracked-files=all: timed out after 1ns" {
		t.Fatalf("MergeState under the bound = %v, want the timeout naming git status", err)
	}

	if err := AbortMerge(repo(t)); err == nil || !strings.Contains(err.Error(), "git merge --abort: timed out after 1ns") {
		t.Fatalf("AbortMerge under the bound = %v, want the timeout naming git merge --abort", err)
	}

	dir := repo(t)
	base := git(t, dir, "rev-parse", "HEAD")
	err := CarryMergePaths(repo(t), dir, base, nil, []string{"file.txt"})
	if err == nil || !strings.Contains(err.Error(), "git --no-optional-locks --literal-pathspecs diff --cached --name-only -z "+base+": timed out after 1ns") {
		t.Fatalf("CarryMergePaths under the bound = %v, want the timeout naming its first git command", err)
	}
}
