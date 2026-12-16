package briefwrite

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/briefwrite/internal/lock"
	"github.com/mfh7/anjir/v2/internal/scratch"
)

// wantsExistsErr fails unless err's text is the existing-output refusal for the
// path out, spelled as the caller gave it.
func wantsExistsErr(t *testing.T, err error, out string) {
	t.Helper()
	wantsErr(t, err, "brief write: the output file "+out+" exists; new mode never overwrites (use --fix with --out equal to --brief for a rewrite)")
}

// symlink creates dir/name as a symbolic link to target and skips the test on a
// platform that cannot make one.
func symlink(t *testing.T, dir, name, target string) {
	t.Helper()
	if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
		t.Skipf("os.Symlink: %v", err)
	}
}

func TestCheckOutRefusesUnknownMode(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "gone", "b.md")
	tests := []struct {
		name string
		mode Mode
		want string
	}{
		{"odd mode", Mode("odd"), `brief write: unknown mode "odd"`},
		{"zero mode", Mode(""), `brief write: unknown mode ""`},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// The folder is missing too: the mode is refused first, before any
			// filesystem call.
			err := CheckOut(Request{Mode: tc.mode, Out: out})
			wantsErr(t, err, tc.want)
		})
	}
}

func TestCheckOutRefusesExistingInNewMode(t *testing.T) {
	dir := t.TempDir()
	out := writeInputFile(t, dir, "b.md", "old\n")
	err := CheckOut(Request{Mode: ModeNew, Out: out})
	wantsExistsErr(t, err, out)
}

func TestCheckOutRefusesExistingOtherInFixMode(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "brief.md", "a brief\n")
	out := writeInputFile(t, dir, "b.md", "another file\n")
	err := CheckOut(Request{Mode: ModeFix, Brief: brief, Out: out})
	wantsExistsErr(t, err, out)
}

func TestCheckOutAcceptsInPlaceFix(t *testing.T) {
	dir := t.TempDir()
	brief := writeInputFile(t, dir, "b.md", "a brief\n")
	abs := filepath.Join(dir, "b.md")
	if brief != abs {
		t.Fatalf("writeInputFile returned %q, want %q", brief, abs)
	}
	t.Chdir(dir)

	tests := []struct {
		name  string
		brief string
		out   string
	}{
		{"relative and relative", "b.md", "b.md"},
		{"relative and absolute", "b.md", abs},
		{"absolute and dot-relative", abs, "./b.md"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := CheckOut(Request{Mode: ModeFix, Brief: tc.brief, Out: tc.out}); err != nil {
				t.Fatalf("CheckOut = %v, want nil for an in-place fix", err)
			}
		})
	}
}

// TestCheckOutRefusesLexicalAlias pins that the same-file test runs on the
// filesystem, not on the path text: "link/../b.md" resolves through the link to
// alternate/b.md, another file than b.md.
func TestCheckOutRefusesLexicalAlias(t *testing.T) {
	dir := t.TempDir()
	writeInputFile(t, dir, "b.md", "the brief\n")
	if err := os.MkdirAll(filepath.Join(dir, "alternate", "sub"), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	writeInputFile(t, filepath.Join(dir, "alternate"), "b.md", "another file\n")
	symlink(t, dir, "link", "alternate/sub")
	t.Chdir(dir)

	err := CheckOut(Request{Mode: ModeFix, Brief: "b.md", Out: "link/../b.md"})
	wantsExistsErr(t, err, "link/../b.md")

	body, err := os.ReadFile(filepath.Join(dir, "alternate", "b.md"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(body) != "another file\n" {
		t.Fatalf("alternate/b.md = %q, want %q", body, "another file\n")
	}
}

// TestCheckOutAcceptsNewOutput pins that a missing output is accepted and that
// CheckOut creates nothing.
func TestCheckOutAcceptsNewOutput(t *testing.T) {
	dir := t.TempDir()
	if err := CheckOut(Request{Mode: ModeNew, Out: filepath.Join(dir, "b.md")}); err != nil {
		t.Fatalf("CheckOut = %v, want nil for a missing output", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("folder holds %d entries, want none: CheckOut creates nothing", len(entries))
	}
}

func TestCheckOutRefusesMissingFolder(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "gone")
	err := CheckOut(Request{Mode: ModeNew, Out: filepath.Join(folder, "b.md")})
	wantsErr(t, err, "brief write: the output folder "+folder+" does not exist")
}

func TestCheckOutRefusesFolderThatIsAFile(t *testing.T) {
	dir := t.TempDir()
	folder := writeInputFile(t, dir, "f", "a file, not a folder\n")
	err := CheckOut(Request{Mode: ModeNew, Out: filepath.Join(folder, "b.md")})
	wantsErr(t, err, "brief write: the output folder "+folder+" is not a folder")
}

func TestCheckOutRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target := writeInputFile(t, dir, "target.md", "a brief\n")
	symlink(t, dir, "link.md", "target.md")
	symlink(t, dir, "dangling.md", "missing.md")
	link := filepath.Join(dir, "link.md")
	dangling := filepath.Join(dir, "dangling.md")

	tests := []struct {
		name string
		req  Request
		out  string
	}{
		{"new mode", Request{Mode: ModeNew, Out: link}, link},
		{"in-place fix", Request{Mode: ModeFix, Brief: link, Out: link}, link},
		{"dangling", Request{Mode: ModeNew, Out: dangling}, dangling},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			wantsErr(t, CheckOut(tc.req), "brief write: the output "+tc.out+" is a symbolic link")
		})
	}
	if body, err := os.ReadFile(target); err != nil || string(body) != "a brief\n" {
		t.Fatalf("target.md = %q, %v; want it unchanged", body, err)
	}
}

