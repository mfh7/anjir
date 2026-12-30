package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// The inbox holds the seat folders (manager, architect) beside the task
// folders (T-n). Clean never removes either kind of folder, and nothing takes
// a seat folder for a task: the inbox is only ever read as <inbox>/<task id>.
func TestCleanKeepsTheSeatInboxFolders(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo, _ := cleanFixture(t, "done", "stopped")
	files := []string{
		filepath.Join(repo, ".anjir2", "inbox", "manager", "20261115T000000Z-1.md"),
		filepath.Join(repo, ".anjir2", "inbox", "architect", "20261115T000000Z-1.md"),
		filepath.Join(repo, ".anjir2", "inbox", "T-1", "1.read"),
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(f), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte("kept\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	f := &cleanFake{t: t}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})
	if _, err := a.Clean(context.Background(), repo, ""); err != nil {
		t.Fatalf("Clean: %v", err)
	}
	for _, f := range files {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("Clean removed %s: %v", f, err)
		}
	}
}
