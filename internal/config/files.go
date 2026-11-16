package config

import (
	"fmt"
	"slices"

	"github.com/BurntSushi/toml"
)

// Files is the [files] table: the globs that decide what counts as a test
// file or a source file in this repository.
type Files struct {
	Tests  []string `toml:"tests"`
	Source []string `toml:"source"`
}

// maxFileGlobs and maxFileGlobBytes bound one [files] key.
const (
	maxFileGlobs     = 64
	maxFileGlobBytes = 200
)

// defaultTestGlobs is the built-in [files] tests list; a nil key gives it and
// an empty key turns it off. Rust unit tests inside src/*.rs stay "not a test file".
var defaultTestGlobs = []string{
	"**/*_test.go",
	"**/test_*.py", "**/*_test.py", "**/conftest.py",
	"**/*.test.js", "**/*.test.jsx", "**/*.test.ts", "**/*.test.tsx", "**/*.test.mjs", "**/*.test.cjs",
	"**/*.spec.js", "**/*.spec.jsx", "**/*.spec.ts", "**/*.spec.tsx",
	"**/__tests__/**",
	"**/src/test/**",
	"tests/**", "test/**", "spec/**",
	"**/*Test.java", "**/*Tests.java", "**/*Test.kt", "**/*Test.php", "**/*Tests.cs", "**/*Test.cs",
	"**/*_spec.rb", "**/*_test.rb", "**/*_test.exs", "**/*Tests.swift",
}

// defaultSourceGlobs is the built-in [files] source list; a nil key gives it
// and an empty key turns it off.
var defaultSourceGlobs = []string{
	"**/*.go",
	"**/*.py",
	"**/*.js", "**/*.jsx", "**/*.mjs", "**/*.cjs",
	"**/*.ts", "**/*.tsx",
	"**/*.rs",
	"**/*.java", "**/*.kt", "**/*.kts", "**/*.scala",
	"**/*.rb",
	"**/*.php",
	"**/*.c", "**/*.h", "**/*.cc", "**/*.cpp", "**/*.hpp",
	"**/*.cs",
	"**/*.swift", "**/*.m",
	"**/*.ex", "**/*.exs",
	"**/*.erl",
	"**/*.hs",
	"**/*.lua",
	"**/*.dart",
	"**/*.sh",
}

// TestFileGlobs returns the globs that count as test files: a nil Tests key
// gives the built-in default, and an empty but non-nil list turns them off.
func (p Project) TestFileGlobs() []string {
	if p.Files.Tests == nil {
		return slices.Clone(defaultTestGlobs)
	}
	return p.Files.Tests
}

// SourceFileGlobs returns the globs that count as source files, under the same
// nil means default and empty means off rule as TestFileGlobs.
func (p Project) SourceFileGlobs() []string {
	if p.Files.Source == nil {
		return slices.Clone(defaultSourceGlobs)
	}
	return p.Files.Source
}

// IsSource reports whether path matches the project's source globs.
func (p Project) IsSource(path string) bool {
	return PathsMatch(p.SourceFileGlobs(), []string{path})
}

// IsTest reports whether path matches the project's tests globs.
func (p Project) IsTest(path string) bool {
	return PathsMatch(p.TestFileGlobs(), []string{path})
}

// IsSourceNotTest reports whether path is a source file that is not a test
// file. A source file that also matches the tests globs counts as a test.
func (p Project) IsSourceNotTest(path string) bool {
	return p.IsSource(path) && !p.IsTest(path)
}

// checkFiles validates the [files] globs, and turns an explicit empty list
// into a non-nil empty list, which means off.
func checkFiles(p *Project, md toml.MetaData) error {
	if md.IsDefined("files", "tests") {
		if p.Files.Tests == nil {
			p.Files.Tests = []string{}
		}
		if err := checkFileGlobs("files.tests", p.Files.Tests); err != nil {
			return err
		}
	}
	if md.IsDefined("files", "source") {
		if p.Files.Source == nil {
			p.Files.Source = []string{}
		}
		if err := checkFileGlobs("files.source", p.Files.Source); err != nil {
			return err
		}
	}
	return nil
}

// checkFileGlobs validates one [files] key: at most 64 relative globs of at most
// 200 bytes, a valid path.Match pattern per segment. An error names key and glob.
func checkFileGlobs(key string, globs []string) error {
	if len(globs) > maxFileGlobs {
		return fmt.Errorf("%s in project.toml has %d globs; at most %d are allowed", key, len(globs), maxFileGlobs)
	}
	for _, g := range globs {
		if len(g) > maxFileGlobBytes {
			return fmt.Errorf("%s glob %q is longer than %d bytes", key, g, maxFileGlobBytes)
		}
		// A drive prefix is no relative path, though checkGlob lets it pass.
		if len(g) >= 2 && g[1] == ':' && (g[0] >= 'a' && g[0] <= 'z' || g[0] >= 'A' && g[0] <= 'Z') {
			return fmt.Errorf("%s glob %q has a drive letter; use a path relative to the repository root", key, g)
		}
		if err := checkGlob(g); err != nil {
			return fmt.Errorf("%s glob %q: %w", key, g, err)
		}
	}
	return nil
}
