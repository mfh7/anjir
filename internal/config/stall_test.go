package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadStall writes a project.toml with the given stall key line and loads it.
func loadStall(t *testing.T, line string) (config.Project, error) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".anjir2"), 0755); err != nil {
		t.Fatal(err)
	}
	content := "test_cmd = \"go test ./...\"\n" + line
	if err := os.WriteFile(filepath.Join(dir, ".anjir2", "project.toml"), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	return config.Load(dir)
}

func TestLoadStallAfterMinutes(t *testing.T) {
	p, err := loadStall(t, "")
	if err != nil || p.StallAfterMinutes != 10 {
		t.Fatalf("absent key: StallAfterMinutes = %d, %v; want 10", p.StallAfterMinutes, err)
	}
	p, err = loadStall(t, "stall_after_minutes = 25\n")
	if err != nil || p.StallAfterMinutes != 25 {
		t.Fatalf("stall_after_minutes = 25: got %d, %v", p.StallAfterMinutes, err)
	}
	for _, bad := range []string{"stall_after_minutes = -1\n", "stall_after_minutes = 241\n"} {
		if _, err := loadStall(t, bad); err == nil {
			t.Fatalf("%q: want a validation error", bad)
		}
	}
	for _, edge := range []string{"stall_after_minutes = 1\n", "stall_after_minutes = 240\n"} {
		if _, err := loadStall(t, edge); err != nil {
			t.Fatalf("%q: unexpected error %v", edge, err)
		}
	}
}

// An explicit 0 is a mistake, not "absent": it is refused instead of being
// silently turned into the 10 minute default.
func TestLoadStallAfterMinutesExplicitZeroIsRefused(t *testing.T) {
	_, err := loadStall(t, "stall_after_minutes = 0\n")
	if err == nil || !strings.Contains(err.Error(), "stall_after_minutes") {
		t.Fatalf("error = %v, want one naming stall_after_minutes", err)
	}
}

// Init must not write the optional keys with zero values: a project.toml that
// Init wrote loads again, and shows no stall or quota keys it did not decide.
func TestInitWritesOnlyTheKeysItDecides(t *testing.T) {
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
	for _, key := range []string{"stall_after_minutes", "quota_threshold", "quota_cmd"} {
		if strings.Contains(string(b), key) {
			t.Errorf("Init wrote %s into project.toml:\n%s", key, b)
		}
	}
	p, err := config.Load(dir)
	if err != nil || p.StallAfterMinutes != 10 || p.QuotaThreshold != 20 {
		t.Fatalf("Load after Init = %+v, %v; want the defaults 10 and 20", p, err)
	}
}
