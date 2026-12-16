package lock

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home. The guard of
// internal/testenv asks for one TestMain per test directory.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// deadPID is a pid that no process holds on any machine this project runs on.
const deadPID = 1 << 30

// wantsErr fails unless err's text is exactly want.
func wantsErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %q", want)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

// refuses runs Take and returns its refusal. A Take that holds the lock instead
// releases it and fails.
func refuses(t *testing.T, out string) error {
	t.Helper()
	held, err := Take(out)
	if err != nil {
		return err
	}
	_ = held.Release()
	t.Fatalf("Take(%q) = a held lock, want a refusal", out)
	return nil
}

// holds runs Take and fails when it refuses. The lock is released at the end of
// the test.
func holds(t *testing.T, out string) *Lock {
	t.Helper()
	held, err := Take(out)
	if err != nil {
		t.Fatalf("Take(%q) = %v, want a held lock", out, err)
	}
	t.Cleanup(func() { _ = held.Release() })
	return held
}

// takeNoClean takes the lock of out and fails when it refuses, without
// releasing it at the end: a test that rewrites the lock file owns its fate.
func takeNoClean(t *testing.T, out string) *Lock {
	t.Helper()
	held, err := Take(out)
	if err != nil {
		t.Fatalf("Take(%q) = %v, want a held lock", out, err)
	}
	return held
}

// writeText replaces path with body, so a test can play the writer of a lock
// file that another call left.
func writeText(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("WriteFile(%q): %v", path, err)
	}
}

// wantsText fails unless path holds want.
func wantsText(t *testing.T, path, want string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q): %v", path, err)
	}
	if string(body) != want {
		t.Fatalf("%s = %q, want %q", path, body, want)
	}
}

// wantsFolderHolds fails unless dir holds exactly the names, sorted.
func wantsFolderHolds(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir(%q): %v", dir, err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) {
		t.Fatalf("%s holds %q, want %q", dir, got, want)
	}
}

// overCapLock returns a lock line of maxOwnerBytes+1 bytes: the pid, a space, a
// task id padded with '1' and a newline. The pid is the caller's, so a read
// without the cap would take it for a live owner.
func overCapLock(pid int) string {
	line := fmt.Sprintf("%d T-1", pid)
	return line + strings.Repeat("1", maxOwnerBytes-len(line)) + "\n"
}

func TestLockHoldsAndRefusesSecond(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	pid := os.Getpid()
	holds(t, out)
	wantsText(t, path, fmt.Sprintf("%d \n", pid))
	wantsFolderHolds(t, dir, filepath.Base(path))

	wantsErr(t, refuses(t, out), fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)", out, path, pid))
	wantsText(t, path, fmt.Sprintf("%d \n", pid))
	wantsFolderHolds(t, dir, filepath.Base(path))

	t.Run("path as given", func(t *testing.T) {
		t.Chdir(t.TempDir())
		first := holds(t, "./b.md")
		want := fmt.Sprintf("brief write: another call is writing ./b.md (lock ./b.md%s held by pid %d)", suffix, pid)
		wantsErr(t, refuses(t, "./b.md"), want)
		if err := first.Release(); err != nil {
			t.Fatalf("Release = %v, want nil", err)
		}
	})
}

func TestLockFileMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("windows reports no unix file mode")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	holds(t, out)
	info, err := os.Stat(out + suffix)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if mode := info.Mode().Perm(); mode != 0o600 {
		t.Fatalf("lock mode = %o, want 0600", mode)
	}
}

func TestLockReleaseLetsThirdTake(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix

	first := holds(t, out)
	if err := first.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)

	third, err := Take(out)
	if err != nil {
		t.Fatalf("Take after Release = %v, want a held lock", err)
	}
	wantsText(t, path, fmt.Sprintf("%d \n", os.Getpid()))
	if err := third.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)
}

func TestLockRefusesForeignOwner(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	pid := os.Getpid()
	foreign := pid + 1
	body := fmt.Sprintf("%d T-1\n", foreign)

	held := takeNoClean(t, out)
	writeText(t, path, body)

	want := fmt.Sprintf("brief write: lock %s is held by pid %d, not by this call (pid %d)", path, foreign, pid)
	wantsErr(t, held.Release(), want)
	wantsText(t, path, body)
}

func TestLockRefusesUnreadableOwner(t *testing.T) {
	pid := os.Getpid()
	foreign := pid + 1
	tests := []struct {
		name string
		body string
	}{
		{"no pid nor task", "garbage"},
		{"no newline", fmt.Sprintf("%d T-1", foreign)},
		{"zero pid", "0 T-1\n"},
		{"two records", fmt.Sprintf("%d T-1\nx\n", foreign)},
		{"over the cap", overCapLock(pid)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out := filepath.Join(dir, "b.md")
			path := out + suffix

			held := takeNoClean(t, out)
			writeText(t, path, tc.body)

			want := fmt.Sprintf("brief write: lock %s has no readable owner, not this call (pid %d)", path, pid)
			wantsErr(t, held.Release(), want)
			wantsText(t, path, tc.body)
		})
	}
}

