package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func writeProject(t *testing.T, body string, mode os.FileMode) (string, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, ".anjir2", "project.toml")
	if err := os.WriteFile(path, []byte(body), mode); err != nil {
		t.Fatal(err)
	}
	return dir, path
}

// TestSetTestCmd: only the test_cmd line changes; every other byte stays, the
// line ending of the rewritten line included; a missing key becomes the first
// line; the value is quoted as TOML and reads back through Load.
func TestSetTestCmd(t *testing.T) {
	for _, tc := range []struct {
		name, body, cmd, want string
	}{
		{"keeps the rest",
			"# my project\ntest_cmd = \"go test ./...\"\nbase_branch = \"main\"  # base\n\n[size]\nmax_changed_lines = 600\n",
			"make test",
			"# my project\ntest_cmd = \"make test\"\nbase_branch = \"main\"  # base\n\n[size]\nmax_changed_lines = 600\n"},
		{"blank value", "test_cmd = \"\"\nworktrees_dir = \"\"\n", "pytest", "test_cmd = \"pytest\"\nworktrees_dir = \"\"\n"},
		{"indented, crlf", "  test_cmd='old'\r\nbase_branch = \"main\"\r\n", "go test ./...", "test_cmd = \"go test ./...\"\r\nbase_branch = \"main\"\r\n"},
		{"no final newline", "base_branch = \"main\"\ntest_cmd = \"x\"", "y", "base_branch = \"main\"\ntest_cmd = \"y\""},
		{"missing key", "base_branch = \"main\"\n", "npm test", "test_cmd = \"npm test\"\nbase_branch = \"main\"\n"},
		{"empty file", "", "npm test", "test_cmd = \"npm test\"\n"},
		{"quotes and backslash", "test_cmd = \"x\"\n", `sh -c "go test ./... \| tee"`, "test_cmd = \"sh -c \\\"go test ./... \\\\| tee\\\"\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, path := writeProject(t, tc.body, 0o600)
			if err := config.SetTestCmd(dir, tc.cmd); err != nil {
				t.Fatalf("SetTestCmd: %v", err)
			}
			got, err := os.ReadFile(path)
			if err != nil || string(got) != tc.want {
				t.Errorf("file = %q, %v; want %q", got, err, tc.want)
			}
			if info, err := os.Stat(path); err != nil || !testenv.HasPerm(info, 0o600) {
				t.Errorf("mode = %v, %v; want 0600", info.Mode().Perm(), err)
			}
			if p, err := config.Load(dir); err != nil || p.TestCmd != tc.cmd {
				t.Errorf("Load = %q, %v; want %q", p.TestCmd, err, tc.cmd)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".anjir2", ".project.toml-*")); len(left) != 0 {
				t.Errorf("temp files left: %v", left)
			}
		})
	}
}

// TestSetTestCmdRefuses: a file the line rewrite cannot change cleanly (a
// test_cmd over several lines, a quoted test_cmd key, a file that does not
// parse) is left byte for byte, and the error names the file.
func TestSetTestCmdRefuses(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"multi-line string", "test_cmd = \"\"\"\ngo test ./...\n\"\"\"\n"},
		{"quoted key", "\"test_cmd\" = \"x\"\n"},
		{"does not parse", "test_cmd = \"x\"\nthis is = not [toml\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir, path := writeProject(t, tc.body, 0o644)
			err := config.SetTestCmd(dir, "make test")
			if err == nil || !strings.HasPrefix(err.Error(), "cannot rewrite test_cmd in "+path+", nothing written: ") || !strings.HasSuffix(err.Error(), "; edit the file by hand") {
				t.Errorf("SetTestCmd error = %v", err)
			}
			if got, _ := os.ReadFile(path); string(got) != tc.body {
				t.Errorf("file = %q, want it unchanged", got)
			}
		})
	}
}

// TestCurrentTestCmd: the value as written, blank or missing as ""; a file
// that does not parse fails with "failed to parse <path>: ".
func TestCurrentTestCmd(t *testing.T) {
	for body, want := range map[string]string{
		"test_cmd = \"go test ./...\"\n": "go test ./...",
		"test_cmd = \"\"\n":              "",
		"base_branch = \"main\"\n":       "",
	} {
		dir, _ := writeProject(t, body, 0o644)
		if got, err := config.CurrentTestCmd(dir); err != nil || got != want {
			t.Errorf("CurrentTestCmd(%q) = %q, %v; want %q", body, got, err, want)
		}
	}
	dir, path := writeProject(t, "this is = not [toml\n", 0o644)
	if got, err := config.CurrentTestCmd(dir); err == nil || got != "" || !strings.HasPrefix(err.Error(), "failed to parse "+path+": ") {
		t.Errorf("CurrentTestCmd(bad file) = %q, %v; want \"\" and \"failed to parse %s: ...\"", got, err, path)
	}
}
