// Package testenv builds the environment of every child process a test starts.
// A child of a test is not a test binary, so testing.Testing is false there and
// the guard of the production code cannot see it; this package hands it a fake
// herdr, a temp home and a temp socket, and marks it with ANJIR_UNDER_TEST=1 so
// the production guard refuses the real herdr and every ledger outside the temp
// directory even when a test forgot the rest. It is a test helper: only
// *_test.go files import it, never production code.
package testenv

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// UnderTest is the variable that marks a child process started by a test. The
// anjir2 binary honours it exactly like testing.Testing: it refuses the real
// herdr and any ledger or repository outside os.TempDir().
const UnderTest = "ANJIR_UNDER_TEST"

// Quote returns s as a JSON string with its quotes, also valid as a TOML basic
// string, so tests can put a Windows path into JSON or TOML text.
func Quote(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// PiSessionDirName returns pi's session folder name for cwd without calling the
// product's rule, so tests still check it.
func PiSessionDirName(cwd string) string {
	if strings.HasPrefix(cwd, "/") || strings.HasPrefix(cwd, "\\") {
		cwd = cwd[1:]
	}
	name := strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(cwd)
	return "--" + name + "--"
}

// fakeHerdr is the script a child finds first on its PATH. A child that does
// run the herdr CLI runs this and fails, so no test can reach a live herdr.
const fakeHerdr = "#!/bin/sh\necho \"testenv: refusing to run the herdr CLI from a test: $*\" >&2\nexit 1\n"

// TempDir makes the temp directory of t, and of every child it starts, a folder
// of its own: it sets TMPDIR (and TMP and TEMP, which os.TempDir reads on
// Windows) to the root that t.TempDir puts every folder of the test under, and
// the variables are restored when the test ends. Production code creates its
// scratch folders under os.TempDir(), so a test that reaches them calls this
// first; otherwise the folders pile up in the real temp directory. Repositories
// made later with t.TempDir stay inside the new temp directory, which the
// guards of the binary require. The test must not run in parallel (t.Setenv
// forbids it). It returns the root.
func TempDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Dir(t.TempDir())
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	return dir
}

// Home makes dir the home of t: it sets HOME and USERPROFILE, which
// os.UserHomeDir reads on Windows, and restores both when the test ends. An
// empty dir means no home, so os.UserHomeDir fails. The test must not run in
// parallel (t.Setenv forbids it).
func Home(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}

// Env returns the environment for a child process started by t: HOME and
// USERPROFILE point to the same temp directory, HERDR_SOCKET_PATH points into a
// temp directory, the herdr on PATH is a fake
// script, HERDR_PANE_ID is emptied, every other HERDR_* variable is removed,
// and ANJIR_UNDER_TEST is 1. The calling test's own environment is left alone;
// a child gets this list through exec.Cmd.Env.
//
// Pass the repository (or worktree) the child works in; Env fails the test
// when it is not inside os.TempDir(), since the child must not write the real
// repository either.
func Env(t *testing.T, roots ...string) []string {
	t.Helper()
	for _, root := range roots {
		if !insideTemp(t, root) {
			t.Fatalf("testenv: %s is outside the temp directory; a test child must not use it", root)
		}
	}
	dir := t.TempDir()
	home := filepath.Join(dir, "home")
	bin := filepath.Join(dir, "bin")
	for _, d := range []string{home, bin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("testenv: %v", err)
		}
	}
	if err := os.WriteFile(filepath.Join(bin, "herdr"), []byte(fakeHerdr), 0o755); err != nil {
		t.Fatalf("testenv: %v", err)
	}
	// Every other HERDR_* marker (a herdr session, a pane) is dropped rather
	// than emptied: a child must not think it runs inside a herdr pane.
	// The Go caches stay the real ones: with a temp HOME a child would build
	// its own cache (hundreds of megabytes) and its own module cache per test.
	cache, modcache := GoCaches()
	env := make([]string, 0, len(os.Environ())+8)
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "HERDR_") || name == "HOME" || name == "USERPROFILE" || name == "PATH" || name == UnderTest || name == "GOCACHE" || name == "GOMODCACHE" {
			continue
		}
		env = append(env, kv)
	}
	env = append(env,
		"HOME="+home,
		"USERPROFILE="+home,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"HERDR_SOCKET_PATH="+filepath.Join(dir, "herdr.sock"),
		"HERDR_PANE_ID=",
		UnderTest+"=1",
	)
	if cache != "" {
		env = append(env, "GOCACHE="+cache)
	}
	if modcache != "" {
		env = append(env, "GOMODCACHE="+modcache)
	}
	return env
}

