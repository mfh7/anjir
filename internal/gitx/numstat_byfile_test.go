package gitx

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestChangedLinesByFile: every file of the diff counts under its path, a
// rename under its new path and a binary file 0, so the counts sum to
// ChangedLines of the same diff.
func TestChangedLinesByFile(t *testing.T) {
	r := repo(t)
	old := strings.Repeat("old\n", 50)
	if err := os.MkdirAll(filepath.Join(r, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r, "d", "old.txt"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, r, "add", "d/old.txt")
	git(t, r, "commit", "-m", "old file")

	wt := filepath.Join(t.TempDir(), "ticket")
	if err := AddWorktree(r, wt, "ticket", "main"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "file.txt"), []byte("changed\nmore\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	added := strings.Repeat("line\n", 40)
	if err := os.WriteFile(filepath.Join(wt, "added.txt"), []byte(added), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "blob.bin"), []byte{0, 1, 2, 0, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "mv", "d/old.txt", "d/new.txt")
	newText := old + "one more\n"
	if err := os.WriteFile(filepath.Join(wt, "d", "new.txt"), []byte(newText), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(wt, "sp ace"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wt, "sp ace", "ü.txt"), []byte("a\nb\nc\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, wt, "add", "-A")
	git(t, wt, "commit", "-m", "branch work")

	got, err := ChangedLinesByFile(wt, "main")
	if err != nil {
		t.Fatalf("ChangedLinesByFile: %v", err)
	}
	want := map[string]int{
		"file.txt":     3, // 1 deleted + 2 added
		"added.txt":    40,
		"blob.bin":     0, // binary
		"d/new.txt":    1, // renamed, one line appended
		"sp ace/ü.txt": 3,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedLinesByFile = %v, want %v", got, want)
	}
	total, err := ChangedLines(wt, "main")
	if err != nil {
		t.Fatalf("ChangedLines: %v", err)
	}
	sum := 0
	for _, n := range got {
		sum += n
	}
	if sum != total {
		t.Fatalf("sum of ChangedLinesByFile = %d, ChangedLines = %d; want equal", sum, total)
	}
	clean, err := ChangedLinesByFile(r, "main")
	if err != nil {
		t.Fatalf("ChangedLinesByFile of a clean diff: %v", err)
	}
	if clean == nil || len(clean) != 0 {
		t.Fatalf("ChangedLinesByFile of a clean diff = %v, want an empty map", clean)
	}
}

// TestChangedLinesByFileBadBase: a base that is not a ref fails with the
// command in the error.
func TestChangedLinesByFileBadBase(t *testing.T) {
	r := repo(t)
	_, err := ChangedLinesByFile(r, "no-such-ref")
	if err == nil || !strings.Contains(err.Error(), "git diff --numstat -z no-such-ref...HEAD") {
		t.Fatalf("ChangedLinesByFile bad base error = %v", err)
	}
}

// TestParseNumstatZ: the NUL form of a plain record, a rename (counted under
// the new path), a binary record and a binary rename (0, kept), and the error
// of a truncated rename.
func TestParseNumstatZ(t *testing.T) {
	cases := []struct {
		name string
		out  string
		want map[string]int
		err  string
	}{
		{name: "plain", out: "1\t0\ta.txt\x00", want: map[string]int{"a.txt": 1}},
		{name: "binary", out: "-\t-\tb.bin\x00", want: map[string]int{"b.bin": 0}},
		{name: "binary rename", out: "-\t-\t\x00old.bin\x00new.bin\x00", want: map[string]int{"new.bin": 0}},
		{name: "rename", out: "3\t2\t\x00old.txt\x00new.txt\x00", want: map[string]int{"new.txt": 5}},
		{name: "two records with a rename between", out: "1\t1\ta.go\x002\t0\t\x00b.go\x00c.go\x004\t5\td.go\x00", want: map[string]int{"a.go": 2, "c.go": 2, "d.go": 9}},
		{name: "empty", out: "", want: map[string]int{}},
		{name: "counts that are not numbers", out: "x\ty\tf\x00", want: map[string]int{}},
		{name: "truncated rename", out: "1\t0\t\x00old.txt\x00", err: "git diff --numstat -z: truncated rename record"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseNumstatZ(c.out)
			if c.err != "" {
				if err == nil || err.Error() != c.err {
					t.Fatalf("parseNumstatZ error = %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("parseNumstatZ: %v", err)
			}
			if got == nil || !reflect.DeepEqual(got, c.want) {
				t.Fatalf("parseNumstatZ = %v, want %v", got, c.want)
			}
		})
	}
}
