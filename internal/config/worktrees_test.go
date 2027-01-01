package config_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// isDefaultWorktreesDir reports whether dir is <home>/.anjir2/worktrees/<base>-<8 lowercase hex digits>.
func isDefaultWorktreesDir(dir, home, base string) bool {
	want := regexp.MustCompile("^" + regexp.QuoteMeta(filepath.Join(home, ".anjir2", "worktrees", base)) + `-[0-9a-f]{8}$`)
	return want.MatchString(dir)
}

// writeRepo creates <parent>/<name>/.anjir2/project.toml with a test command and
// returns the repository root.
func writeRepo(t *testing.T, parent, name string) string {
	t.Helper()
	root := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(root, ".anjir2"), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, ".anjir2", "project.toml"), []byte(`test_cmd = "true"`), 0o644); err != nil {
		t.Fatalf("write project.toml: %v", err)
	}
	return root
}

func TestDefaultWorktreesDir(t *testing.T) {
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Run("same base name in two roots gives two directories", func(t *testing.T) {
		home := t.TempDir()
		a := writeRepo(t, t.TempDir(), "app")
		b := writeRepo(t, t.TempDir(), "app")
		da := config.DefaultWorktreesDir(home, a)
		db := config.DefaultWorktreesDir(home, b)
		if da == db {
			t.Fatalf("two roots named app share %q", da)
		}
		if !isDefaultWorktreesDir(da, home, "app") || !isDefaultWorktreesDir(db, home, "app") {
			t.Fatalf("dirs %q and %q are not <base>-<8 hex>", da, db)
		}
	})

	t.Run("same root twice gives the same directory", func(t *testing.T) {
		home := t.TempDir()
		root := writeRepo(t, t.TempDir(), "app")
		first := config.DefaultWorktreesDir(home, root)
		second := config.DefaultWorktreesDir(home, root)
		if first != second {
			t.Fatalf("unstable: %q then %q", first, second)
		}
	})

	t.Run("symlink to a root gives the directory of the real path", func(t *testing.T) {
		home := t.TempDir()
		realRoot := writeRepo(t, t.TempDir(), "app")
		// The link has the same base name as the real root, so only the
		// resolved path can make the two directories equal.
		link := filepath.Join(t.TempDir(), "app")
		if err := os.Symlink(realRoot, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		got := config.DefaultWorktreesDir(home, link)
		want := config.DefaultWorktreesDir(home, realRoot)
		if got != want {
			t.Fatalf("symlink dir %q, real dir %q", got, want)
		}
	})

	t.Run("symlink with another name gives the directory of the real path", func(t *testing.T) {
		home := t.TempDir()
		realRoot := writeRepo(t, t.TempDir(), "real-app")
		// The link name differs from the real folder name, so the base must
		// come from the resolved root, not from the path as given.
		link := filepath.Join(t.TempDir(), "link-x")
		if err := os.Symlink(realRoot, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		got := config.DefaultWorktreesDir(home, link)
		want := config.DefaultWorktreesDir(home, realRoot)
		if got != want {
			t.Fatalf("symlink dir %q, real dir %q", got, want)
		}
		if !isDefaultWorktreesDir(got, home, "real-app") {
			t.Fatalf("dir %q does not use the real folder name real-app", got)
		}
	})

	t.Run("hash is exactly 8 lowercase hex digits", func(t *testing.T) {
		home := t.TempDir()
		root := writeRepo(t, t.TempDir(), "app")
		dir := config.DefaultWorktreesDir(home, root)
		suffix := dir[strings.LastIndex(dir, "-")+1:]
		if !regexp.MustCompile(`^[0-9a-f]{8}$`).MatchString(suffix) {
			t.Fatalf("suffix %q is not 8 lowercase hex digits", suffix)
		}
	})

	t.Run("non-existent root does not fail and hashes the cleaned absolute path", func(t *testing.T) {
		home := t.TempDir()
		missing := filepath.Join(t.TempDir(), "gone", "..", "proj")
		got := config.DefaultWorktreesDir(home, missing)
		sum := sha256.Sum256([]byte(filepath.Clean(missing)))
		want := filepath.Join(home, ".anjir2", "worktrees", "proj-"+hex.EncodeToString(sum[:])[:8])
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestLoadWorktreesDirOverride(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())

	t.Run("explicit worktrees_dir wins over the default", func(t *testing.T) {
		root := writeRepo(t, t.TempDir(), "app")
		custom := filepath.Join(t.TempDir(), "custom")
		body := "test_cmd = \"true\"\nworktrees_dir = " + testenv.Quote(custom) + "\n"
		if err := os.WriteFile(filepath.Join(root, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := config.Load(root)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if p.WorktreesDir != custom {
			t.Fatalf("WorktreesDir = %q, want %q", p.WorktreesDir, custom)
		}
	})

	t.Run("tilde in worktrees_dir is expanded", func(t *testing.T) {
		root := writeRepo(t, t.TempDir(), "app")
		body := "test_cmd = \"true\"\nworktrees_dir = \"~/my-wt\"\n"
		if err := os.WriteFile(filepath.Join(root, ".anjir2", "project.toml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		p, err := config.Load(root)
		if err != nil {
			t.Fatalf("Load: %v", err)
		}
		if want := filepath.Join(home, "my-wt"); p.WorktreesDir != want {
			t.Fatalf("WorktreesDir = %q, want %q", p.WorktreesDir, want)
		}
	})
}
