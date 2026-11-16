package config_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// loadFilesProject loads the project.toml body with the default test command.
func loadFilesProject(t *testing.T, files string) config.Project {
	t.Helper()
	p, err := config.Load(writeProjectFile(t, "test_cmd = \"true\"\n"+files))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return p
}

// TestTestFileGlobsDefault: a project without [files] tests takes the built-in
// list, which starts with the Go pattern and covers the common languages.
func TestTestFileGlobsDefault(t *testing.T) {
	got := loadFilesProject(t, "").TestFileGlobs()
	if len(got) == 0 || got[0] != "**/*_test.go" {
		t.Fatalf("TestFileGlobs() = %q, want a list starting with **/*_test.go", got)
	}
	for _, want := range []string{
		"**/test_*.py", "**/*_test.py", "**/conftest.py",
		"**/*.test.ts", "**/*.spec.ts",
		"**/__tests__/**", "**/src/test/**",
		"tests/**", "test/**", "spec/**",
		"**/*Tests.cs", "**/*_test.rb", "**/*_test.exs", "**/*Tests.swift",
	} {
		if !contains(got, want) {
			t.Errorf("TestFileGlobs() lacks %q: %q", want, got)
		}
	}
}

// TestTestFileGlobsProjectOverride: a [files] tests list replaces the default,
// and the returned slice is a copy, so a caller cannot change the default.
func TestTestFileGlobsProjectOverride(t *testing.T) {
	p := loadFilesProject(t, "\n[files]\ntests = [\"**/*_spec.rb\", \"spec/**\"]\n")
	got := p.TestFileGlobs()
	want := []string{"**/*_spec.rb", "spec/**"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("TestFileGlobs() = %q, want %q", got, want)
	}

	first := config.Project{}.TestFileGlobs()
	first[0] = "changed"
	second := config.Project{}.TestFileGlobs()
	if second[0] != "**/*_test.go" {
		t.Fatalf("the default list was changed by a caller: %q", second[0])
	}
}

// TestTestFileGlobsEmptyListIsOff: an explicit empty list is non-nil and means
// that no file counts as a test file.
func TestTestFileGlobsEmptyListIsOff(t *testing.T) {
	p := loadFilesProject(t, "\n[files]\ntests = []\n")
	got := p.TestFileGlobs()
	if got == nil {
		t.Fatal("TestFileGlobs() is nil, want a non-nil empty list")
	}
	if len(got) != 0 {
		t.Fatalf("TestFileGlobs() = %q, want an empty list", got)
	}
}

// TestSourceFileGlobsDefault: a project without [files] source takes the
// built-in list of common languages.
func TestSourceFileGlobsDefault(t *testing.T) {
	got := loadFilesProject(t, "").SourceFileGlobs()
	if len(got) == 0 || got[0] != "**/*.go" {
		t.Fatalf("SourceFileGlobs() = %q, want a list starting with **/*.go", got)
	}
	for _, want := range []string{"**/*.py", "**/*.ts", "**/*.rs", "**/*.java", "**/*.rb", "**/*.cs", "**/*.ex", "**/*.sh"} {
		if !contains(got, want) {
			t.Errorf("SourceFileGlobs() lacks %q: %q", want, got)
		}
	}
}