// TestCheckOutRefusalOrder pins which refusal wins and what the stat-error text
// names: the call that failed, at the path it failed on.
func TestCheckOutRefusalOrder(t *testing.T) {
	dir := t.TempDir()
	file := writeInputFile(t, dir, "f", "a file, not a folder\n")
	symlink(t, dir, "link.md", "target.md")

	t.Run("unknown mode before a missing folder", func(t *testing.T) {
		err := CheckOut(Request{Mode: Mode("odd"), Out: filepath.Join(dir, "gone", "b.md")})
		wantsErr(t, err, `brief write: unknown mode "odd"`)
	})

	t.Run("the nearer missing folder", func(t *testing.T) {
		folder := filepath.Join(dir, "gone", "sub")
		err := CheckOut(Request{Mode: ModeNew, Out: filepath.Join(folder, "b.md")})
		wantsErr(t, err, "brief write: the output folder "+folder+" does not exist")
	})

	t.Run("a parent that is a file", func(t *testing.T) {
		err := CheckOut(Request{Mode: ModeNew, Out: filepath.Join(file, "b.md")})
		wantsErr(t, err, "brief write: the output folder "+file+" is not a folder")
	})

	t.Run("a parent path through a file", func(t *testing.T) {
		folder := filepath.Join(file, "sub")
		out := filepath.Join(folder, "b.md")
		// The parent's own stat fails with ENOTDIR, which is not not-exist.
		_, statErr := os.Stat(folder)
		if statErr == nil {
			t.Fatalf("os.Stat(%q) = nil, want an error", folder)
		}
		err := CheckOut(Request{Mode: ModeNew, Out: out})
		wantsErr(t, err, "brief write: check the output "+out+": "+statErr.Error())
	})

	t.Run("a missing brief in fix mode", func(t *testing.T) {
		out := writeInputFile(t, dir, "b.md", "another file\n")
		brief := filepath.Join(dir, "missing-brief.md")
		_, statErr := os.Stat(brief)
		if statErr == nil {
			t.Fatalf("os.Stat(%q) = nil, want an error", brief)
		}
		err := CheckOut(Request{Mode: ModeFix, Brief: brief, Out: out})
		wantsErr(t, err, "brief write: check the output "+out+": "+statErr.Error())
	})

	t.Run("a symlink before the same-file test", func(t *testing.T) {
		link := filepath.Join(dir, "link.md")
		err := CheckOut(Request{Mode: ModeFix, Brief: link, Out: link})
		wantsErr(t, err, "brief write: the output "+link+" is a symbolic link")
	})
}

