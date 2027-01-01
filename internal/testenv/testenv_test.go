package testenv

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

func TestQuoteReadsBackFromJSONAndTOML(t *testing.T) {
	for _, s := range []string{
		`C:\Users\u\app`,
		`/Users/u/a "quoted" path`,
		"/Users/u/my_app",
	} {
		q := Quote(s)
		var fromJSON string
		if err := json.Unmarshal([]byte(q), &fromJSON); err != nil {
			t.Errorf("json.Unmarshal(%s): %v", q, err)
		} else if fromJSON != s {
			t.Errorf("JSON read back %q, want %q", fromJSON, s)
		}
		var fromTOML struct {
			Value string
		}
		if _, err := toml.Decode("value = "+q, &fromTOML); err != nil {
			t.Errorf("toml.Decode(value = %s): %v", q, err)
		} else if fromTOML.Value != s {
			t.Errorf("TOML read back %q, want %q", fromTOML.Value, s)
		}
	}
}

func TestPiSessionDirName(t *testing.T) {
	for _, tc := range []struct {
		cwd, want string
	}{
		{`C:\Users\u\app`, "--C--Users-u-app--"},
		{"/Users/u/my_app", "--Users-u-my_app--"},
	} {
		if got := PiSessionDirName(tc.cwd); got != tc.want {
			t.Errorf("PiSessionDirName(%q) = %q, want %q", tc.cwd, got, tc.want)
		}
	}
}

// envMap turns an environment list into a map, failing on a duplicate name: a
// child must get one value per variable.
func envMap(t *testing.T, env []string) map[string]string {
	t.Helper()
	m := make(map[string]string, len(env))
	for _, kv := range env {
		name, value, ok := strings.Cut(kv, "=")
		if !ok {
			t.Fatalf("environment entry %q has no =", kv)
		}
		if _, dup := m[name]; dup {
			t.Fatalf("environment name %q appears twice", name)
		}
		m[name] = value
	}
	return m
}

// TestEnvSetsEveryVariable pins the whole environment a child of a test gets:
// a temp home, a fake herdr first on PATH, a temp socket, no pane and no
// session, and the ANJIR_UNDER_TEST mark.
func TestEnvSetsEveryVariable(t *testing.T) {
	t.Setenv("HERDR_SESSION", "real-session")
	repo := t.TempDir()
	m := envMap(t, Env(t, repo))

	if m[UnderTest] != "1" {
		t.Errorf("%s = %q, want 1", UnderTest, m[UnderTest])
	}
	if home := m["HOME"]; !under(t, home) || home == os.Getenv("HOME") {
		t.Errorf("HOME = %q, want a temp directory that is not the real home %q", home, os.Getenv("HOME"))
	}
	if up := m["USERPROFILE"]; up != m["HOME"] || !under(t, up) {
		t.Errorf("USERPROFILE = %q, want the same temp home as HOME %q", up, m["HOME"])
	}
	if sock := m["HERDR_SOCKET_PATH"]; !under(t, sock) {
		t.Errorf("HERDR_SOCKET_PATH = %q, want a temp path", sock)
	}
	if v, ok := m["HERDR_PANE_ID"]; !ok || v != "" {
		t.Errorf("HERDR_PANE_ID = %q (set %v), want it emptied", v, ok)
	}
	for name := range m {
		if strings.HasPrefix(name, "HERDR_") && name != "HERDR_SOCKET_PATH" && name != "HERDR_PANE_ID" {
			t.Errorf("%s survived the helper; a child must not look like it runs in a herdr pane", name)
		}
	}
	first, _, _ := strings.Cut(m["PATH"], string(os.PathListSeparator))
	fake := filepath.Join(first, "herdr")
	data, err := os.ReadFile(fake)
	if err != nil {
		t.Fatalf("the first PATH entry has no fake herdr: %v", err)
	}
	if !strings.Contains(string(data), "refusing to run the herdr CLI from a test") {
		t.Fatalf("the herdr on PATH is not the fake: %s", data)
	}
	if !under(t, first) {
		t.Errorf("the fake herdr lives outside the temp directory: %q", first)
	}
}

