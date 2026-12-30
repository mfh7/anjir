package config_test

import (
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestLoadMinFreeDiskGB: 5 GiB when the key is absent, an explicit 0 turns the
// guard off, 0 to 1000 is accepted, and anything else is refused.
func TestLoadMinFreeDiskGB(t *testing.T) {
	p, err := loadStall(t, "")
	if err != nil || p.MinFreeDiskGB != 5 {
		t.Fatalf("absent key: MinFreeDiskGB = %d, %v; want 5", p.MinFreeDiskGB, err)
	}
	p, err = loadStall(t, "min_free_disk_gb = 0\n")
	if err != nil || p.MinFreeDiskGB != 0 {
		t.Fatalf("explicit 0: MinFreeDiskGB = %d, %v; want 0 (guard off)", p.MinFreeDiskGB, err)
	}
	p, err = loadStall(t, "min_free_disk_gb = 12\n")
	if err != nil || p.MinFreeDiskGB != 12 {
		t.Fatalf("min_free_disk_gb = 12: got %d, %v", p.MinFreeDiskGB, err)
	}
	for _, edge := range []string{"min_free_disk_gb = 1000\n"} {
		if _, err := loadStall(t, edge); err != nil {
			t.Fatalf("%q: unexpected error %v", edge, err)
		}
	}
	for _, bad := range []string{"min_free_disk_gb = -1\n", "min_free_disk_gb = 1001\n"} {
		if _, err := loadStall(t, bad); err == nil {
			t.Fatalf("%q: want a validation error", bad)
		}
	}
}

// TestRepoKeyNamesTheDefaultWorktreesDir: the worktrees folder is named by the
// repository key, so the scratch folder and the worktrees folder share one key.
func TestRepoKeyNamesTheDefaultWorktreesDir(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	repo := t.TempDir()
	home := t.TempDir()
	want := filepath.Join(home, ".anjir2", "worktrees", config.RepoKey(repo))
	if got := config.DefaultWorktreesDir(home, repo); got != want {
		t.Fatalf("DefaultWorktreesDir = %q, want %q", got, want)
	}
}
