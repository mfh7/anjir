package config_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

func permRepo(t *testing.T, extra string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte("test_cmd = \"true\"\n"+extra), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}
func TestLoadPermissions(t *testing.T) {
	p, err := config.Load(permRepo(t, `[[permissions.allow]]
command = "go test"
options = ["-run", "-count"]
[[permissions.allow]]
command = "ls"
options = ["-l"]
`))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []config.PermissionAllow{{Command: "go test", Options: []string{"-run", "-count"}}, {Command: "ls", Options: []string{"-l"}}}
	if !reflect.DeepEqual(p.Permissions.Allow, want) {
		t.Errorf("allow = %+v, want %+v", p.Permissions.Allow, want)
	}
	for name, extra := range map[string]string{"no section": "", "empty table": "\n[permissions]\n", "empty list": "\n[permissions]\nallow = []\n"} {
		p, err := config.Load(permRepo(t, extra))
		if err != nil || len(p.Permissions.Allow) != 0 {
			t.Errorf("%s: allow = %+v, err = %v; want empty, nil", name, p.Permissions.Allow, err)
		}
	}
}
func TestLoadPermissionsErrors(t *testing.T) {
	for _, tc := range []struct{ name, extra, entry string }{
		{"empty command", "[[permissions.allow]]\ncommand = \"\"\n", "entry 1"},
		{"bad character", "[[permissions.allow]]\ncommand = \"go/test\"\n", "entry 1"},
		{"second word dash", "[[permissions.allow]]\ncommand = \"go -v\"\n", "entry 1"},
		{"option no dash", "[[permissions.allow]]\ncommand = \"cat\"\noptions = [\"x\"]\n", "entry 1"},
		{"option equals", "[[permissions.allow]]\ncommand = \"go test\"\noptions = [\"-count=1\"]\n", "entry 1"},
		{"option space", "[[permissions.allow]]\ncommand = \"go test\"\noptions = [\"-run x\"]\n", "entry 1"},
		{"duplicate", "[[permissions.allow]]\ncommand = \"cat\"\n[[permissions.allow]]\ncommand = \"cat\"\n", "entry 2"},
	} {
		dir := permRepo(t, tc.extra)
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("%s: Load accepted a bad entry", tc.name)
			continue
		}
		for _, want := range []string{tc.entry, filepath.Join(dir, ".anjir2", "project.toml")} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: error %q lacks %q", tc.name, err, want)
			}
		}
	}
	for _, tc := range []struct{ name, extra, key string }{
		{"section key", "[permissions]\ndeny = [\"rm\"]\n", "deny"},
		{"entry key", "[[permissions.allow]]\ncommand = \"cat\"\nfuture_key = true\n", "future_key"},
	} {
		dir := permRepo(t, tc.extra)
		if _, err := config.Load(dir); err == nil || !strings.Contains(err.Error(), tc.key) {
			t.Errorf("%s: Load error = %v, want it to name %q", tc.name, err, tc.key)
		}
		p, warns, err := config.LoadForRead(dir)
		if err != nil || p.TestCmd != "true" || len(warns) != 1 || !strings.Contains(warns[0], tc.key) {
			t.Errorf("%s: test_cmd %q, warnings %q, err %v; want one warning naming %q", tc.name, p.TestCmd, warns, err, tc.key)
		}
	}
}
func TestProjectPermissionsList(t *testing.T) {
	p, err := config.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("Load of the repository project.toml: %v", err)
	}
	want := []config.PermissionAllow{
		{Command: "go test", Options: []string{"-run", "-count", "-timeout", "-v", "-race", "-short"}},
		{Command: "go vet"},
		{Command: "go build", Options: []string{"-v"}},
		{Command: "gofmt", Options: []string{"-l", "-d"}},
		{Command: "git status", Options: []string{"--short", "-s", "--porcelain"}},
		{Command: "git diff", Options: []string{"--stat", "--name-only", "--name-status", "--cached"}},
		{Command: "git log", Options: []string{"--oneline", "--stat", "-n", "-p"}},
		{Command: "git show", Options: []string{"--stat", "--name-only", "-p"}},
		{Command: "rg", Options: []string{"-n", "-i", "-l", "-w", "-F", "-c", "-g"}},
		{Command: "ls", Options: []string{"-l", "-a", "-la", "-1"}},
		{Command: "cat"},
	}
	if !reflect.DeepEqual(p.Permissions.Allow, want) {
		t.Errorf("permissions.allow = %+v, want %+v", p.Permissions.Allow, want)
	}
}