// TestEnvKeepsTheRealGoCaches pins the Go caches of a child: GOCACHE and
// GOMODCACHE are the values `go env` reports for the real user, while HOME is
// still a temp directory, so a child with a temp home never builds its own cache.
func TestEnvKeepsTheRealGoCaches(t *testing.T) {
	out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
	if err != nil {
		t.Skipf("go env is not available: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		t.Fatalf("go env GOCACHE GOMODCACHE printed %q", out)
	}
	m := envMap(t, Env(t, t.TempDir()))
	if m["GOCACHE"] != lines[0] {
		t.Errorf("GOCACHE = %q, want the real %q", m["GOCACHE"], lines[0])
	}
	if m["GOMODCACHE"] != lines[1] {
		t.Errorf("GOMODCACHE = %q, want the real %q", m["GOMODCACHE"], lines[1])
	}
	if home := m["HOME"]; !under(t, home) || home == os.Getenv("HOME") {
		t.Errorf("HOME = %q, want a temp directory that is not the real home", home)
	}
}

// under reports whether path is inside os.TempDir(), with symlinks resolved on
// both sides (macOS: /var is /private/var).
func under(t *testing.T, path string) bool {
	t.Helper()
	temp, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		// The path may not exist yet (a socket): resolve its directory.
		dir, base := filepath.Split(path)
		parent, perr := filepath.EvalSymlinks(filepath.Clean(dir))
		if perr != nil {
			parent, perr = filepath.Abs(filepath.Clean(dir))
		}
		if perr != nil {
			t.Fatalf("abs: %v", perr)
		}
		resolved = filepath.Join(parent, base)
	}
	rel, err := filepath.Rel(temp, resolved)
	if err != nil {
		t.Fatalf("rel: %v", err)
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// gitRepo returns a new git repository in a temp directory.
func gitRepo(t *testing.T, dir string) string {
	t.Helper()
	if err := exec.Command("git", "-C", dir, "init", "-b", "main").Run(); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	return dir
}

// childEnv is the environment of a child that deliberately does NOT use the
// helper: only the mark, a temp home, the PATH and the process's temp folder
// (TMPDIR, and TMP and TEMP on Windows). Everything the helper adds beyond the
// mark is missing, which is the fail-closed case.
func childEnv(t *testing.T, path string) []string {
	t.Helper()
	home := t.TempDir()
	return []string{
		UnderTest + "=1",
		"HOME=" + home,
		"USERPROFILE=" + home,
		"PATH=" + path,
		"TMPDIR=" + os.Getenv("TMPDIR"),
		"TMP=" + os.Getenv("TMP"),
		"TEMP=" + os.Getenv("TEMP"),
	}
}

// TestChildWithOnlyTheMarkRefusesTheRealHerdr starts the built binary without
// the helper, with a herdr on PATH that would record that it ran: the child
// must refuse before execing it.
func TestChildWithOnlyTheMarkRefusesTheRealHerdr(t *testing.T) {
	bin := Bin(t)
	repo := gitRepo(t, t.TempDir())
	id := seedDoneRun(t, repo, "pane-1")

	marker := filepath.Join(t.TempDir(), "herdr-ran")
	fakeDir := t.TempDir()
	script := "#!/bin/sh\necho ran > " + marker + "\nexit 1\n"
	if err := os.WriteFile(filepath.Join(fakeDir, "herdr"), []byte(script), 0o755); err != nil {
		t.Fatalf("fake herdr: %v", err)
	}

	cmd := BareCommand(bin, repo, childEnv(t, fakeDir+string(os.PathListSeparator)+os.Getenv("PATH")), "clean", id)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("clean succeeded; want the real-herdr refusal\n%s", out)
	}
	if !strings.Contains(string(out), "refusing to use the real herdr inside a test binary (use a fake runner)") {
		t.Fatalf("output = %s, want the documented refusal", out)
	}
	if _, statErr := os.Stat(marker); statErr == nil {
		t.Fatal("the child ran a herdr CLI; the guard must refuse before the exec")
	}
}

// TestChildWithOnlyTheMarkRefusesAnOutsideLedger starts the built binary in a
// temp repository whose .anjir2 links outside the temp directory: the child
// must refuse the ledger instead of writing it.
func TestChildWithOnlyTheMarkRefusesAnOutsideLedger(t *testing.T) {
	bin := Bin(t)
	repo := gitRepo(t, t.TempDir())
	// "/" is outside os.TempDir() and is not writable by the user running the
	// tests, so a broken guard fails here instead of writing anything.
	if err := os.Symlink("/", filepath.Join(repo, ".anjir2")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	cmd := BareCommand(bin, repo, childEnv(t, os.Getenv("PATH")), "report", "T-1", "hello")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("report succeeded; want the ledger refusal\n%s", out)
	}
	if !strings.Contains(string(out), "refusing to open a ledger outside the temp directory inside a test binary") {
		t.Fatalf("output = %s, want the ledger refusal", out)
	}
}

// seedTask writes one task into the repository's ledger and returns its id.
func seedTask(t *testing.T, repo string) string {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	id, err := l.NewTask("a task", "one-shot", "")
	if err != nil {
		t.Fatalf("new task: %v", err)
	}
	return id
}

// seedDoneRun writes a done task with one worker run on the given pane, so
// `clean` has a pane to close and must reach the herdr client.
func seedDoneRun(t *testing.T, repo, pane string) string {
	t.Helper()
	id := seedTask(t, repo)
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	defer l.Close()
	if err := l.SetStatus(id, "done"); err != nil {
		t.Fatalf("set status: %v", err)
	}
	if _, err := l.StartRun(id, "worker", "h", "m", pane, ""); err != nil {
		t.Fatalf("start run: %v", err)
	}
	return id
}

// TestChildWithOnlyTheMarkRefusesAnInboxOutsideTemp starts the built binary in
// a temp repository whose .anjir2/inbox links outside the temp directory: the
// child must refuse the destination instead of writing the report there.
func TestChildWithOnlyTheMarkRefusesAnInboxOutsideTemp(t *testing.T) {
	bin := Bin(t)
	repo := gitRepo(t, t.TempDir())
	id := seedTask(t, repo)
	if err := os.Symlink("/", filepath.Join(repo, ".anjir2", "inbox")); err != nil {
		t.Skipf("symlinks are not available: %v", err)
	}

	cmd := BareCommand(bin, repo, childEnv(t, os.Getenv("PATH")), "report", id, "hello")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("report succeeded; want the inbox refusal\n%s", out)
	}
	if !strings.Contains(string(out), "refusing to write outside the temp directory inside a test binary") {
		t.Fatalf("output = %s, want the inbox refusal", out)
	}
}

