package testenv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// exactForm is a TestMain of the form every directory outside internal/testenv
// must hold.
const exactForm = `package fake

import (
	"os"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}
`

// localForm is the exact form of internal/testenv itself.
const localForm = `package testenv

import (
	"os"
	"testing"
)

func Main(m *testing.M) int { return m.Run() }

func TestMain(m *testing.M) {
	os.Exit(Main(m))
}
`

// fakeRoot makes a temp module root with a go.mod in it.
func fakeRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fake\n\ngo 1.21\n")
	return root
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("creating %s: %v", dir, err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}

// TestGuardRejectsNestedTestenvName pins that the local Main(m) form passes
// only in the module's own internal/testenv, not in x/internal/testenv.
func TestGuardRejectsNestedTestenvName(t *testing.T) {
	root := fakeRoot(t)
	dir := filepath.Join(root, "x", "internal", "testenv")
	writeFile(t, dir, "home_main_test.go", localForm)

	problems := checkDir(root, dir, testFilesIn(dir))
	if len(problems) != 1 {
		t.Fatalf("got %q, want one problem", problems)
	}
	if !strings.Contains(problems[0], "x/internal/testenv/home_main_test.go") {
		t.Errorf("problem %q does not name x/internal/testenv/home_main_test.go", problems[0])
	}
}

// TestGuardAllowsModuleTestenv pins that the module's own internal/testenv
// passes with the local Main(m) form.
func TestGuardAllowsModuleTestenv(t *testing.T) {
	root := fakeRoot(t)
	dir := filepath.Join(root, "internal", "testenv")
	writeFile(t, dir, "home_main_test.go", localForm)

	if problems := checkDir(root, dir, testFilesIn(dir)); len(problems) != 0 {
		t.Fatalf("got %q, want none", problems)
	}
}

// TestGuardFailureLinesNameTheFile pins the whole text of each failure line,
// so a developer is told which file to create or fix.
func TestGuardFailureLinesNameTheFile(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  string
	}{
		{
			name:  "missing",
			files: map[string]string{"fake_test.go": "package fake\n\nimport \"testing\"\n\nfunc TestFoo(t *testing.T) {}\n"},
			want:  "pkg: missing TestMain; add pkg/home_main_test.go with func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }",
		},
		{
			name:  "doubled",
			files: map[string]string{"a_test.go": exactForm, "b_test.go": exactForm},
			want:  "pkg: 2 TestMain (a_test.go, b_test.go); keep one, in pkg/home_main_test.go",
		},
		{
			name:  "wrong_form",
			files: map[string]string{"a_test.go": "package fake\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestMain(m *testing.M) {\n\tos.Exit(m.Run())\n}\n"},
			want:  "pkg/a_test.go: TestMain is not exactly os.Exit(testenv.Main(m)); replace it with pkg/home_main_test.go holding that form",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			root := fakeRoot(t)
			dir := filepath.Join(root, "pkg")
			for name, content := range tt.files {
				writeFile(t, dir, name, content)
			}

			problems := checkDir(root, dir, testFilesIn(dir))
			if len(problems) != 1 {
				t.Fatalf("got %q, want one problem", problems)
			}
			if problems[0] != tt.want {
				t.Errorf("got  %q\nwant %q", problems[0], tt.want)
			}
			if !strings.Contains(problems[0], "pkg/home_main_test.go") {
				t.Errorf("problem %q does not name pkg/home_main_test.go", problems[0])
			}
		})
	}
}
