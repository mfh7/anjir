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

// wantsMode fails unless path has the unix permission bits want.
func wantsMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat(%q): %v", path, err)
	}
	if mode := info.Mode().Perm(); mode != want {
		t.Fatalf("%s mode = %o, want %o", path, mode, want)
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
	held := holds(t, out)
	wantsMode(t, out+suffix, 0o600)
	if err := held.SetTask("T-7"); err != nil {
		t.Fatalf("SetTask = %v, want nil", err)
	}
	wantsMode(t, out+suffix, 0o600)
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
	pid := os.Getpid()
	foreign := pid + 1

	t.Run("foreign pid", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "b.md")
		path := out + suffix
		body := fmt.Sprintf("%d T-1\n", foreign)

		held := takeNoClean(t, out)
		writeText(t, path, body)

		want := fmt.Sprintf("brief write: lock %s is held by pid %d, not by this call (pid %d)", path, foreign, pid)
		wantsErr(t, held.SetTask("T-7"), want)
		wantsText(t, path, body)
		wantsErr(t, held.Release(), want)
		wantsText(t, path, body)
	})

	t.Run("another task", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "b.md")
		path := out + suffix

		held := takeNoClean(t, out)
		if err := held.SetTask("T-7"); err != nil {
			t.Fatalf("SetTask = %v, want nil", err)
		}
		body := fmt.Sprintf("%d T-8\n", pid)
		writeText(t, path, body)

		wantsErr(t, held.Release(), fmt.Sprintf("brief write: lock %s is held by pid %d, not by this call (pid %d)", path, pid, pid))
		wantsText(t, path, body)
	})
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
			wantsErr(t, held.SetTask("T-7"), want)
			wantsText(t, path, tc.body)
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

	t.Run("lock gone before SetTask and Release", func(t *testing.T) {
		dir := t.TempDir()
		out := filepath.Join(dir, "b.md")
		path := out + suffix
		held := takeNoClean(t, out)
		if err := os.Remove(path); err != nil {
			t.Fatalf("Remove: %v", err)
		}
		prefix := "brief write: lock " + path + ": "
		err := held.SetTask("T-7")
		if err == nil {
			t.Fatalf("SetTask = nil, want the lock's filesystem text")
		}
		if !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("SetTask error = %q, want the prefix %q", err, prefix)
		}
		wantsFolderHolds(t, dir)

		err = held.Release()
		if err == nil {
			t.Fatalf("Release = nil, want the lock's filesystem text")
		}
		if !strings.HasPrefix(err.Error(), prefix) {
			t.Fatalf("Release error = %q, want the prefix %q", err, prefix)
		}
		wantsFolderHolds(t, dir)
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

func TestLockTakesOverStaleOnce(t *testing.T) {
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

			held, err := Take(out)
			if err != nil {
				t.Fatalf("Take(%q) = %v, want a held lock", out, err)
			}
			wantsText(t, path, fmt.Sprintf("%d \n", pid))
			wantsFolderHolds(t, dir, filepath.Base(path))
			if err := held.Release(); err != nil {
				t.Fatalf("Release = %v, want nil", err)
			}
			wantsFolderHolds(t, dir)
		})
	}
}

func TestLockTakesOverDanglingSymlink(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	const target = "missing.md"
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("os.Symlink: %v", err)
	}

	held, err := Take(out)
	if err != nil {
		t.Fatalf("Take(%q) = %v, want a held lock", out, err)
	}
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat(%q): %v", path, err)
	}
	if !info.Mode().IsRegular() {
		t.Fatalf("%s is not a regular file after takeover, mode = %v", path, info.Mode())
	}
	wantsText(t, path, fmt.Sprintf("%d \n", os.Getpid()))
	wantsFolderHolds(t, dir, filepath.Base(path))
	if err := held.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)
}

func TestLockRefusesUnfinishedTakeover(t *testing.T) {
	tests := []struct {
		name      string
		guard     string
		needsPids bool
	}{
		{name: "dead pid guard", guard: fmt.Sprintf("%d \n", deadPID), needsPids: true},
		{name: "unreadable guard", guard: "garbage"},
		{name: "empty guard", guard: ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.needsPids && !probesPids {
				t.Skip("this platform cannot tell a dead pid from a live one")
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "b.md")
			path := out + suffix
			guard := path + ".takeover"
			writeText(t, path, "garbage")
			writeText(t, guard, tc.guard)

			want := fmt.Sprintf("brief write: a takeover of lock %s did not finish (%s exists); remove both files if no brief write is running", path, guard)
			wantsErr(t, refuses(t, out), want)
			wantsText(t, path, "garbage")
			wantsText(t, guard, tc.guard)
			wantsFolderHolds(t, dir, filepath.Base(path), filepath.Base(guard))
		})
	}
}

