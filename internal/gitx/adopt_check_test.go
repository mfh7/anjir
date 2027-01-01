package gitx

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// TestSameFiles compares the entries of a main directory with the same entries
// of a worktree directory: the answer names each path that differs, in input
// order, and neither directory is written.
func TestSameFiles(t *testing.T) {
	tests := []struct {
		name        string
		windowsSkip string
		// build writes the case's entries in the main directory and in the
		// worktree directory.
		build func(t *testing.T, main, wt string)
		paths []string
		want  []string
	}{
		{
			name: "same bytes",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "a.txt", "x\n")
				writeFile(t, wt, "a.txt", "x\n")
			},
			paths: []string{"a.txt"},
		},
		{
			name: "different bytes",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "a.txt", "a\n")
				writeFile(t, wt, "a.txt", "b\n")
			},
			paths: []string{"a.txt"},
			want:  []string{"a.txt"},
		},
		{
			name:        "different permission bit",
			windowsSkip: "Windows has no permission bits",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "a.txt", "x\n")
				writeFile(t, wt, "a.txt", "x\n")
				if err := os.Chmod(filepath.Join(main, "a.txt"), 0o644); err != nil {
					t.Fatalf("chmod main a.txt: %v", err)
				}
				if err := os.Chmod(filepath.Join(wt, "a.txt"), 0o755); err != nil {
					t.Fatalf("chmod worktree a.txt: %v", err)
				}
			},
			paths: []string{"a.txt"},
			want:  []string{"a.txt"},
		},
		{
			name: "file vs symlink",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "a.txt", "x\n")
				link(t, wt, "a.txt", "a.txt")
			},
			paths: []string{"a.txt"},
			want:  []string{"a.txt"},
		},
		{
			name: "different link target",
			build: func(t *testing.T, main, wt string) {
				link(t, main, "l", "t1")
				link(t, wt, "l", "t2")
			},
			paths: []string{"l"},
			want:  []string{"l"},
		},
		{
			name: "same link target",
			build: func(t *testing.T, main, wt string) {
				link(t, main, "l", "t1")
				link(t, wt, "l", "t1")
			},
			paths: []string{"l"},
		},
		{
			name: "absent in the worktree",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "a.txt", "x\n")
			},
			paths: []string{"a.txt"},
			want:  []string{"a.txt"},
		},
		{
			name: "absent in main",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, wt, "a.txt", "x\n")
			},
			paths: []string{"a.txt"},
			want:  []string{"a.txt"},
		},
		{
			name:  "absent on both",
			build: func(t *testing.T, main, wt string) {},
			paths: []string{"a.txt"},
		},
		{
			name: "several paths",
			build: func(t *testing.T, main, wt string) {
				writeFile(t, main, "same.txt", "s\n")
				writeFile(t, wt, "same.txt", "s\n")
				writeFile(t, main, "diff.txt", "a\n")
				writeFile(t, wt, "diff.txt", "b\n")
				writeFile(t, main, "gone.txt", "g\n")
			},
			paths: []string{"same.txt", "diff.txt", "gone.txt"},
			want:  []string{"diff.txt", "gone.txt"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if runtime.GOOS == "windows" && tc.windowsSkip != "" {
				t.Skip(tc.windowsSkip)
			}
			main, wt := t.TempDir(), t.TempDir()
			tc.build(t, main, wt)
			mainBefore, wtBefore := snapshotPaths(t, main, tc.paths), snapshotPaths(t, wt, tc.paths)
			differ, err := SameFiles(main, wt, tc.paths)
			if err != nil {
				t.Fatalf("SameFiles = %v, want no error", err)
			}
			if !slices.Equal(differ, tc.want) {
				t.Fatalf("differ = %q, want %q", differ, tc.want)
			}
			if got := snapshotPaths(t, main, tc.paths); !slices.Equal(got, mainBefore) {
				t.Fatalf("main = %v, want it unchanged at %v", got, mainBefore)
			}
			if got := snapshotPaths(t, wt, tc.paths); !slices.Equal(got, wtBefore) {
				t.Fatalf("worktree = %v, want it unchanged at %v", got, wtBefore)
			}
		})
	}

	t.Run("non-local path refused", func(t *testing.T) {
		for _, path := range []string{"../x", "/etc/passwd"} {
			main, wt := t.TempDir(), t.TempDir()
			writeFile(t, main, "a.txt", "x\n")
			writeFile(t, wt, "a.txt", "x\n")
			mainBefore, wtBefore := snapshotPaths(t, main, []string{"a.txt"}), snapshotPaths(t, wt, []string{"a.txt"})
			differ, err := SameFiles(main, wt, []string{"a.txt", path})
			if err == nil || !strings.Contains(err.Error(), "the path escapes") {
				t.Fatalf("SameFiles with %q = %v, want the escape error", path, err)
			}
			if differ != nil {
				t.Fatalf("differ = %q, want nil beside the error", differ)
			}
			if got := snapshotPaths(t, main, []string{"a.txt"}); !slices.Equal(got, mainBefore) {
				t.Fatalf("main a.txt = %v, want it unchanged at %v", got, mainBefore)
			}
			if got := snapshotPaths(t, wt, []string{"a.txt"}); !slices.Equal(got, wtBefore) {
				t.Fatalf("worktree a.txt = %v, want it unchanged at %v", got, wtBefore)
			}
		}
	})

	t.Run("symlinked parent", func(t *testing.T) {
		main, wt := t.TempDir(), t.TempDir()
		if err := os.MkdirAll(filepath.Join(main, "out"), 0o755); err != nil {
			t.Fatalf("mkdir out: %v", err)
		}
		writeFile(t, main, "out/f", "f\n")
		elsewhere := t.TempDir()
		writeFile(t, elsewhere, "f", "f\n")
		elsewhereBefore := snapshotPaths(t, elsewhere, []string{"f"})
		if err := os.Symlink(elsewhere, filepath.Join(wt, "out")); err != nil {
			t.Fatalf("symlink out: %v", err)
		}
		differ, err := SameFiles(main, wt, []string{"out/f"})
		if err == nil || !strings.Contains(err.Error(), "path escapes from parent") {
			t.Fatalf("SameFiles through a symlinked parent = %v, want the escape error", err)
		}
		if differ != nil {
			t.Fatalf("differ = %q, want nil beside the error", differ)
		}
		if got := snapshotPaths(t, elsewhere, []string{"f"}); !slices.Equal(got, elsewhereBefore) {
			t.Fatalf("link target f = %v, want it unchanged at %v", got, elsewhereBefore)
		}
	})
}

// link creates a symbolic link name in dir that points at target.
func link(t *testing.T, dir, name, target string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Fatalf("symlink %s: %v", name, err)
	}
}
