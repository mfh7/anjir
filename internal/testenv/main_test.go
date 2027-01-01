package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGuardOnFakeTrees exercises the guard checker against fake directories
// with various TestMain forms.
func TestGuardOnFakeTrees(t *testing.T) {
	tests := []struct {
		name    string
		content string
		files   map[string]string
		wantOK  bool
	}{
		{
			name: "exact_form_passes",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}
`,
			wantOK: true,
		},
		{
			name: "no_TestMain_fails",
			content: `package fake

import "testing"

func TestFoo(t *testing.T) {}
`,
			wantOK: false,
		},
		{
			name: "two_TestMains_fails",
			files: map[string]string{
				"a_test.go": `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}
`,
				"b_test.go": `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}
`,
			},
			wantOK: false,
		},
		{
			name: "two_Setenv_then_Run_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Setenv("HOME", "/tmp/foo")
	os.Setenv("CLAUDE_CONFIG_DIR", "/tmp/bar")
	os.Exit(m.Run())
}
`,
			wantOK: false,
		},
		{
			name: "m_Run_before_Setenv_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
	os.Setenv("HOME", "/tmp/foo")
}
`,
			wantOK: false,
		},
		{
			name: "os.Exit_m_Run_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
`,
			wantOK: false,
		},
		{
			name: "testenv_Main_without_os.Exit_fails",
			content: `package fake

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	testenv.Main(m)
}
`,
			wantOK: false,
		},
		{
			name: "inside_if_true_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	if true {
		os.Exit(testenv.Main(m))
	}
}
`,
			wantOK: false,
		},
		{
			name: "extra_statement_before_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	_ = 1
	os.Exit(testenv.Main(m))
}
`,
			wantOK: false,
		},
		{
			name: "extra_statement_after_fails",
			content: `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
	_ = 1
}
`,
			wantOK: false,
		},
		{
			name: "local_Main_without_os_fails",
			content: `package fake

import "testing"

func Main(m *testing.M) int { return m.Run() }

func TestMain(m *testing.M) {
	os.Exit(Main(m))
}
`,
			wantOK: false,
		},
		// Note: Main(m) without testenv. is only valid in the actual internal/testenv
		// package. This is tested separately in TestTestenvMainInTestenvPackage.
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()

			if tt.files != nil {
				for fname, content := range tt.files {
					if err := os.WriteFile(filepath.Join(dir, fname), []byte(content), 0o644); err != nil {
						t.Fatalf("writing %s: %v", fname, err)
					}
				}
			} else {
				if err := os.WriteFile(filepath.Join(dir, "fake_test.go"), []byte(tt.content), 0o644); err != nil {
					t.Fatalf("writing test file: %v", err)
				}
			}

			problems := checkDir(dir, dir, testFilesIn(dir))
			gotOK := len(problems) == 0
			if gotOK != tt.wantOK {
				t.Errorf("got problems %q, want OK=%v", problems, tt.wantOK)
			}
		})
	}
}

// TestSetupTempHome verifies setupTempHome sets the environment correctly.
func TestSetupTempHome(t *testing.T) {
	origHome := os.Getenv("HOME")
	origUserProfile := os.Getenv("USERPROFILE")
	origClaude := os.Getenv("CLAUDE_CONFIG_DIR")
	origXDGConfig := os.Getenv("XDG_CONFIG_HOME")
	origXDGData := os.Getenv("XDG_DATA_HOME")
	origXDGState := os.Getenv("XDG_STATE_HOME")
	origXDGCache := os.Getenv("XDG_CACHE_HOME")
	origGoCache := os.Getenv("GOCACHE")
	origGoModCache := os.Getenv("GOMODCACHE")
	origGoPath := os.Getenv("GOPATH")

	defer func() {
		setOrClear("HOME", origHome)
		setOrClear("USERPROFILE", origUserProfile)
		setOrClear("CLAUDE_CONFIG_DIR", origClaude)
		setOrClear("XDG_CONFIG_HOME", origXDGConfig)
		setOrClear("XDG_DATA_HOME", origXDGData)
		setOrClear("XDG_STATE_HOME", origXDGState)
		setOrClear("XDG_CACHE_HOME", origXDGCache)
		setOrClear("GOCACHE", origGoCache)
		setOrClear("GOMODCACHE", origGoModCache)
		setOrClear("GOPATH", origGoPath)
	}()

	home, cleanup, err := setupTempHome()
	if err != nil {
		t.Fatalf("setupTempHome: %v", err)
	}
	defer cleanup()

	if got := os.Getenv("HOME"); got != home {
		t.Errorf("HOME = %q, want %q", got, home)
	}
	if got := os.Getenv("USERPROFILE"); got != home {
		t.Errorf("USERPROFILE = %q, want %q", got, home)
	}

	claude := os.Getenv("CLAUDE_CONFIG_DIR")
	if claude == "" {
		t.Error("CLAUDE_CONFIG_DIR not set")
	}
	if !strings.HasPrefix(claude, os.TempDir()) {
		t.Errorf("CLAUDE_CONFIG_DIR = %q, want under %q", claude, os.TempDir())
	}

	for _, name := range []string{"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		if got := os.Getenv(name); !strings.HasPrefix(got, home) {
			t.Errorf("%s = %q, want under HOME %q", name, got, home)
		}
	}

	if origGoCache != "" && os.Getenv("GOCACHE") != origGoCache {
		t.Errorf("GOCACHE = %q, want preserved %q", os.Getenv("GOCACHE"), origGoCache)
	}
	if origGoModCache != "" && os.Getenv("GOMODCACHE") != origGoModCache {
		t.Errorf("GOMODCACHE = %q, want preserved %q", os.Getenv("GOMODCACHE"), origGoModCache)
	}
	if origGoPath != "" && os.Getenv("GOPATH") != origGoPath {
		t.Errorf("GOPATH = %q, want preserved %q", os.Getenv("GOPATH"), origGoPath)
	}
}