func TestLockReportsFSError(t *testing.T) {
	dir := t.TempDir()
	gone := filepath.Join(dir, "gone")
	out := filepath.Join(gone, "b.md")
	path := out + suffix

	pattern := "^" + regexp.QuoteMeta("brief write: lock "+path+": open "+gone+string(filepath.Separator)+".b.md"+suffix+".") + `\d+\.tmp: `
	err := refuses(t, out)
	if !regexp.MustCompile(pattern).MatchString(err.Error()) {
		t.Fatalf("error = %q, want a match of %q", err, pattern)
	}

	t.Run("lock gone before Release", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "b.md")
		path := out + suffix
		held := takeNoClean(t, out)
		if err := os.Remove(path); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		err := held.Release()
		if err == nil {
			t.Fatalf("Release = nil, want the lock's filesystem text")
		}
		if prefix := "brief write: lock " + path + ": "; !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("error = %q, want the prefix %q", err, prefix)
		}
	})
}

func TestLockProcessAlive(t *testing.T) {
	if pid := os.Getpid(); !processAlive(pid) {
		t.Fatalf("processAlive(%d) = false, want true for this process", pid)
	}
	for _, pid := range []int{0, -1} {
		if processAlive(pid) {
			t.Fatalf("processAlive(%d) = true, want false", pid)
		}
	}
	if !probesPids {
		t.Log("this platform cannot probe a pid, so the dead-pid case is not checked")
		return
	}
	if processAlive(deadPID) {
		t.Fatalf("processAlive(%d) = true, want false for an unused pid", deadPID)
	}
}

func TestLockRefusesStaleLock(t *testing.T) {
	pid := os.Getpid()
	tests := []struct {
		name      string
		body      string
		needsPids bool
	}{
		{name: "dead pid", body: fmt.Sprintf("%d T-9\n", deadPID), needsPids: true},
		{name: "no pid nor task", body: "garbage"},
		{name: "empty file", body: ""},
		{name: "dead pid and a second record", body: fmt.Sprintf("%d T-9\nx\n", deadPID)},
		{name: "live pid and a second record", body: fmt.Sprintf("%d T-9\nx\n", pid)},
		{name: "over the cap", body: overCapLock(pid)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.needsPids && !probesPids {
				t.Skip("this platform cannot tell a dead pid from a live one")
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "b.md")
			path := out + suffix
			writeText(t, path, tc.body)

			want := fmt.Sprintf("brief write: lock %s has no live owner; remove it if no brief write is running", path)
			wantsErr(t, refuses(t, out), want)
			wantsText(t, path, tc.body)
			wantsFolderHolds(t, dir, filepath.Base(path))
		})
	}

	t.Run("dangling symlink", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "b.md")
		path := out + suffix
		const target = "missing.md"
		if err := os.Symlink(target, path); err != nil {
			t.Skipf("os.Symlink: %v", err)
		}

		want := fmt.Sprintf("brief write: lock %s has no live owner; remove it if no brief write is running", path)
		wantsErr(t, refuses(t, out), want)
		got, err := os.Readlink(path)
		if err != nil {
			t.Fatalf("Readlink: %v", err)
		}
		if got != target {
			t.Fatalf("link target = %q, want %q", got, target)
		}
		wantsFolderHolds(t, dir, filepath.Base(path))
	})
}

func TestLockRefusesSecondRelease(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix

	a := takeNoClean(t, out)
	if err := a.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	b := takeNoClean(t, out)

	wantsErr(t, a.Release(), fmt.Sprintf("brief write: lock %s was already released by this call", path))
	wantsText(t, path, fmt.Sprintf("%d \n", os.Getpid()))

	if err := b.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)
}

func TestLockTempInRawParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the read-only folder and the raw parent are a unix case")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes into a read-only folder, so the case proves nothing")
	}
	dir := t.TempDir()
	sub := filepath.Join(dir, "real", "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Symlink(sub, filepath.Join(dir, "link")); err != nil {
		t.Skipf("os.Symlink: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatalf("Chmod: %v", err)
	}

	// The kernel resolves link/.. through the symlink to dir/real, while
	// filepath.Dir would clean it to dir and put the temp file there.
	out := dir + "/link/../b.md"
	held, err := Take(out)
	if err != nil {
		t.Fatalf("Take(%q) = %v, want a held lock", out, err)
	}

	real := filepath.Join(dir, "real")
	wantsFolderHolds(t, real, "b.md"+suffix, "sub")
	lockPath := filepath.Join(real, "b.md"+suffix)
	wantsText(t, lockPath, fmt.Sprintf("%d \n", os.Getpid()))
	if err := held.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, real, "sub")
}
