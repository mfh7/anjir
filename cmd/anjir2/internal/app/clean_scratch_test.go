package app_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// TestCleanRemovesFinishedScratchAndKeepsOpenOnes: clean removes the scratch
// folders of done, stopped and closed tasks that a run left behind, and keeps
// the folders of working, review and open tasks.
func TestCleanRemovesFinishedScratchAndKeepsOpenOnes(t *testing.T) {
	// TMPDIR is the test's temp root, so the real temp dir is never touched.
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	repo, _ := cleanFixture(t, "done", "stopped", "closed", "working", "open")
	ids := []string{"T-1", "T-2", "T-3", "T-4", "T-5"}
	for _, id := range ids {
		dir, err := scratch.Create(repo, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	f := &cleanFake{t: t, closeEr: map[string]error{}}
	a := app.New(app.Opts{Herdr: f, HerdrBin: noRealHerdr})

	if _, err := a.Clean(context.Background(), repo, ""); err != nil {
		t.Fatalf("Clean: %v", err)
	}
	for _, id := range []string{"T-1", "T-2", "T-3"} {
		if _, err := os.Stat(scratch.Dir(repo, id)); !os.IsNotExist(err) {
			t.Errorf("finished task %s: scratch folder still there (stat: %v)", id, err)
		}
	}
	for _, id := range []string{"T-4", "T-5"} {
		if _, err := os.Stat(filepath.Join(scratch.Dir(repo, id), "scratch.txt")); err != nil {
			t.Errorf("open task %s: scratch folder was removed: %v", id, err)
		}
	}
}

// TestCloseRemovesALeftoverScratchOfAStoppedTask: a stopped task whose folder
// was left behind loses it when it is closed.
func TestCloseRemovesALeftoverScratchOfAStoppedTask(t *testing.T) {
	t.Setenv("TMPDIR", filepath.Dir(t.TempDir()))
	repo, _ := cleanFixture(t, "stopped")
	dir, err := scratch.Create(repo, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "scratch.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := app.New(app.Opts{}).Close(repo, "T-1", "done with it"); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("closed task kept its scratch folder (stat: %v)", err)
	}
}
