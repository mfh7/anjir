package config_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// writeGateRepo writes a project.toml with body into a fresh temp repository.
func writeGateRepo(t *testing.T, body string) string {
	t.Helper()
	testenv.Home(t, t.TempDir())
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// TestGateConfigDefaults: no [gate] table and a table without a timeout both
// read the 30 minute default, and required defaults to false.
func TestGateConfigDefaults(t *testing.T) {
	p, err := config.Load(writeGateRepo(t, "test_cmd = \"true\"\n"))
	if err != nil {
		t.Fatalf("Load with no [gate]: %v", err)
	}
	if p.Gate.Command != "" || p.Gate.TimeoutMinutes != 30 || p.Gate.Required {
		t.Errorf("gate = %+v, want empty command, 30 minutes, not required", p.Gate)
	}

	p, err = config.Load(writeGateRepo(t, "test_cmd = \"true\"\n[gate]\ncommand = \"go test ./...\"\n"))
	if err != nil {
		t.Fatalf("Load with a gate command: %v", err)
	}
	if p.Gate.Command != "go test ./..." || p.Gate.TimeoutMinutes != 30 || p.Gate.Required {
		t.Errorf("gate = %+v, want the command, 30 minutes, not required", p.Gate)
	}

	p, err = config.Load(writeGateRepo(t, "test_cmd = \"true\"\n[gate]\ncommand = \"true\"\ntimeout_minutes = 5\nrequired = true\n"))
	if err != nil {
		t.Fatalf("Load with every gate key: %v", err)
	}
	if p.Gate.TimeoutMinutes != 5 || !p.Gate.Required {
		t.Errorf("gate = %+v, want 5 minutes and required", p.Gate)
	}
}

// TestGateConfigNegativeTimeoutRefused: an explicit timeout outside 1 to 240
// is an error, including 0 and a negative value.
func TestGateConfigNegativeTimeoutRefused(t *testing.T) {
	for _, minutes := range []int{-1, 0, 241} {
		body := fmt.Sprintf("test_cmd = \"true\"\n[gate]\ncommand = \"true\"\ntimeout_minutes = %d\n", minutes)
		dir := writeGateRepo(t, body)
		_, err := config.Load(dir)
		if err == nil {
			t.Errorf("timeout_minutes = %d: Load accepted it", minutes)
			continue
		}
		if !strings.Contains(err.Error(), fmt.Sprintf("[gate] timeout_minutes in %s", filepath.Join(dir, ".anjir2", "project.toml"))) {
			t.Errorf("timeout_minutes = %d: error %q lacks the path", minutes, err)
		}
		if !strings.Contains(err.Error(), fmt.Sprintf("must be between 1 and 240, got %d", minutes)) {
			t.Errorf("timeout_minutes = %d: error %q lacks the range message", minutes, err)
		}
	}
	for _, minutes := range []int{1, 240} {
		body := fmt.Sprintf("test_cmd = \"true\"\n[gate]\ncommand = \"true\"\ntimeout_minutes = %d\n", minutes)
		p, err := config.Load(writeGateRepo(t, body))
		if err != nil || p.Gate.TimeoutMinutes != minutes {
			t.Errorf("timeout_minutes = %d: gate = %+v, %v; want it accepted", minutes, p.Gate, err)
		}
	}
}

// TestGateConfigUnknownKey: an unknown [gate] key is an error in Load and a
// warning in LoadForRead.
func TestGateConfigUnknownKey(t *testing.T) {
	body := "test_cmd = \"true\"\n[gate]\ncommand = \"true\"\nfuture_key = 1\n"
	dir := writeGateRepo(t, body)
	_, err := config.Load(dir)
	if err == nil {
		t.Fatal("Load accepted an unknown [gate] key")
	}
	for _, want := range []string{`unknown key "future_key" in [gate]`, "it takes command, timeout_minutes or required", unknownKeyHint} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}

	p, warnings, err := config.LoadForRead(writeGateRepo(t, body))
	if err != nil {
		t.Fatalf("LoadForRead: %v", err)
	}
	if p.Gate.Command != "true" {
		t.Errorf("gate command = %q, want true", p.Gate.Command)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"future_key"`) || !strings.HasSuffix(warnings[0], unknownKeyHint) {
		t.Errorf("warnings = %q, want one naming future_key with the hint", warnings)
	}
}
