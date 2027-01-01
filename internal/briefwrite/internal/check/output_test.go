package check

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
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
	if runtime.GOOS == "windows" {
		t.Skip("Windows removes .. from the path text before it follows a link")
	}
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
		if runtime.GOOS == "windows" {
			t.Skip("Windows reports a plain file where a folder is expected as not found")
		}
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
