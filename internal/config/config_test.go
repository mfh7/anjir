package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestLoad(t *testing.T) {
	t.Run("missing file returns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		_, err := config.Load(tmpDir)
		if err == nil {
			t.Fatal("expected error for missing config file")
		}
		if !strings.Contains(err.Error(), "config file not found") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("empty test_cmd returns error", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}

		configPath := filepath.Join(anjirDir, "project.toml")
		content := `test_cmd = ""`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		_, err := config.Load(tmpDir)
		if err == nil {
			t.Fatal("expected error for empty test_cmd")
		}
		if !strings.Contains(err.Error(), "test_cmd is required") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("valid config with defaults", func(t *testing.T) {
		testenv.Home(t, t.TempDir())
		t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}

		configPath := filepath.Join(anjirDir, "project.toml")
		content := `test_cmd = "go test ./..."`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		p, err := config.Load(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if p.TestCmd != "go test ./..." {
			t.Errorf("expected test_cmd 'go test ./...', got %q", p.TestCmd)
		}

		// WorktreesDir defaults to ~/.anjir2/worktrees/<basename>-<8 hex digits>.
		homeDir, _ := os.UserHomeDir()
		expectedWorktreesDir := config.DefaultWorktreesDir(homeDir, tmpDir)
		if !isDefaultWorktreesDir(p.WorktreesDir, homeDir, filepath.Base(tmpDir)) {
			t.Errorf("WorktreesDir %q is not <home>/.anjir2/worktrees/<base>-<8 hex>", p.WorktreesDir)
		}
		if p.WorktreesDir != expectedWorktreesDir {
			t.Errorf("expected WorktreesDir %q, got %q", expectedWorktreesDir, p.WorktreesDir)
		}

		if p.BaseBranch != "" {
			t.Errorf("expected BaseBranch to be empty, got %q", p.BaseBranch)
		}
	})

	t.Run("config with all fields set", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}

		configPath := filepath.Join(anjirDir, "project.toml")
		content := `
test_cmd = "npm test"
worktrees_dir = "/custom/worktrees"
base_branch = "main"
`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		p, err := config.Load(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if p.TestCmd != "npm test" {
			t.Errorf("expected test_cmd 'npm test', got %q", p.TestCmd)
		}
		if want := filepath.Clean("/custom/worktrees"); p.WorktreesDir != want {
			t.Errorf("expected WorktreesDir %q, got %q", want, p.WorktreesDir)
		}
		if p.BaseBranch != "main" {
			t.Errorf("expected BaseBranch 'main', got %q", p.BaseBranch)
		}
	})

	t.Run("tilde expansion in worktrees_dir", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}

		configPath := filepath.Join(anjirDir, "project.toml")
		content := `
test_cmd = "go test ./..."
worktrees_dir = "~/my-worktrees"
`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		p, err := config.Load(tmpDir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		homeDir, _ := os.UserHomeDir()
		expectedWorktreesDir := filepath.Join(homeDir, "my-worktrees")
		if p.WorktreesDir != expectedWorktreesDir {
			t.Errorf("expected WorktreesDir %q, got %q", expectedWorktreesDir, p.WorktreesDir)
		}
	})
}