// TestHomeSetsEveryHomeVariable pins the helper: it sets HOME and USERPROFILE
// to the folder, os.UserHomeDir reads that folder, and an empty folder leaves
// the test with no home.
func TestHomeSetsEveryHomeVariable(t *testing.T) {
	t.Run("folder", func(t *testing.T) {
		dir := t.TempDir()
		Home(t, dir)
		if got := os.Getenv("HOME"); got != dir {
			t.Errorf("HOME = %q, want %q", got, dir)
		}
		if got := os.Getenv("USERPROFILE"); got != dir {
			t.Errorf("USERPROFILE = %q, want %q", got, dir)
		}
		got, err := os.UserHomeDir()
		if err != nil || got != dir {
			t.Errorf("os.UserHomeDir() = %q, %v; want %q, nil", got, err, dir)
		}
	})
	t.Run("empty", func(t *testing.T) {
		Home(t, "")
		if got := os.Getenv("HOME"); got != "" {
			t.Errorf("HOME = %q, want empty", got)
		}
		if got := os.Getenv("USERPROFILE"); got != "" {
			t.Errorf("USERPROFILE = %q, want empty", got)
		}
		if got, err := os.UserHomeDir(); err == nil {
			t.Errorf("os.UserHomeDir() = %q, nil; want an error", got)
		}
	})
}

// TestTempDirBecomesTheTempDir pins the helper: os.TempDir reads the folder it
// returns, a child gets it as TMPDIR, a folder the test makes later lies inside
// it, and the variable is restored when a subtest ends.
func TestTempDirBecomesTheTempDir(t *testing.T) {
	dir := TempDir(t)
	if got := os.TempDir(); got != dir {
		t.Fatalf("os.TempDir() = %q after TempDir, want %q", got, dir)
	}
	if got := envMap(t, Env(t, dir))["TMPDIR"]; got != dir {
		t.Fatalf("a child's TMPDIR = %q, want %q", got, dir)
	}
	// A repository the test makes later must lie inside the new temp dir.
	repo := t.TempDir()
	if rel, err := filepath.Rel(dir, repo); err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("t.TempDir() = %q after TempDir, want it inside %q", repo, dir)
	}
	// A subtest ends, and its cleanups (the restore of TMPDIR) run, before
	// t.Run returns.
	t.Run("restores", func(t *testing.T) { TempDir(t) })
	if got := os.TempDir(); got != dir {
		t.Fatalf("os.TempDir() = %q after the subtest, want %q restored", got, dir)
	}
}
