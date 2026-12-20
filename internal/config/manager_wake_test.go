package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadManagerWake writes a project.toml with the given key lines and loads it.
func loadManagerWake(t *testing.T, lines string) (config.Project, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"go test ./...\"\n" + lines
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

// TestLoadManagerWakeKeys: absent keys load the defaults 20 and 2; a set value
// loads as itself on every edge, asserted against the returned Project, never
// inferred from the defaults.
func TestLoadManagerWakeKeys(t *testing.T) {
	p, err := loadManagerWake(t, "")
	if err != nil || p.ManagerWakeAfterMinutes != 20 || p.ManagerWakeRetries != 2 {
		t.Fatalf("absent keys: %d/%d, %v; want 20/2", p.ManagerWakeAfterMinutes, p.ManagerWakeRetries, err)
	}
	p, err = loadManagerWake(t, "manager_wake_after_minutes = 60\nmanager_wake_retries = 4\n")
	if err != nil || p.ManagerWakeAfterMinutes != 60 || p.ManagerWakeRetries != 4 {
		t.Fatalf("60/4: got %d/%d, %v", p.ManagerWakeAfterMinutes, p.ManagerWakeRetries, err)
	}
	for _, c := range []struct {
		line           string
		after, retries int
	}{
		{"manager_wake_after_minutes = 5\n", 5, 2},
		{"manager_wake_after_minutes = 720\n", 720, 2},
		{"manager_wake_retries = 0\n", 20, 0},
		{"manager_wake_retries = 5\n", 20, 5},
	} {
		p, err := loadManagerWake(t, c.line)
		if err != nil {
			t.Fatalf("%q: unexpected error %v", c.line, err)
		}
		if p.ManagerWakeAfterMinutes != c.after || p.ManagerWakeRetries != c.retries {
			t.Fatalf("%q: got %d/%d, want %d/%d", c.line, p.ManagerWakeAfterMinutes, p.ManagerWakeRetries, c.after, c.retries)
		}
	}
}

// TestManagerWakeKeysRefused: every refusal is compared as the WHOLE error
// text against its verbatim string, and manager_wake_after_minutes = 0 is
// refused, not "off". The two legal retry rows assert their loaded value:
// normalizing an explicit 0 to the default 2 fails here.
func TestManagerWakeKeysRefused(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"manager_wake_after_minutes = 0\n", "manager_wake_after_minutes must be between 5 and 720, got 0"},
		{"manager_wake_after_minutes = 4\n", "manager_wake_after_minutes must be between 5 and 720, got 4"},
		{"manager_wake_after_minutes = 721\n", "manager_wake_after_minutes must be between 5 and 720, got 721"},
		{"manager_wake_after_minutes = -1\n", "manager_wake_after_minutes must be between 5 and 720, got -1"},
		{"manager_wake_retries = 6\n", "manager_wake_retries must be between 0 and 5, got 6"},
		{"manager_wake_retries = -1\n", "manager_wake_retries must be between 0 and 5, got -1"},
	} {
		_, err := loadManagerWake(t, c.line)
		if err == nil || err.Error() != c.want {
			t.Fatalf("%q: error = %v, want exactly %q", c.line, err, c.want)
		}
	}
	for _, c := range []struct {
		line    string
		retries int
	}{
		{"manager_wake_retries = 2\n", 2},
		{"manager_wake_retries = 0\n", 0},
	} {
		p, err := loadManagerWake(t, c.line)
		if err != nil || p.ManagerWakeRetries != c.retries || p.ManagerWakeAfterMinutes != 20 {
			t.Fatalf("%q: got %d/%d, %v; want retries %d with the threshold default 20", c.line, p.ManagerWakeAfterMinutes, p.ManagerWakeRetries, err, c.retries)
		}
	}
	if _, err := loadManagerWake(t, "manager_wake_after_minutes = \"20\"\n"); err == nil {
		t.Fatal(`manager_wake_after_minutes = "20": want a non-integer refusal`)
	}
}

// TestInitWritesNoManagerWakeKeys: Init writes only its own keys; both wake
// keys stay absent, so a fresh repo loads the defaults 20 and 2 (issue
// acceptance 1: the wake rule stands with no manual nudge).
func TestInitWritesNoManagerWakeKeys(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := config.Init(dir, nil); err != nil {
		t.Fatalf("Init: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, ".anjir2", "project.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"manager_wake_after_minutes", "manager_wake_retries"} {
		if strings.Contains(string(b), key) {
			t.Errorf("Init wrote %s into project.toml:\n%s", key, b)
		}
	}
	p, err := config.Load(dir)
	if err != nil || p.ManagerWakeAfterMinutes != 20 || p.ManagerWakeRetries != 2 {
		t.Fatalf("Load after Init = %d/%d, %v; want the defaults 20/2", p.ManagerWakeAfterMinutes, p.ManagerWakeRetries, err)
	}
}