func setOrClear(name, value string) {
	if value == "" {
		os.Unsetenv(name)
	} else {
		os.Setenv(name, value)
	}
}

// runGit runs git in dir with env, fails the test on a non-zero exit, and
// returns the combined output.
func runGit(t *testing.T, dir string, env []string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
}

// TestMainTurnsGitMaintenanceOff checks that Main's environment config turns
// automatic maintenance off and line ending conversion off: git config reads
// false, 0 and false, and a commit starts no maintenance run.
func TestMainTurnsGitMaintenanceOff(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	dir := t.TempDir()
	runGit(t, dir, os.Environ(), "init", "-b", "main")
	if got := strings.TrimSpace(runGit(t, dir, os.Environ(), "config", "--get", "maintenance.auto")); got != "false" {
		t.Errorf("maintenance.auto = %q, want false", got)
	}
	if got := strings.TrimSpace(runGit(t, dir, os.Environ(), "config", "--get", "gc.auto")); got != "0" {
		t.Errorf("gc.auto = %q, want 0", got)
	}
	if got := strings.TrimSpace(runGit(t, dir, os.Environ(), "config", "--get", "core.autocrlf")); got != "false" {
		t.Errorf("core.autocrlf = %q, want false", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("a\n"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
	runGit(t, dir, os.Environ(), "add", "a.txt")
	env := append(os.Environ(),
		"GIT_TRACE=1",
		"GIT_AUTHOR_NAME=test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	)
	if out := runGit(t, dir, env, "commit", "-m", "first"); strings.Contains(out, "maintenance run") {
		t.Errorf("commit trace names a maintenance run:\n%s", out)
	}
}

// TestGitQuietKeepsExistingEntries checks that setupGitQuiet leaves an entry
// already set readable and appends its three entries after it.
func TestGitQuietKeepsExistingEntries(t *testing.T) {
	saved := map[string]string{}
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "GIT_CONFIG_") {
			saved[name] = value
			os.Unsetenv(name)
		}
	}
	defer func() {
		for _, kv := range os.Environ() {
			name, _, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(name, "GIT_CONFIG_") {
				os.Unsetenv(name)
			}
		}
		for name, value := range saved {
			os.Setenv(name, value)
		}
	}()

	os.Setenv("GIT_CONFIG_COUNT", "1")
	os.Setenv("GIT_CONFIG_KEY_0", "test.keep")
	os.Setenv("GIT_CONFIG_VALUE_0", "yes")
	if err := setupGitQuiet(); err != nil {
		t.Fatalf("setupGitQuiet: %v", err)
	}
	if got := os.Getenv("GIT_CONFIG_COUNT"); got != "4" {
		t.Errorf("GIT_CONFIG_COUNT = %q, want 4", got)
	}
	if got := os.Getenv("GIT_CONFIG_KEY_0"); got != "test.keep" {
		t.Errorf("GIT_CONFIG_KEY_0 = %q, want test.keep", got)
	}
	if got := os.Getenv("GIT_CONFIG_VALUE_0"); got != "yes" {
		t.Errorf("GIT_CONFIG_VALUE_0 = %q, want yes", got)
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skipf("git is not available: %v", err)
	}
	dir := t.TempDir()
	runGit(t, dir, os.Environ(), "init", "-b", "main")
	if got := strings.TrimSpace(runGit(t, dir, os.Environ(), "config", "--get", "test.keep")); got != "yes" {
		t.Errorf("test.keep = %q, want yes", got)
	}
	if got := strings.TrimSpace(runGit(t, dir, os.Environ(), "config", "--get", "maintenance.auto")); got != "false" {
		t.Errorf("maintenance.auto = %q, want false", got)
	}
}

// TestTestenvMainInTestenvPackage verifies the actual internal/testenv
// home_main_test.go uses the valid Main(m) form.
func TestTestenvMainInTestenvPackage(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("finding module root: %v", err)
	}
	testenvDir := filepath.Join(root, "internal", "testenv")

	problems := checkDir(root, testenvDir, testFilesIn(testenvDir))
	for _, line := range problems {
		t.Errorf("internal/testenv: %s", line)
	}
}
