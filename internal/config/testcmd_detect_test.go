package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// detectIn writes files (name to content) into a fresh directory and returns
// DetectTestCmd of it.
func detectIn(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return config.DetectTestCmd(dir)
}

// TestDetectNodeTestCmd: package.json's test script runs through the package
// manager its lock file names; without one, the typecheck, lint and build
// scripts it names are chained in that order; a script is never guessed.
func TestDetectNodeTestCmd(t *testing.T) {
	const test = `{"scripts": {"test": "vitest"}}`
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"npm without a lock file", map[string]string{"package.json": test}, "npm test"},
		{"npm with its lock file", map[string]string{"package.json": test, "package-lock.json": "{}"}, "npm test"},
		{"pnpm", map[string]string{"package.json": test, "pnpm-lock.yaml": ""}, "pnpm run test"},
		{"yarn", map[string]string{"package.json": test, "yarn.lock": ""}, "yarn run test"},
		{"bun binary lock", map[string]string{"package.json": test, "bun.lockb": ""}, "bun run test"},
		{"bun text lock", map[string]string{"package.json": test, "bun.lock": ""}, "bun run test"},
		{"pnpm lock wins over yarn lock", map[string]string{"package.json": test, "pnpm-lock.yaml": "", "yarn.lock": ""}, "pnpm run test"},
		{"chain of all three", map[string]string{
			"package.json":   `{"scripts": {"build": "vite build", "lint": "eslint .", "typecheck": "tsc --noEmit"}}`,
			"pnpm-lock.yaml": "",
		}, "pnpm run typecheck && pnpm run lint && pnpm run build"},
		{"chain of the named ones only", map[string]string{
			"package.json": `{"scripts": {"build": "vite build", "lint": "eslint ."}}`,
		}, "npm run lint && npm run build"},
		{"the word test outside scripts", map[string]string{
			"package.json": `{"name": "test", "scripts": {"lint": "eslint ."}}`,
		}, "npm run lint"},
		{"no script of the list", map[string]string{"package.json": `{"scripts": {"dev": "vite"}}`}, ""},
		{"no scripts", map[string]string{"package.json": `{"name": "x"}`}, ""},
		{"package.json that does not parse", map[string]string{"package.json": `{"scripts": {"test": `}, ""},
		{"a null test script is no script", map[string]string{"package.json": `{"scripts": {"test": null, "lint": "eslint ."}}`}, "npm run lint"},
		{"a blank test script is no script", map[string]string{"package.json": `{"scripts": {"test": "  ", "lint": "eslint ."}}`}, "npm run lint"},
		{"a script that is not a string is no script", map[string]string{"package.json": `{"scripts": {"lint": 3, "build": ["x"], "typecheck": {}}}`}, ""},
		{"scripts must be spelled exactly", map[string]string{"package.json": `{"Scripts": {"test": "jest"}}`}, ""},
		{"scripts that is not an object", map[string]string{"package.json": `{"scripts": ["test"]}`}, ""},
	} {
		if got := detectIn(t, tc.files); got != tc.want {
			t.Errorf("%s: DetectTestCmd = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestDetectBuildToolTestCmd: each build tool's marker file at the root gives
// its test command.
func TestDetectBuildToolTestCmd(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"maven", map[string]string{"pom.xml": "<project/>"}, "mvn -q test"},
		{"gradle with its wrapper", map[string]string{"build.gradle": "", "gradlew": ""}, "./gradlew test"},
		{"gradle kotlin without a wrapper", map[string]string{"build.gradle.kts": ""}, "gradle test"},
		{"dotnet solution", map[string]string{"app.sln": ""}, "dotnet test"},
		{"dotnet project", map[string]string{"app.csproj": "<Project/>"}, "dotnet test"},
		{"composer with a test script", map[string]string{"composer.json": `{"scripts": {"test": "phpunit"}}`}, "composer test"},
		{"composer without a test script", map[string]string{"composer.json": `{"require": {}}`}, ""},
		{"rake", map[string]string{"Gemfile": "", "Rakefile": ""}, "bundle exec rake test"},
		{"Gemfile alone", map[string]string{"Gemfile": ""}, ""},
		{"swift", map[string]string{"Package.swift": ""}, "swift test"},
		{"deno", map[string]string{"deno.json": "{}"}, "deno test"},
		{"deno with comments", map[string]string{"deno.jsonc": "{}"}, "deno test"},
		{"composer with a null test script", map[string]string{"composer.json": `{"scripts": {"test": null}}`}, ""},
	} {
		if got := detectIn(t, tc.files); got != tc.want {
			t.Errorf("%s: DetectTestCmd = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestDetectMarkersAreFiles: a directory named like a marker file is no
// marker.
func TestDetectMarkersAreFiles(t *testing.T) {
	for _, name := range []string{"pom.xml", "build.gradle", "app.sln", "app.csproj", "Package.swift", "deno.json"} {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if got := config.DetectTestCmd(dir); got != "" {
			t.Errorf("a directory %s: DetectTestCmd = %q, want empty", name, got)
		}
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"scripts": {"test": "jest"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "pnpm-lock.yaml"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := config.DetectTestCmd(dir); got != "npm test" {
		t.Errorf("a directory pnpm-lock.yaml: DetectTestCmd = %q, want %q", got, "npm test")
	}
}

// TestDetectTestCmdOrder: the markers that were detected before keep their
// place; the build tools come after them, Maven first.
func TestDetectTestCmdOrder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"go.mod before a package.json chain", map[string]string{"go.mod": "module x\n", "package.json": `{"scripts": {"lint": "eslint ."}}`}, "go test ./..."},
		{"a package.json chain before Cargo", map[string]string{"package.json": `{"scripts": {"lint": "eslint ."}}`, "Cargo.toml": ""}, "npm run lint"},
		{"package.json without scripts falls through to Cargo", map[string]string{"package.json": `{"name": "x"}`, "Cargo.toml": ""}, "cargo test"},
		{"Makefile test target before maven", map[string]string{"Makefile": "test:\n\tmvn test\n", "pom.xml": ""}, "make test"},
		{"pyproject before maven", map[string]string{"pyproject.toml": "", "pom.xml": ""}, "pytest"},
		{"maven before gradle", map[string]string{"pom.xml": "", "build.gradle": ""}, "mvn -q test"},
		{"dotnet before composer", map[string]string{"app.sln": "", "composer.json": `{"scripts": {"test": "phpunit"}}`}, "dotnet test"},
		{"composer before rake", map[string]string{"composer.json": `{"scripts": {"test": "phpunit"}}`, "Gemfile": "", "Rakefile": ""}, "composer test"},
		{"swift before deno", map[string]string{"Package.swift": "", "deno.json": "{}"}, "swift test"},
	} {
		if got := detectIn(t, tc.files); got != tc.want {
			t.Errorf("%s: DetectTestCmd = %q, want %q", tc.name, got, tc.want)
		}
	}
}
