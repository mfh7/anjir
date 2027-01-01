//go:build windows

package permcheck

import (
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func shortBase(t *testing.T, path string) string {
	t.Helper()
	long, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]uint16, 1024)
	n, err := syscall.GetShortPathName(long, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 {
		t.Skipf("no short name for %s: %v", path, err)
	}
	base := filepath.Base(syscall.UTF16ToString(buf[:n]))
	if strings.EqualFold(base, filepath.Base(path)) {
		t.Skipf("the disk gives no short name for %s", path)
	}
	return base
}

func TestCheckWindowsPaths(t *testing.T) {
	tr := newTree(t)
	out := filepath.Join(tr.out, "file.txt")
	outSlash := filepath.ToSlash(out)
	rooted := "/" + strings.ToLower(outSlash[:1]) + outSlash[2:]
	if err := Check("cat "+rooted, testAllow, tr.p("")); err == nil || !strings.Contains(err.Error(), `a path starting with "/" or "\" is refused on Windows`) {
		t.Errorf("Check(cat %s) = %v, want a rooted refusal", rooted, err)
	}
	if err := Check("cat "+outSlash, testAllow, tr.p("")); err == nil || !strings.Contains(err.Error(), "outside the repository") {
		t.Errorf("Check(cat %s) = %v, want a refusal outside the repository", outSlash, err)
	}
	ok := filepath.Join(tr.wt, "ok.txt")
	okSlash := filepath.ToSlash(ok)
	if err := Check("cat "+okSlash, testAllow, tr.p("")); err != nil {
		t.Errorf("Check(cat %s) = %v, want nil", okSlash, err)
	}
	if err := Check("cat '"+ok+"'", testAllow, tr.p("")); err != nil {
		t.Errorf("Check(cat '%s') = %v, want nil", ok, err)
	}
	if err := Check("cat C:secret", testAllow, tr.p("")); err == nil || !strings.Contains(err.Error(), "drive letter") {
		t.Errorf("Check(cat C:secret) = %v, want a drive letter refusal", err)
	}
	for _, cwd := range []string{"", "sub"} {
		if err := Check("go test './...'", testAllow, tr.p(cwd)); err != nil {
			t.Errorf("Check(go test './...') in %q = %v, want nil", cwd, err)
		}
	}
	t.Run("short name", func(t *testing.T) {
		base := shortBase(t, filepath.Join(tr.wt, ".git"))
		if err := Check("cat "+base+"/config", testAllow, tr.p("")); err == nil || !strings.Contains(err.Error(), "below .git") {
			t.Errorf("Check(cat %s/config) = %v, want a refusal below .git", base, err)
		}
	})
}

func TestCheckWindowsJunction(t *testing.T) {
	tr := newTree(t)
	jct := filepath.Join(tr.wt, "jct")
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", jct, tr.out).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J %s %s: %v\n%s", jct, tr.out, err, out)
	}
	for _, tc := range []struct {
		name, command, cwd, want string
	}{
		{"ls junction", "ls jct", "", "through a junction or other reparse point"},
		// EvalSymlinks refuses a path that goes on behind a junction (ENOTDIR).
		{"cat through junction", "cat jct/file.txt", "", "link cannot be resolved"},
		{"go test wildcard through junction", "go test './jct/...'", "", "through a junction or other reparse point"},
		{"working folder junction", "ls", "jct", "passes through a junction or other reparse point"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := Check(tc.command, testAllow, tr.p(tc.cwd))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Check(%q) in %q = %v, want %q", tc.command, tc.cwd, err, tc.want)
			}
		})
	}
	if err := Check("ls sub", testAllow, tr.p("")); err != nil {
		t.Errorf("Check(ls sub) = %v, want nil", err)
	}
}
