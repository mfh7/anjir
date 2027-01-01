package exewatch

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// writeFile writes content to path and returns its FileInfo.
func writeFile(t *testing.T, path, content string) fs.FileInfo {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return fi
}

// TestUpdatedNeedsTwoEqualChangedStats: one changed stat is not enough; the
// same changed FileInfo on the next call reports the change.
func TestUpdatedNeedsTwoEqualChangedStats(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anjir2")
	writeFile(t, path, "old")
	w := New(path, nil)

	writeFile(t, path, "new and longer")
	if w.Updated() {
		t.Fatal("Updated after one changed stat, want false")
	}
	if !w.Updated() {
		t.Fatal("Updated after the same changed stat twice, want true")
	}
}

// TestUpdatedStatErrorIsNoChange: a stat error is no change and drops the
// pending candidate, so the next change needs two calls again.
func TestUpdatedStatErrorIsNoChange(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anjir2")
	writeFile(t, path, "old")
	fail := false
	stat := func(p string) (fs.FileInfo, error) {
		if fail {
			return nil, errors.New("stat failed")
		}
		return os.Stat(p)
	}
	w := New(path, stat)

	writeFile(t, path, "new and longer")
	if w.Updated() {
		t.Fatal("Updated after one changed stat, want false")
	}
	fail = true
	if w.Updated() {
		t.Fatal("Updated on a stat error, want false")
	}
	fail = false
	if w.Updated() {
		t.Fatal("Updated after a stat error, want false: the candidate was reset")
	}
	if !w.Updated() {
		t.Fatal("Updated after two equal changed stats, want true")
	}
}

// TestUpdatedUntouchedFileStaysFalse: an unchanged file never reports a change.
func TestUpdatedUntouchedFileStaysFalse(t *testing.T) {
	path := filepath.Join(t.TempDir(), "anjir2")
	writeFile(t, path, "same")
	w := New(path, nil)
	for i := range 3 {
		if w.Updated() {
			t.Fatalf("Updated call %d on an untouched file, want false", i+1)
		}
	}
}

// TestUpdatedReplacedFileSameSizeAndTime: a new file with the same size and
// modification time is still a change, because it is not the same file.
func TestUpdatedReplacedFileSameSizeAndTime(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reads the file identity late and cannot replace a running program")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "anjir2")
	first := writeFile(t, path, "aaaa")
	w := New(path, nil)

	next := filepath.Join(dir, "next")
	writeFile(t, next, "bbbb")
	if err := os.Chtimes(next, first.ModTime(), first.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, path); err != nil {
		t.Fatal(err)
	}
	if w.Updated() {
		t.Fatal("Updated after one stat of the replaced file, want false")
	}
	if !w.Updated() {
		t.Fatal("Updated after two equal stats of the replaced file, want true")
	}
}

// TestReexecPassesPathArgsEnv: Reexec hands the path, the arguments and the
// environment to the exec function unchanged.
func TestReexecPassesPathArgsEnv(t *testing.T) {
	argv := []string{"anjir2", "board", "--repo", "/tmp/repo"}
	env := []string{"HOME=/tmp/home", "TERM=xterm"}
	var gotPath string
	var gotArgv, gotEnv []string
	err := Reexec("/bin/anjir2", argv, env, func(path string, a, e []string) error {
		gotPath, gotArgv, gotEnv = path, a, e
		return errors.New("exec failed")
	})
	if err == nil {
		t.Fatal("Reexec returned nil, want the exec error")
	}
	if gotPath != "/bin/anjir2" {
		t.Errorf("exec path %q, want /bin/anjir2", gotPath)
	}
	if !reflect.DeepEqual(gotArgv, argv) {
		t.Errorf("exec argv %q, want %q", gotArgv, argv)
	}
	if !reflect.DeepEqual(gotEnv, env) {
		t.Errorf("exec env %q, want %q", gotEnv, env)
	}
}
