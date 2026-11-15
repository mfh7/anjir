package testenv

import (
	"os"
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
		pkg     string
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
			pkg := tt.pkg
			if pkg == "" {
				pkg = "fake"
			}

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

			// Get test files.
			entries, _ := os.ReadDir(dir)
			var testFiles []string
			for _, e := range entries {
				if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
					testFiles = append(testFiles, e.Name())
				}
			}

			count, badFile, reason := checkDir(dir, testFiles)
			gotOK := count == 1 && badFile == "" && reason == ""
			if gotOK != tt.wantOK {
				t.Errorf("got OK=%v (count=%d, badFile=%q, reason=%q), want %v",
					gotOK, count, badFile, reason, tt.wantOK)
			}
		})
	}
}

// TestSetupTempHome verifies setupTempHome sets the environment correctly.
func TestSetupTempHome(t *testing.T) {
	origHome := os.Getenv("HOME")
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

// TestTestenvMainInTestenvPackage verifies the actual internal/testenv
// home_main_test.go uses the valid Main(m) form.
func TestTestenvMainInTestenvPackage(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("finding module root: %v", err)
	}
	testenvDir := filepath.Join(root, "internal", "testenv")

	entries, err := os.ReadDir(testenvDir)
	if err != nil {
		t.Fatalf("reading testenv dir: %v", err)
	}
	var testFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			testFiles = append(testFiles, e.Name())
		}
	}

	count, badFile, reason := checkDir(testenvDir, testFiles)
	if count != 1 {
		t.Errorf("got %d TestMain functions, want 1", count)
	}
	if badFile != "" {
		t.Errorf("bad file = %q, want empty", badFile)
	}
	if reason != "" {
		t.Errorf("reason = %q, want empty", reason)
	}
}