func TestDetectTestCmd(t *testing.T) {
	t.Run("go.mod detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "go test ./..." {
			t.Errorf("expected 'go test ./...', got %q", cmd)
		}
	})

	t.Run("package.json with test script detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		packageJSON := `{
  "name": "test",
  "scripts": {
    "test": "jest"
  }
}`
		if err := os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(packageJSON), 0644); err != nil {
			t.Fatalf("failed to write package.json: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "npm test" {
			t.Errorf("expected 'npm test', got %q", cmd)
		}
	})

	t.Run("Cargo.toml detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "Cargo.toml"), []byte("[package]\nname = \"test\"\n"), 0644); err != nil {
			t.Fatalf("failed to write Cargo.toml: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "cargo test" {
			t.Errorf("expected 'cargo test', got %q", cmd)
		}
	})

	t.Run("pyproject.toml detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "pyproject.toml"), []byte("[tool.pytest]\n"), 0644); err != nil {
			t.Fatalf("failed to write pyproject.toml: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "pytest" {
			t.Errorf("expected 'pytest', got %q", cmd)
		}
	})

	t.Run("pytest.ini detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "pytest.ini"), []byte("[pytest]\n"), 0644); err != nil {
			t.Fatalf("failed to write pytest.ini: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "pytest" {
			t.Errorf("expected 'pytest', got %q", cmd)
		}
	})

	t.Run("tests/ with Python files detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		testsDir := filepath.Join(tmpDir, "tests")
		if err := os.MkdirAll(testsDir, 0755); err != nil {
			t.Fatalf("failed to create tests dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(testsDir, "test_example.py"), []byte("def test_x(): pass\n"), 0644); err != nil {
			t.Fatalf("failed to write test file: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "pytest" {
			t.Errorf("expected 'pytest', got %q", cmd)
		}
	})

	t.Run("tests/ without Python files is not pytest", func(t *testing.T) {
		tmpDir := t.TempDir()
		testsDir := filepath.Join(tmpDir, "tests")
		if err := os.MkdirAll(testsDir, 0755); err != nil {
			t.Fatalf("failed to create tests dir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(testsDir, "helper.txt"), []byte("not python"), 0644); err != nil {
			t.Fatalf("failed to write helper file: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "" {
			t.Errorf("expected empty string, got %q", cmd)
		}
	})

	t.Run("Makefile with test target detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		makefile := `.PHONY: test
test:
	go test ./...
`
		if err := os.WriteFile(filepath.Join(tmpDir, "Makefile"), []byte(makefile), 0644); err != nil {
			t.Fatalf("failed to write Makefile: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "make test" {
			t.Errorf("expected 'make test', got %q", cmd)
		}
	})

	t.Run("Makefile test target beats the pytest guess", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "Makefile"), []byte("test:\n\tpython3 -m unittest discover -s tests\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(tmpDir, "tests"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmpDir, "tests", "test_x.py"), []byte("pass\n"), 0644); err != nil {
			t.Fatal(err)
		}
		if cmd := config.DetectTestCmd(tmpDir); cmd != "make test" {
			t.Errorf("expected 'make test', got %q", cmd)
		}
	})

	t.Run("no test command detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "" {
			t.Errorf("expected empty string, got %q", cmd)
		}
	})

	t.Run("priority: go.mod over package.json", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}
		packageJSON := `{"scripts": {"test": "jest"}}`
		if err := os.WriteFile(filepath.Join(tmpDir, "package.json"), []byte(packageJSON), 0644); err != nil {
			t.Fatalf("failed to write package.json: %v", err)
		}

		cmd := config.DetectTestCmd(tmpDir)
		if cmd != "go test ./..." {
			t.Errorf("expected 'go test ./...', got %q", cmd)
		}
	})
}

func TestInit(t *testing.T) {
	t.Run("creates config when absent", func(t *testing.T) {
		tmpDir := t.TempDir()
		// Create go.mod to trigger detection
		if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		p, err := config.Init(tmpDir, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if p.TestCmd != "go test ./..." {
			t.Errorf("expected test_cmd 'go test ./...', got %q", p.TestCmd)
		}

		// Verify file was created
		configPath := filepath.Join(tmpDir, ".anjir2", "project.toml")
		if _, err := os.Stat(configPath); os.IsNotExist(err) {
			t.Fatal("config file was not created")
		}
	})

	t.Run("returns existing config when present", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}

		configPath := filepath.Join(anjirDir, "project.toml")
		content := `test_cmd = "existing cmd"`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}

		p, err := config.Init(tmpDir, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if p.TestCmd != "existing cmd" {
			t.Errorf("expected 'existing cmd', got %q", p.TestCmd)
		}
	})

	t.Run("asks when no test command detected", func(t *testing.T) {
		tmpDir := t.TempDir()
		askCalled := false
		askFunc := func(prompt string) (string, error) {
			askCalled = true
			if !strings.Contains(prompt, "test command") {
				t.Errorf("expected prompt to mention 'test command', got %q", prompt)
			}
			return "custom test", nil
		}

		p, err := config.Init(tmpDir, askFunc)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !askCalled {
			t.Fatal("ask function was not called")
		}

		if p.TestCmd != "custom test" {
			t.Errorf("expected 'custom test', got %q", p.TestCmd)
		}
	})

	t.Run("error when ask is nil and no test detected", func(t *testing.T) {
		tmpDir := t.TempDir()

		_, err := config.Init(tmpDir, nil)
		if err == nil {
			t.Fatal("expected error when ask is nil and no test detected")
		}
		if !strings.Contains(err.Error(), "no test command detected") {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("idempotent: second call returns existing", func(t *testing.T) {
		tmpDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(tmpDir, "go.mod"), []byte("module test\n"), 0644); err != nil {
			t.Fatalf("failed to write go.mod: %v", err)
		}

		// First call
		p1, err := config.Init(tmpDir, nil)
		if err != nil {
			t.Fatalf("first Init failed: %v", err)
		}

		// Second call (should return existing)
		p2, err := config.Init(tmpDir, nil)
		if err != nil {
			t.Fatalf("second Init failed: %v", err)
		}

		if p1.TestCmd != p2.TestCmd {
			t.Errorf("TestCmd changed: first %q, second %q", p1.TestCmd, p2.TestCmd)
		}
	})
}

func TestLoadQuotaAndRoster(t *testing.T) {
	t.Run("quota keys and roster entries", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}
		configPath := filepath.Join(anjirDir, "project.toml")
		content := `test_cmd = "go test ./..."
