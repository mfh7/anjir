package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// goRepo creates a git repository with the given files committed.
func goRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	git(t, dir, "init", "-b", "main")
	git(t, dir, "config", "user.name", "Test")
	git(t, dir, "config", "user.email", "test@example.com")
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-m", "base")
	return dir
}

func TestGrepWholeWord(t *testing.T) {
	repo := goRepo(t, map[string]string{
		"a.go": "package a\n\nfunc Summary() {}\n",
		"b.go": "package b\n\nfunc Use() { Summary() }\n",
		"c.md": "# Summary of things\n",
	})

	// A match: the two Go files, not the markdown note.
	files, err := Grep(repo, "Summary", suffixKinds{source: []string{".go"}})
	if err != nil {
		t.Fatalf("Grep(Summary): %v", err)
	}
	if want := []string{"a.go", "b.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("Grep(Summary) = %v, want %v", files, want)
	}

	// No match is an empty list, not an error.
	files, err = Grep(repo, "Absent", suffixKinds{source: []string{".go"}})
	if err != nil {
		t.Fatalf("Grep(Absent): %v", err)
	}
	if len(files) != 0 {
		t.Errorf("Grep(Absent) = %v, want no files", files)
	}

	// SummaryX is longer than Summary, so -w keeps it out.
	files, err = Grep(repo, "Summar", suffixKinds{source: []string{".go"}})
	if err != nil {
		t.Fatalf("Grep(Summar): %v", err)
	}
	if len(files) != 0 {
		t.Errorf("Grep(Summar) = %v, want no files", files)
	}
}

// suffixKinds is a FileKinds fake: a path is a source or test file when it
// ends with one of the suffixes.
type suffixKinds struct {
	source []string
	test   []string
}

func (k suffixKinds) IsSource(p string) bool { return hasSuffix(p, k.source) }
func (k suffixKinds) IsTest(p string) bool   { return hasSuffix(p, k.test) }

func hasSuffix(p string, suffixes []string) bool {
	for _, s := range suffixes {
		if strings.HasSuffix(p, s) {
			return true
		}
	}
	return false
}

// TestGrepKinds: the kinds decide which hits are kept, and a binary file is
// skipped.
func TestGrepKinds(t *testing.T) {
	repo := goRepo(t, map[string]string{
		"a.py":      "Summary = 1\n",
		"a_test.go": "package a\n\nfunc TestSummary(t *testing.T) { Summary() }\n",
		"notes.md":  "# Summary\n",
		"bin.py":    "Summary\x00\n",
	})
	kinds := suffixKinds{source: []string{".py", ".go"}, test: []string{"_test.go"}}
	files, err := Grep(repo, "Summary", kinds)
	if err != nil {
		t.Fatalf("Grep(Summary): %v", err)
	}
	if want := []string{"a.py", "a_test.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("Grep(Summary) = %v, want %v", files, want)
	}
}

// TestGrepNilKinds: no kinds is an error, not an empty list.
func TestGrepNilKinds(t *testing.T) {
	repo := goRepo(t, map[string]string{"a.go": "package a\n\nfunc Summary() {}\n"})
	_, err := Grep(repo, "Summary", nil)
	if err == nil || !strings.Contains(err.Error(), "no file patterns") {
		t.Fatalf("Grep with nil kinds = %v, want the no file patterns error", err)
	}
}

// TestGrepFixedText: a fixed string with spaces and regexp bytes is matched as
// written, inside a longer word too, and a near miss is not matched.
func TestGrepFixedText(t *testing.T) {
	const phrase = `a.b (c)*`
	repo := goRepo(t, map[string]string{
		"a.go":     "package a\n\nvar s = \"" + phrase + "\"\n",
		"b.go":     "package b\n\nvar s = \"x" + phrase + "y\"\n",
		"near.go":  "package near\n\nvar s = \"aXb (c)*\"\n",
		"notes.md": "# " + phrase + "\n",
	})
	files, err := GrepFixed(repo, phrase, suffixKinds{source: []string{".go"}})
	if err != nil {
		t.Fatalf("GrepFixed: %v", err)
	}
	if want := []string{"a.go", "b.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("GrepFixed(%q) = %v, want %v", phrase, files, want)
	}

	// No match is an empty list, not an error.
	files, err = GrepFixed(repo, "a.b (c)+", suffixKinds{source: []string{".go"}})
	if err != nil {
		t.Fatalf("GrepFixed(near miss): %v", err)
	}
	if len(files) != 0 {
		t.Errorf("GrepFixed(near miss) = %v, want no files", files)
	}
}

// TestGrepFixedKinds: the kinds decide which hits are kept, and a binary file
// is skipped, as for Grep.
func TestGrepFixedKinds(t *testing.T) {
	const phrase = `a.b (c)*`
	repo := goRepo(t, map[string]string{
		"a.py":      phrase + " = 1\n",
		"a_test.go": "package a\n\nconst s = \"" + phrase + "\"\n",
		"notes.md":  "# " + phrase + "\n",
		"bin.py":    phrase + "\x00\n",
	})
	kinds := suffixKinds{source: []string{".py", ".go"}, test: []string{"_test.go"}}
	files, err := GrepFixed(repo, phrase, kinds)
	if err != nil {
		t.Fatalf("GrepFixed: %v", err)
	}
	if want := []string{"a.py", "a_test.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("GrepFixed(%q) = %v, want %v", phrase, files, want)
	}
}

// TestGrepFixedNilKinds: no kinds is an error, not an empty list.
func TestGrepFixedNilKinds(t *testing.T) {
	repo := goRepo(t, map[string]string{"a.go": "package a\n\nvar s = `a.b (c)*`\n"})
	_, err := GrepFixed(repo, "a.b (c)*", nil)
	if err == nil || !strings.Contains(err.Error(), "no file patterns") {
		t.Fatalf("GrepFixed with nil kinds = %v, want the no file patterns error", err)
	}
}