// TestCheckOutPrintsPathAsGiven pins that a refusal prints the caller's own
// spelling of the path, never an absolute form of it.
func TestCheckOutPrintsPathAsGiven(t *testing.T) {
	dir := t.TempDir()
	writeInputFile(t, dir, "b.md", "old\n")
	t.Chdir(dir)

	wantsExistsErr(t, CheckOut(Request{Mode: ModeNew, Out: "b.md"}), "b.md")
	wantsErr(t, CheckOut(Request{Mode: ModeNew, Out: "gone/b.md"}), "brief write: the output folder gone does not exist")
}

// TestRunRefusesOutInsideCleanupTree checks that Run refuses an output under
// the worktrees folder or the scratch root, also through a symlinked name, a
// symlink followed by "..", or a case alias, under the lock and before the task
// row, and accepts a sibling folder whose name only starts like a root and the
// folder that holds a root.
func TestRunRefusesOutInsideCleanupTree(t *testing.T) {
	tests := []struct {
		name string
		// folder returns the output's folder, which the test creates, and the
		// root the refusal names ("" for none).
		folder func(*world) (string, string)
		held   bool // the test holds the output's lock
	}{
		{name: "worktrees folder", folder: func(w *world) (string, string) {
			return filepath.Join(w.deps.WorktreesDir, "sub"), w.deps.WorktreesDir
		}},
		{name: "scratch root", folder: func(w *world) (string, string) {
			return scratch.Root(w.repo), scratch.Root(w.repo)
		}},
		{name: "symlinked worktrees folder", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			symlink(w.t, w.dir, "link", w.deps.WorktreesDir)
			return filepath.Join(w.dir, "link"), w.deps.WorktreesDir
		}},
		// The kernel resolves link before "..", so out lands in WorktreesDir.
		{name: "dot-dot through a link", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(filepath.Join(w.deps.WorktreesDir, "sub"), 0o755); err != nil {
				w.t.Fatal(err)
			}
			symlink(w.t, w.dir, "link", filepath.Join(w.deps.WorktreesDir, "sub"))
			return filepath.Join(w.dir, "link") + string(filepath.Separator) + "..", w.deps.WorktreesDir
		}},
		{name: "case alias", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			alias := filepath.Join(w.dir, strings.ToUpper(filepath.Base(w.deps.WorktreesDir)))
			if _, err := os.Stat(alias); err != nil {
				w.t.Skipf("case-sensitive disk: %v", err)
			}
			return alias, w.deps.WorktreesDir
		}},
		{name: "sibling with the same prefix", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			return w.deps.WorktreesDir + "-other", ""
		}},
		{name: "parent of a root", folder: func(w *world) (string, string) {
			if err := os.MkdirAll(w.deps.WorktreesDir, 0o755); err != nil {
				w.t.Fatal(err)
			}
			return w.dir, ""
		}},
		// A check before lock.Take would refuse with the inside text instead.
		{name: "lock held", held: true, folder: func(w *world) (string, string) {
			return filepath.Join(w.deps.WorktreesDir, "sub"), w.deps.WorktreesDir
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := newWorld(t)
			folder, root := tc.folder(w)
			if err := os.MkdirAll(folder, 0o755); err != nil {
				t.Fatal(err)
			}
			req, in := w.newRequest("note\n")
			req.Out = folder + string(filepath.Separator) + "out.md" // not Join: it cleans ".."
			want := "brief write: the output " + req.Out + " is inside " + root + ", which brief write cleans up"
			if tc.held {
				held, err := lock.Take(req.Out)
				if err != nil {
					t.Fatalf("Take: %v", err)
				}
				t.Cleanup(func() { _ = held.Release() })
				want = fmt.Sprintf("brief write: another call is writing %s (lock %s held by pid %d)",
					req.Out, req.Out+lockSuffix, os.Getpid())
			}

			res, err := Run(context.Background(), w.deps, w.repo, testLane, testSeat, "", req, in)
			if root == "" {
				if err != nil {
					t.Fatalf("Run: %v", err)
				}
				w.wantsTask("T-1", "brief write: note.md", "closed")
				return
			}
			wantsErr(t, err, want)
			if res != (Result{}) {
				t.Errorf("Result = %+v, want the zero Result", res)
			}
			if got := w.taskCount(); got != 0 {
				t.Errorf("task count = %d, want 0", got)
			}
			if w.herdr.cwd != "" {
				t.Errorf("a pane started in %s, want none", w.herdr.cwd)
			}
			if !tc.held {
				w.wantsAbsent(req.Out + lockSuffix)
			}
		})
	}
}
