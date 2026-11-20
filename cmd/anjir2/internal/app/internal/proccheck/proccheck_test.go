package proccheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSameDirRelativePath proves sameDir of a relative path and its absolute
// form is true.
func TestSameDirRelativePath(t *testing.T) {
	base := t.TempDir()
	t.Chdir(base)
	if err := os.Mkdir("sub", 0o755); err != nil {
		t.Fatal(err)
	}
	abs := filepath.Join(base, "sub")
	if !sameDir("sub", abs) {
		t.Fatalf("sameDir(%q, %q) = false, want true", "sub", abs)
	}
}

// TestRepoArgsEdges proves a --repo at the very start of the remaining text and
// an empty value followed by " --flag" are both parsed exactly.
func TestRepoArgsEdges(t *testing.T) {
	if got := repoArgs(" --repo /a"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs at the start of the text = %v, want [/a]", got)
	}
	if got := repoArgs("anjir2 watchdog --repo  --dry-run"); len(got) != 1 || got[0] != "" {
		t.Fatalf("repoArgs with an empty value before --dry-run = %v, want one empty value", got)
	}
	if got := repoArgs("anjir2 watchdog --repo /a --dry-run"); len(got) != 1 || got[0] != "/a" {
		t.Fatalf("repoArgs with a value before --dry-run = %v, want [/a]", got)
	}
}

// TestCutExactLength proves a string of exactly n bytes is returned whole and
// one byte longer is cut to n.
func TestCutExactLength(t *testing.T) {
	s := strings.Repeat("a", 10)
	if got := Cut(s, 10); got != s {
		t.Fatalf("Cut of exactly n = %q, want the whole string", got)
	}
	if got := Cut(s+"b", 10); got != s {
		t.Fatalf("Cut of n+1 = %q, want the first n bytes", got)
	}
}