// TestIsSourceNotTest: a source file that matches the tests globs counts as a
// test file, and a path that is no source file is neither.
func TestIsSourceNotTest(t *testing.T) {
	p := config.Project{}
	for _, tc := range []struct {
		path string
		want bool
	}{
		{"a.go", true},
		{"a_test.go", false},
		{"src/x.spec.ts", false},
		{"README.md", false},
	} {
		if got := p.IsSourceNotTest(tc.path); got != tc.want {
			t.Errorf("IsSourceNotTest(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

// TestProjectFileKinds: the default globs decide source and test, and an
// explicit empty source list turns source off everywhere.
func TestProjectFileKinds(t *testing.T) {
	p := config.Project{}
	for _, tc := range []struct {
		path           string
		source, isTest bool
	}{
		{"pkg/a.go", true, false},
		{"pkg/a_test.go", true, true},
		{"README.md", false, false},
	} {
		if got := p.IsSource(tc.path); got != tc.source {
			t.Errorf("IsSource(%q) = %v, want %v", tc.path, got, tc.source)
		}
		if got := p.IsTest(tc.path); got != tc.isTest {
			t.Errorf("IsTest(%q) = %v, want %v", tc.path, got, tc.isTest)
		}
	}

	off := loadFilesProject(t, "\n[files]\nsource = []\n")
	for _, path := range []string{"pkg/a.go", "pkg/a_test.go", "README.md"} {
		if off.IsSource(path) {
			t.Errorf("IsSource(%q) = true with source off, want false", path)
		}
	}
}

// TestConfigRejectsBadFileGlob: an absolute glob, one with ".." or a backslash,
// a bad pattern, or a key over its bounds is a load error naming key and glob.
func TestConfigRejectsBadFileGlob(t *testing.T) {
	long := strings.Repeat("a", 201)
	var many []string
	for range 65 {
		many = append(many, "**/*.go")
	}
	quoted := func(globs []string) string {
		var b strings.Builder
		for i, g := range globs {
			if i > 0 {
				b.WriteString(", ")
			}
			b.WriteString("'" + g + "'")
		}
		return "[" + b.String() + "]"
	}
	for _, key := range []string{"tests", "source"} {
		for _, tc := range []struct {
			name  string
			globs []string
			want  string
		}{
			{"absolute", []string{"/src/**/*.go"}, "/src/**/*.go"},
			{"drive", []string{"C:/src/**/*.go"}, "C:/src/**/*.go"},
			{"drive relative", []string{"C:*.go"}, "C:*.go"},
			{"dot dot", []string{"a/../b.go"}, "a/../b.go"},
			// %q prints the backslash escaped, as the glob is named.
			{"backslash", []string{`a\b.go`}, `a\\b.go`},
			{"bad bracket", []string{"a[.go"}, "a[.go"},
			{"too many", many, "files." + key},
			{"too long", []string{long}, "longer than 200"},
		} {
			body := "\n[files]\n" + key + " = " + quoted(tc.globs) + "\n"
			_, err := config.Load(writeProjectFile(t, "test_cmd = \"true\"\n"+body))
			if err == nil {
				t.Fatalf("%s %s: Load succeeded, want an error", key, tc.name)
			}
			if !strings.Contains(err.Error(), "files."+key) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%s %s: Load error = %v, want it to name files.%s and %s", key, tc.name, err, key, tc.want)
			}
		}
	}
}

// TestFileGlobsZeroProjectIsDefault: a Project built without Load gets the
// defaults, and a loaded empty list turns every test file into a non-test.
func TestFileGlobsZeroProjectIsDefault(t *testing.T) {
	loaded := loadFilesProject(t, "")
	zero := config.Project{}
	if want := loaded.TestFileGlobs(); !reflect.DeepEqual(zero.TestFileGlobs(), want) {
		t.Errorf("zero TestFileGlobs() = %q, want the default %q", zero.TestFileGlobs(), want)
	}
	if want := loaded.SourceFileGlobs(); !reflect.DeepEqual(zero.SourceFileGlobs(), want) {
		t.Errorf("zero SourceFileGlobs() = %q, want the default %q", zero.SourceFileGlobs(), want)
	}

	off := loadFilesProject(t, "\n[files]\ntests = []\n")
	if off.Files.Tests == nil || len(off.Files.Tests) != 0 {
		t.Fatalf("Files.Tests = %#v, want a non-nil empty list", off.Files.Tests)
	}
	if !off.IsSourceNotTest("a_test.go") {
		t.Error("IsSourceNotTest(a_test.go) = false with tests off, want true")
	}
}

// contains reports whether list holds want.
func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