// GoCaches returns the Go build cache and the module cache of the real user,
// the values `go env` reports for the parent process: GOCACHE and GOMODCACHE
// from the environment when set, else the defaults computed from the real home
// (os.UserCacheDir()/go-build, and the first GOPATH entry, or <home>/go, with
// pkg/mod). An empty string means the value could not be computed.
func GoCaches() (cache, modcache string) {
	cache = os.Getenv("GOCACHE")
	if cache == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			cache = filepath.Join(dir, "go-build")
		}
	}
	modcache = os.Getenv("GOMODCACHE")
	if modcache == "" {
		gopath := ""
		if list := filepath.SplitList(os.Getenv("GOPATH")); len(list) > 0 && list[0] != "" {
			gopath = list[0]
		} else if home, err := os.UserHomeDir(); err == nil {
			gopath = filepath.Join(home, "go")
		}
		if gopath != "" {
			modcache = filepath.Join(gopath, "pkg", "mod")
		}
	}
	return cache, modcache
}

// insideTemp reports whether path is inside the system temp directory with the
// symlinks of both sides resolved.
func insideTemp(t *testing.T, path string) bool {
	t.Helper()
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("testenv: temp dir: %v", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("testenv: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	}
	rel, err := filepath.Rel(temp, abs)
	if err != nil {
		t.Fatalf("testenv: %v", err)
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// MainRepo returns the root of the main checkout of the repository that holds
// the current directory (the worktree's parent repository), as a string. It
// reads git only; it never opens or writes anything under that path.
func MainRepo(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--git-common-dir").Output()
	if err != nil {
		t.Skipf("not in a git repository: %v", err)
	}
	common := strings.TrimSpace(string(out))
	if !filepath.IsAbs(common) {
		wd, err := os.Getwd()
		if err != nil {
			t.Fatalf("testenv: %v", err)
		}
		common = filepath.Join(wd, common)
	}
	return filepath.Dir(filepath.Clean(common))
}

// outsideBase is the name OutsideTemp returns at the filesystem root, or on
// Windows at the root of the drive of the temp directory.
const outsideBase = "anjir2-test-outside-temp"

// outsideName is the fixed path OutsideTemp returns on systems whose paths
// have no drive letter. It is a name at the filesystem root, which is outside
// the temp directory on every system the tests run on.
const outsideName = "/" + outsideBase

// OutsideTemp returns an absolute path that is outside os.TempDir() in every
// checkout and that nothing creates. A test that needs "a path outside the temp
// directory" uses it instead of the main checkout: a copy of the repository
// made under the temp directory has its main checkout inside the temp
// directory, so the guard would allow it. It opens, creates and writes
// nothing. On Windows the path is outsideBase at the root of the drive of the
// resolved temp directory. It skips the test when the temp directory resolves
// to the filesystem root or, on Windows, the root of its drive (nothing is
// outside it then), or when the path already exists, so a test never finds a
// real folder there.
func OutsideTemp(t *testing.T) string {
	t.Helper()
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("testenv: temp dir: %v", err)
	}
	root := string(filepath.Separator)
	outside := outsideName
	if runtime.GOOS == "windows" {
		root = filepath.VolumeName(temp) + string(filepath.Separator)
		outside = filepath.Join(root, outsideBase)
	}
	if filepath.Clean(temp) == filepath.Clean(root) {
		t.Skipf("testenv: the temp directory is %s, so no path is outside it", root)
	}
	if _, err := os.Lstat(outside); err == nil {
		t.Skipf("testenv: %s already exists; a test must not use it", outside)
	}
	return outside
}

// Bin builds the anjir2 command into a temp directory and returns its path. It
// is the only way a test may get the binary, so the scan in internal/depcheck
// can insist that every child it starts carries the environment Env returns.
func Bin(t *testing.T) string {
	t.Helper()
	name := "anjir2"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	bin := filepath.Join(t.TempDir(), name)
	out, err := exec.Command("go", "build", "-o", bin, "github.com/mfh7/anjir/v2/cmd/anjir2").CombinedOutput()
	if err != nil {
		t.Fatalf("go build anjir2: %v\n%s", err, out)
	}
	return bin
}

// Command returns an exec.Cmd for the anjir2 binary bin, running in root, with
// the environment Env returns. Every exec of the binary from a test goes
// through it.
func Command(t *testing.T, bin, root string, args ...string) *exec.Cmd {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	cmd.Env = Env(t, root)
	return cmd
}

// BareCommand returns an exec.Cmd for bin with exactly env and no helper
// environment. It exists for the one test that proves a child which does NOT
// get Env still fails closed thanks to ANJIR_UNDER_TEST=1. Every other test
// must use Command: this one leaves the child without a fake herdr or a temp
// repository, so only the fail-closed proof may call it (the scan in
// internal/depcheck rejects it anywhere else).
func BareCommand(bin, root string, env []string, args ...string) *exec.Cmd {
	cmd := exec.Command(bin, args...)
	cmd.Dir = root
	cmd.Env = env
	return cmd
}
