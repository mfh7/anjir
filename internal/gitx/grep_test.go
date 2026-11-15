package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// goRepo creates a git repository with the given Go files committed.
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
	files, err := Grep(repo, "Summary")
	if err != nil {
		t.Fatalf("Grep(Summary): %v", err)
	}
	if want := []string{"a.go", "b.go"}; !reflect.DeepEqual(files, want) {
		t.Errorf("Grep(Summary) = %v, want %v", files, want)
	}

	// No match is an empty list, not an error.
	files, err = Grep(repo, "Absent")
	if err != nil {
		t.Fatalf("Grep(Absent): %v", err)
	}
	if len(files) != 0 {
		t.Errorf("Grep(Absent) = %v, want no files", files)
	}

	// SummaryX is longer than Summary, so -w keeps it out.
	files, err = Grep(repo, "Summar")
	if err != nil {
		t.Fatalf("Grep(Summar): %v", err)
	}
	if len(files) != 0 {
		t.Errorf("Grep(Summar) = %v, want no files", files)
	}
}
