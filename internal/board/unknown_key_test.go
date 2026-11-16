package board

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBoardUsesRealProjectOnUnknownKey(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "test_cmd = \"true\"\nstall_after_minutes = 20\n[models.\"a/b\"]\nwindow = 1000\nfuture_key = 1\n"
	if err := os.WriteFile(filepath.Join(repo, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := stallFor(repo); got != 20*time.Minute {
		t.Errorf("stallFor = %v, want 20m", got)
	}
	if got := teamProject(repo).StallAfterMinutes; got != 20 {
		t.Errorf("teamProject stall = %d, want 20", got)
	}
}