quota_cmd = "capacity.sh"

[[roster]]
harness = "pi"
model = "kenari/qwen3"
effort = "high"

[[roster]]
harness = "codex"
model = "gpt-5"
`
		if err := os.WriteFile(configPath, []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}
		p, err := config.Load(tmpDir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		if p.QuotaCmd != "capacity.sh" {
			t.Errorf("QuotaCmd = %q, want capacity.sh", p.QuotaCmd)
		}
		if len(p.Roster) != 2 {
			t.Fatalf("Roster has %d lanes, want 2", len(p.Roster))
		}
		want := config.Lane{Harness: "pi", Model: "kenari/qwen3", Effort: "high"}
		if p.Roster[0] != want {
			t.Errorf("Roster[0] = %+v, want %+v", p.Roster[0], want)
		}
	})

	t.Run("missing quota keys keep working", func(t *testing.T) {
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}
		configPath := filepath.Join(anjirDir, "project.toml")
		if err := os.WriteFile(configPath, []byte("test_cmd = \"go test ./...\"\n"), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}
		p, err := config.Load(tmpDir)
		if err != nil {
			t.Fatalf("Load failed: %v", err)
		}
		if p.QuotaCmd != "" {
			t.Errorf("QuotaCmd = %q, want empty", p.QuotaCmd)
		}
		if len(p.Roster) != 0 {
			t.Errorf("Roster = %v, want empty", p.Roster)
		}
	})
}

func TestKeepPanes(t *testing.T) {
	write := func(t *testing.T, extra string) string {
		t.Helper()
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}
		content := "test_cmd = \"true\"\n" + extra
		if err := os.WriteFile(filepath.Join(anjirDir, "project.toml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}
		return tmpDir
	}

	t.Run("keep_panes true", func(t *testing.T) {
		p, err := config.Load(write(t, "keep_panes = true\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !p.KeepPanes {
			t.Error("KeepPanes = false, want true")
		}
	})

	t.Run("keep_panes false", func(t *testing.T) {
		p, err := config.Load(write(t, "keep_panes = false\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.KeepPanes {
			t.Error("KeepPanes = true, want false")
		}
	})

	t.Run("keep_panes absent defaults to false", func(t *testing.T) {
		p, err := config.Load(write(t, ""))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.KeepPanes {
			t.Error("KeepPanes = true, want the default false")
		}
	})

	t.Run("Init output has no keep_panes", func(t *testing.T) {
		tmpDir := t.TempDir()
		if _, err := config.Init(tmpDir, func(string) (string, error) { return "true", nil }); err != nil {
			t.Fatalf("Init: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(tmpDir, ".anjir2", "project.toml"))
		if err != nil {
			t.Fatalf("read written config: %v", err)
		}
		if strings.Contains(string(data), "keep_panes") {
			t.Errorf("Init wrote keep_panes:\n%s", data)
		}
	})
}

func TestSpecTierKey(t *testing.T) {
	write := func(t *testing.T, extra string) string {
		t.Helper()
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}
		content := "test_cmd = \"true\"\n" + extra
		if err := os.WriteFile(filepath.Join(anjirDir, "project.toml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}
		return tmpDir
	}

	t.Run("spec_tier true", func(t *testing.T) {
		p, err := config.Load(write(t, "spec_tier = true\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if !p.SpecTier {
			t.Error("SpecTier = false, want true")
		}
	})

	t.Run("spec_tier false", func(t *testing.T) {
		p, err := config.Load(write(t, "spec_tier = false\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.SpecTier {
			t.Error("SpecTier = true, want false")
		}
	})

	t.Run("spec_tier absent defaults to false", func(t *testing.T) {
		p, err := config.Load(write(t, ""))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.SpecTier {
			t.Error("SpecTier = true, want the default false")
		}
	})

	t.Run("Init output has no spec_tier", func(t *testing.T) {
		tmpDir := t.TempDir()
		if _, err := config.Init(tmpDir, func(string) (string, error) { return "true", nil }); err != nil {
			t.Fatalf("Init: %v", err)
		}
		data, err := os.ReadFile(filepath.Join(tmpDir, ".anjir2", "project.toml"))
		if err != nil {
			t.Fatalf("read written config: %v", err)
		}
		if strings.Contains(string(data), "spec_tier") {
			t.Errorf("Init wrote spec_tier:\n%s", data)
		}
	})
}

// TestNotifyCmd pins the optional notify_cmd key (D-75 Q2): absent and empty
// both mean off, a set value is kept as written, and a project.toml without the
// key loads as before.
func TestNotifyCmd(t *testing.T) {
	write := func(t *testing.T, extra string) string {
		t.Helper()
		tmpDir := t.TempDir()
		anjirDir := filepath.Join(tmpDir, ".anjir2")
		if err := os.MkdirAll(anjirDir, 0755); err != nil {
			t.Fatalf("failed to create .anjir2 dir: %v", err)
		}
		content := "test_cmd = \"true\"\n" + extra
		if err := os.WriteFile(filepath.Join(anjirDir, "project.toml"), []byte(content), 0644); err != nil {
			t.Fatalf("failed to write config: %v", err)
		}
		return tmpDir
	}

	t.Run("absent is off", func(t *testing.T) {
		p, err := config.Load(write(t, ""))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.NotifyCmd != "" {
			t.Errorf("NotifyCmd = %q, want empty", p.NotifyCmd)
		}
	})

	t.Run("empty is off", func(t *testing.T) {
		p, err := config.Load(write(t, "notify_cmd = \"\"\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.NotifyCmd != "" {
			t.Errorf("NotifyCmd = %q, want empty", p.NotifyCmd)
		}
	})

	t.Run("set is kept as written", func(t *testing.T) {
		p, err := config.Load(write(t, "notify_cmd = \"osascript -e \\\"beep\\\"\"\n"))
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if want := `osascript -e "beep"`; p.NotifyCmd != want {
			t.Errorf("NotifyCmd = %q, want %q", p.NotifyCmd, want)
		}
	})
}

// TestLanguageUserKey: [language] user is read when set, empty when absent, and
// a value with a newline is refused with the key named.
func TestLanguageUserKey(t *testing.T) {
	isolateHome(t)
	p, err := loadSeats(t, "\n[language]\nuser = \"Indonesian\"\n")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Language.User != "Indonesian" {
		t.Errorf("Language.User = %q, want Indonesian", p.Language.User)
	}
	p, err = loadSeats(t, "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if p.Language.User != "" {
		t.Errorf("Language.User = %q, want empty", p.Language.User)
	}
	_, err = loadSeats(t, "\n[language]\nuser = \"\"\"Bahasa\nX\"\"\"\n")
	if err == nil || !strings.Contains(err.Error(), "language.user") {
		t.Fatalf("Load error = %v, want it to name language.user", err)
	}
}
