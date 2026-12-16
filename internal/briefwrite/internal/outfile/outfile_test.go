package outfile

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home. The guard of
// internal/testenv asks for one TestMain per test directory.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// write puts data at path with mode, and fails the test when it cannot.
func write(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// read returns the bytes at path and fails the test when it cannot read them.
func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

// wantRead fails unless path holds want.
func wantRead(t *testing.T, path, want string) {
	t.Helper()
	if got := read(t, path); got != want {
		t.Fatalf("%s holds %q, want %q", path, got, want)
	}
}

// entries names what dir holds, so a temp file left behind fails the test.
func entries(t *testing.T, dir string) []string {
	t.Helper()
	list, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read folder %s: %v", dir, err)
	}
	names := make([]string, 0, len(list))
	for _, entry := range list {
		names = append(names, entry.Name())
	}
	return names
}

// wantEntries fails unless dir holds exactly want, in order.
func wantEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	got := entries(t, dir)
	if len(got) != len(want) {
		t.Fatalf("%s holds %v, want %v", dir, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s holds %v, want %v", dir, got, want)
		}
	}
}

// wantMode fails unless path has mode. Windows has no such mode bits, so the
// check is skipped there.
func wantMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}
	if got := info.Mode().Perm(); got != mode {
		t.Fatalf("%s has mode %o, want %o", path, got, mode)
	}
}

// wantPrefix fails unless err's text starts with prefix.
func wantPrefix(t *testing.T, err error, prefix string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want one starting %q", prefix)
	}
	if got := err.Error(); len(got) < len(prefix) || got[:len(prefix)] != prefix {
		t.Fatalf("error = %q, want a prefix %q", got, prefix)
	}
}

func TestMoveCreatesOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")

	if err := Move([]byte("new\n"), out); err != nil {
		t.Fatalf("Move: %v", err)
	}
	wantRead(t, out, "new\n")
	info, err := os.Stat(out)
	if err != nil {
		t.Fatalf("stat %s: %v", out, err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("%s is not a regular file", out)
	}
	wantMode(t, out, 0o644)
	wantEntries(t, dir, "b.md")
}

func TestMoveReplacesInPlace(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	write(t, out, "old\n", 0o600)

	if err := Move([]byte("new\n"), out); err != nil {
		t.Fatalf("Move: %v", err)
	}
	wantRead(t, out, "new\n")
	wantMode(t, out, 0o644)
	wantEntries(t, dir, "b.md")
}

func TestMoveReplacesSymlinkNotTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.md")
	write(t, target, "target\n", 0o644)
	out := filepath.Join(dir, "b.md")
	if err := os.Symlink("target.md", out); err != nil {
		t.Skipf("no symlink here: %v", err)
	}

	if err := Move([]byte("new\n"), out); err != nil {
		t.Fatalf("Move: %v", err)
	}
	info, err := os.Lstat(out)
	if err != nil {
		t.Fatalf("lstat %s: %v", out, err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("%s is not a regular file after Move", out)
	}
	wantRead(t, out, "new\n")
	wantRead(t, target, "target\n")
	wantEntries(t, dir, "b.md", "target.md")
}

func TestMoveRenameErrorLeavesOutput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	if err := os.Mkdir(out, 0o700); err != nil {
		t.Fatalf("make %s: %v", out, err)
	}
	keep := filepath.Join(out, "keep.md")
	write(t, keep, "keep\n", 0o644)

	err := Move([]byte("new\n"), out)
	// The temp is made beside out and renamed over it: the error names both
	// paths, and the temp's own name carries the pattern of every Move.
	want := regexp.MustCompile(`^brief write: move the brief to ` + regexp.QuoteMeta(out) +
		`: rename ` + regexp.QuoteMeta(dir+string(os.PathSeparator)) +
		`\.b\.md\.brief-write-[0-9]+\.tmp ` + regexp.QuoteMeta(out) + `: .+$`)
	if err == nil {
		t.Fatalf("Move over a folder: no error")
	}
	if !want.MatchString(err.Error()) {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	wantRead(t, keep, "keep\n")
	wantEntries(t, dir, "b.md")
}

func TestMoveRefusesMissingFolder(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "gone", "b.md")

	err := Move([]byte("new\n"), out)
	wantPrefix(t, err, "brief write: move the brief to "+out+": open "+
		filepath.Join(dir, "gone")+string(os.PathSeparator)+".b.md.brief-write-")
	wantEntries(t, dir)
}

func TestMoveBareName(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// Every variable os.TempDir reads points nowhere, so a temp made through it
	// fails here and a temp made in "." does not. The three cover every
	// platform that runs this test.
	gone := filepath.Join(dir, "no-such")
	t.Setenv("TMPDIR", gone)
	t.Setenv("TMP", gone)
	t.Setenv("TEMP", gone)

	if err := Move([]byte("new\n"), "b.md"); err != nil {
		t.Fatalf("Move: %v", err)
	}
	wantRead(t, "b.md", "new\n")
	wantEntries(t, dir, "b.md")
}
