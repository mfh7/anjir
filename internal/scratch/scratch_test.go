package scratch

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// repo is a repository path that need not exist: RepoKey then uses the path as
// it is.
const repo = "/anjir2-scratch-test/demo"

// setTemp points TMPDIR at a fresh folder under the test's temp dir, so no test
// touches the real temp dir, and returns it.
func setTemp(t *testing.T) string {
	t.Helper()
	tmp := filepath.Join(t.TempDir(), "tmp")
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	return tmp
}

// writeFile writes content to path, creating its parent folder.
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// wantContent fails unless path still holds content: a refused or failed
// removal must delete nothing.
func wantContent(t *testing.T, path, content string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != content {
		t.Fatalf("%s = %q, %v; want it kept with %q", path, data, err, content)
	}
}

func TestCreateMakesTheTaskFolderUnderTheTempDir(t *testing.T) {
	tmp := setTemp(t)
	dir, err := Create(repo, "T-1")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	want := filepath.Join(tmp, "anjir2-"+config.RepoKey(repo), "T-1")
	if dir != want {
		t.Fatalf("Create = %q, want %q", dir, want)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("scratch folder not made: %v", err)
	}
	if again, err := Create(repo, "T-1"); err != nil || again != dir {
		t.Fatalf("second Create = %q, %v; want the same folder", again, err)
	}
}

// TestRemoveDeletesAReadOnlyTree: Go module caches are read-only, so the tree
// has read-only folders and files. A symlink out of the folder is not followed:
// its target stays.
func TestRemoveDeletesAReadOnlyTree(t *testing.T) {
	setTemp(t)
	dir, err := Create(repo, "T-1")
	if err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(dir, "gomod", "pkg")
	writeFile(t, filepath.Join(inner, "mod.a"), "module")
	if err := os.Chmod(filepath.Join(inner, "mod.a"), 0o444); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "keep.txt")
	writeFile(t, outside, "keep")
	if err := os.Symlink(outside, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(inner, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Join(dir, "gomod"), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = filepath.Walk(dir, func(p string, info os.FileInfo, err error) error {
			if err == nil && info.IsDir() {
				_ = os.Chmod(p, 0o755)
			}
			return nil
		})
	})

	if err := Remove(repo, "T-1"); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("scratch folder still there (stat: %v)", err)
	}
	wantContent(t, outside, "keep")
}

func TestRemoveOfAMissingFolderIsNothing(t *testing.T) {
	setTemp(t)
	if err := Remove(repo, "T-9"); err != nil {
		t.Fatalf("Remove of a missing folder: %v", err)
	}
}

// TestRemoveRefusesWhatIsNotTheTaskFolder: a folder outside the temp dir, a
// symlink out of it, and a base name that is not the task id are each refused,
// and nothing is deleted.
func TestRemoveRefusesWhatIsNotTheTaskFolder(t *testing.T) {
	t.Run("outside the temp dir", func(t *testing.T) {
		setTemp(t)
		outside := t.TempDir() // a sibling of tmp, not under it
		writeFile(t, filepath.Join(outside, "T-1", "keep.txt"), "keep")
		if err := os.Symlink(outside, Root(repo)); err != nil {
			t.Fatal(err)
		}
		err := Remove(repo, "T-1")
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Remove = %v, want ErrRefused", err)
		}
		wantContent(t, filepath.Join(outside, "T-1", "keep.txt"), "keep")
	})
	t.Run("symlink out of the temp dir", func(t *testing.T) {
		setTemp(t)
		victim := filepath.Join(t.TempDir(), "victim")
		writeFile(t, filepath.Join(victim, "keep.txt"), "keep")
		if err := os.MkdirAll(Root(repo), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, Dir(repo, "T-1")); err != nil {
			t.Fatal(err)
		}
		err := Remove(repo, "T-1")
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Remove = %v, want ErrRefused", err)
		}
		wantContent(t, filepath.Join(victim, "keep.txt"), "keep")
	})
	t.Run("base name is not the task id", func(t *testing.T) {
		setTemp(t)
		if _, err := Create(repo, "T-2"); err != nil {
			t.Fatal(err)
		}
		writeFile(t, filepath.Join(Dir(repo, "T-2"), "keep.txt"), "keep")
		if err := os.Symlink(Dir(repo, "T-2"), Dir(repo, "T-1")); err != nil {
			t.Fatal(err)
		}
		err := Remove(repo, "T-1")
		if !errors.Is(err, ErrRefused) {
			t.Fatalf("Remove = %v, want ErrRefused", err)
		}
		wantContent(t, filepath.Join(Dir(repo, "T-2"), "keep.txt"), "keep")
	})
}

// TestWithEnvPutsTMPDIRFirst: the exported env wrap is the one launch prefix
// the flow and a hand seat share.
func TestWithEnvPutsTMPDIRFirst(t *testing.T) {
	argv := []string{"agent", "--prompt", "x"}
	got := WithEnv(argv, "/tmp/scratch")
	want := []string{"env", "TMPDIR=/tmp/scratch", "agent", "--prompt", "x"}
	if len(got) != len(want) {
		t.Fatalf("WithEnv = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("WithEnv = %v, want %v", got, want)
		}
	}
}

// TestRemoveRoundKeepsTheTaskFolder: the end of a round deletes the round's
// folder and nothing in the task's own; the end of the task deletes both.
func TestRemoveRoundKeepsTheTaskFolder(t *testing.T) {
	setTemp(t)
	own := filepath.Join(Dir(repo, "T-1"), ".review", "mine.txt")
	other := filepath.Join(RoundDir(repo, "T-2"), "keep.txt")
	round, err := CreateRound(repo, "T-1")
	if err != nil || round != RoundDir(repo, "T-1") || filepath.Dir(round) != Root(repo) {
		t.Fatalf("CreateRound = %q, %v; want a folder of its own in %q", round, err, Root(repo))
	}
	for _, step := range []struct {
		name   string
		remove func(repo, id string) error
	}{{"round", RemoveRound}, {"round again", RemoveRound}, {"task", Remove}} {
		if step.name != "round again" {
			writeFile(t, filepath.Join(round, "copy", "a.o"), "built")
		}
		writeFile(t, own, "keep")
		writeFile(t, other, "keep")
		if err := step.remove(repo, "T-1"); err != nil {
			t.Fatalf("%s: %v", step.name, err)
		}
		if _, err := os.Lstat(round); !os.IsNotExist(err) {
			t.Fatalf("%s: the round's folder is still there (lstat: %v)", step.name, err)
		}
		wantContent(t, other, "keep")
		if step.name != "task" {
			wantContent(t, own, "keep")
		} else if _, err := os.Lstat(Dir(repo, "T-1")); !os.IsNotExist(err) {
			t.Fatalf("the task's folder is still there (lstat: %v)", err)
		}
	}
	target := t.TempDir()
	writeFile(t, filepath.Join(target, "foreign.txt"), "keep")
	if err := os.Symlink(target, round); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRound(repo, "T-1"); !errors.Is(err, ErrRefused) {
		t.Fatalf("RemoveRound of a link = %v, want ErrRefused", err)
	}
	if dir, err := CreateRound(repo, "T-1"); err == nil {
		t.Fatalf("CreateRound over a link = %q, want an error", dir)
	}
	wantContent(t, filepath.Join(target, "foreign.txt"), "keep")
}