func TestLockRefusesLiveTakeover(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	guard := path + ".takeover"
	pid := os.Getpid()
	writeText(t, path, "garbage")
	writeText(t, guard, fmt.Sprintf("%d \n", pid))

	want := fmt.Sprintf("brief write: another call is taking over lock %s (guard %s held by pid %d)", path, guard, pid)
	wantsErr(t, refuses(t, out), want)
	wantsText(t, path, "garbage")
	wantsText(t, guard, fmt.Sprintf("%d \n", pid))
	wantsFolderHolds(t, dir, filepath.Base(path), filepath.Base(guard))
}

func TestLockTakeoverSeesChangedLine(t *testing.T) {
	foreign := os.Getpid() + 1
	tests := []struct {
		name    string
		rewrite string
		want    func(out, path string) string
	}{
		{
			name:    "readable line with another pid",
			rewrite: fmt.Sprintf("%d T-1\n", foreign),
			want: func(out, path string) string {
				return fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)", out, path, foreign)
			},
		},
		{
			name:    "unreadable line",
			rewrite: "other garbage",
			want: func(out, path string) string {
				return fmt.Sprintf("brief write: another call is writing %s (lock %s has no readable owner)", out, path)
			},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if !probesPids {
				t.Skip("this platform cannot tell a dead pid from a live one")
			}
			dir := t.TempDir()
			out := filepath.Join(dir, "b.md")
			path := out + suffix
			writeText(t, path, fmt.Sprintf("%d T-9\n", deadPID))

			old := afterGuard
			t.Cleanup(func() { afterGuard = old })
			afterGuard = func() { writeText(t, path, tc.rewrite) }

			wantsErr(t, refuses(t, out), tc.want(out, path))
			wantsText(t, path, tc.rewrite)
			wantsFolderHolds(t, dir, filepath.Base(path))
		})
	}
}

func TestLockTakeoverRechecksLiveness(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	foreign := os.Getpid() + 1
	writeText(t, path, fmt.Sprintf("%d T-9\n", foreign))

	var calls []int
	oldAlive := alive
	t.Cleanup(func() { alive = oldAlive })
	alive = func(pid int) bool {
		calls = append(calls, pid)
		return len(calls) > 1
	}

	want := fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)", out, path, foreign)
	wantsErr(t, refuses(t, out), want)
	if !slices.Equal(calls, []int{foreign, foreign}) {
		t.Fatalf("alive calls = %v, want %v", calls, []int{foreign, foreign})
	}
	wantsText(t, path, fmt.Sprintf("%d T-9\n", foreign))
	wantsFolderHolds(t, dir, filepath.Base(path))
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

	realDir := filepath.Join(dir, "real")
	wantsFolderHolds(t, realDir, "b.md"+suffix, "sub")
	lockPath := filepath.Join(realDir, "b.md"+suffix)
	wantsText(t, lockPath, fmt.Sprintf("%d \n", os.Getpid()))
	if err := held.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, realDir, "sub")
}

func TestLockSetTaskWritesID(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	pid := os.Getpid()

	held := takeNoClean(t, out)
	before, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("Lstat: %v", err)
	}
	if err := held.SetTask("T-7"); err != nil {
		t.Fatalf("SetTask = %v, want nil", err)
	}
	wantsText(t, path, fmt.Sprintf("%d T-7\n", pid))
	wantsFolderHolds(t, dir, filepath.Base(path))
	if runtime.GOOS != "windows" {
		after, err := os.Lstat(path)
		if err != nil {
			t.Fatalf("Lstat after SetTask: %v", err)
		}
		if os.SameFile(before, after) {
			t.Fatalf("SetTask rewrote %s in place, want a new file from the rename", path)
		}
	}

	if err := held.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)

	later := takeNoClean(t, out)
	wantsErr(t, held.SetTask("T-8"), fmt.Sprintf("brief write: lock %s was already released by this call", path))
	wantsText(t, path, fmt.Sprintf("%d \n", pid))
	if err := later.Release(); err != nil {
		t.Fatalf("Release = %v, want nil", err)
	}
	wantsFolderHolds(t, dir)
}

func TestLockRefusesBadTaskID(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "b.md")
	path := out + suffix
	pid := os.Getpid()

	held := takeNoClean(t, out)
	t.Cleanup(func() { _ = held.Release() })

	bad := []string{"", "T 7", "T-7\nx", "T-" + strings.Repeat("7", 298)}
	for _, id := range bad {
		wantsErr(t, held.SetTask(id), fmt.Sprintf("brief write: task id %q cannot go in lock %s", id, path))
		wantsText(t, path, fmt.Sprintf("%d \n", pid))
		wantsFolderHolds(t, dir, filepath.Base(path))
	}

	// The id is checked before the owner, so a bad id on a lock this call does
	// not hold answers with the task-id text, not the mismatch text.
	body := fmt.Sprintf("%d T-1\n", pid+1)
	writeText(t, path, body)
	wantsErr(t, held.SetTask(""), fmt.Sprintf("brief write: task id %q cannot go in lock %s", "", path))
	wantsText(t, path, body)
}
