package scopecheck

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/scopecheck/internal/langdecl"
	"github.com/mfh7/anjir/v2/internal/config"
)

// TestIsGoIdentifierEdges pins the letter ranges of isGoIdentifier: the edge
// letters of each range are accepted at the start and inside a name, the bytes
// just outside each range are refused, and a digit is refused at the start.
func TestIsGoIdentifierEdges(t *testing.T) {
	accepted := []string{"_", "a", "z", "A", "Z", "a_", "az", "aA", "aZ", "a1", "_1", "Z9"}
	for _, s := range accepted {
		if !isGoIdentifier(s) {
			t.Errorf("isGoIdentifier(%q) = false, want true", s)
		}
	}
	refused := []string{"", "`", "{", "@", "[", "a`", "a{", "a@", "a[", "1a", "1", "a-b", "a b"}
	for _, s := range refused {
		if isGoIdentifier(s) {
			t.Errorf("isGoIdentifier(%q) = true, want false", s)
		}
	}
}

// TestBriefIdentifiersDottedWord: a dotted word outside backticks gives its
// last element, a bare word outside backticks gives nothing.
func TestBriefIdentifiersDottedWord(t *testing.T) {
	if got := briefIdentifiers("change pkg.Name now"); len(got) != 1 || got[0] != "Name" {
		t.Errorf("briefIdentifiers(dotted word) = %v, want [Name]", got)
	}
	if got := briefIdentifiers("change Name now"); len(got) != 0 {
		t.Errorf("briefIdentifiers(bare word) = %v, want none", got)
	}
}

// TestScopeDefFilesCapsAtMax: a directory scope entry with more than
// scopeMaxFiles source files gives exactly scopeMaxFiles of them.
func TestScopeDefFilesCapsAtMax(t *testing.T) {
	repo := t.TempDir()
	dir := filepath.Join(repo, "pkg")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < scopeMaxFiles+1; i++ {
		name := filepath.Join(dir, fmt.Sprintf("f%03d.go", i))
		if err := os.WriteFile(name, nil, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	files := scopeDefFiles(repo, []string{"pkg"}, config.Project{})
	if len(files) != scopeMaxFiles {
		t.Fatalf("got %d files, want %d", len(files), scopeMaxFiles)
	}
	for _, f := range files {
		if !strings.HasPrefix(f, "pkg/") || !strings.HasSuffix(f, ".go") {
			t.Errorf("file %q is not a pkg source file", f)
		}
	}
}

// TestWordHitEdges: a name at the start, at the end or alone is a hit; a name
// inside a longer word is not; a first inside-word occurrence does not hide a
// later whole-word one; a missing name is no hit.
func TestWordHitEdges(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    bool
	}{
		{"at index zero", "Name rest", true},
		{"at the very end", "x Name", true},
		{"alone", "Name", true},
		{"inside a longer word", "xName", false},
		{"inside a longer word at the end", "Namex", false},
		{"inside word then whole word", "xName Name", true},
		{"missing", "nothing here", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := langdecl.WordHit(tc.content, "Name"); got != tc.want {
				t.Errorf("wordHit(%q, %q) = %v, want %v", tc.content, "Name", got, tc.want)
			}
		})
	}
}

// TestIsWordByteEdges: every edge byte of each range is a word byte, the byte
// just outside each range is not.
func TestIsWordByteEdges(t *testing.T) {
	for _, b := range []byte{'0', '9', 'a', 'z', 'A', 'Z', '_'} {
		if !langdecl.IsWordByte(b) {
			t.Errorf("isWordByte(%q) = false, want true", b)
		}
	}
	for _, b := range []byte{'/', ':', '`', '{', '@', '['} {
		if langdecl.IsWordByte(b) {
			t.Errorf("isWordByte(%q) = true, want false", b)
		}
	}
}

// TestWarnLineFiveFiles: five outside files are all named with no count, a
// sixth becomes "(+1 more)" and is not named.
func TestWarnLineFiveFiles(t *testing.T) {
	five := []string{"a/1.go", "a/2.go", "a/3.go", "a/4.go", "a/5.go"}
	line := warnLine("Name", "a/def.go", "defined in", five)
	for _, f := range five {
		if !strings.Contains(line, f) {
			t.Errorf("line %q does not name %q", line, f)
		}
	}
	if strings.Contains(line, "more") {
		t.Errorf("line %q has a more count with five files", line)
	}
	six := append(append([]string{}, five...), "a/6.go")
	line = warnLine("Name", "a/def.go", "defined in", six)
	if !strings.Contains(line, "(+1 more)") {
		t.Errorf("line %q has no (+1 more)", line)
	}
	if strings.Contains(line, "a/6.go") {
		t.Errorf("line %q names the sixth file", line)
	}
}

// TestScopeNamedPathWarningsCap: exactly scopeMaxWarningLines warnings are
// printed whole, one more gives the cap plus a "(+1 more)" line.
func TestScopeNamedPathWarningsCap(t *testing.T) {
	repo := t.TempDir()
	var paths []string
	for i := 0; i < scopeMaxWarningLines+1; i++ {
		p := fmt.Sprintf("internal/f%02d/x.go", i)
		full := filepath.Join(repo, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	scope := []string{"other"}
	atCap := scopeNamedPathWarnings(repo, strings.Join(paths[:scopeMaxWarningLines], " "), scope, nil)
	if len(atCap) != scopeMaxWarningLines {
		t.Fatalf("got %d lines at the cap, want %d: %v", len(atCap), scopeMaxWarningLines, atCap)
	}
	for _, line := range atCap {
		if strings.Contains(line, "more") {
			t.Errorf("line %q has a more count at the cap", line)
		}
	}
	over := scopeNamedPathWarnings(repo, strings.Join(paths, " "), scope, nil)
	if len(over) != scopeMaxWarningLines+1 {
		t.Fatalf("got %d lines over the cap, want %d", len(over), scopeMaxWarningLines+1)
	}
	if last := over[len(over)-1]; last != "(+1 more)" {
		t.Errorf("last line = %q, want %q", last, "(+1 more)")
	}
}
