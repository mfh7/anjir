package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// nodeChainScripts are the package.json scripts a repository without a test
// script is checked with, in this order, when it names them.
var nodeChainScripts = []string{"typecheck", "lint", "build"}

// detectNode returns the test command of a package.json repository: the
// test script through the package manager its lock file names, else the
// typecheck, lint and build scripts it names, chained; "" when the file is
// missing, does not parse, or names none of them.
func detectNode(repoRoot string) string {
	scripts := jsonScripts(filepath.Join(repoRoot, "package.json"))
	if len(scripts) == 0 {
		return ""
	}
	pm := nodePackageManager(repoRoot)
	if scripts["test"] {
		if pm == "npm" {
			return "npm test"
		}
		return pm + " run test"
	}
	var steps []string
	for _, name := range nodeChainScripts {
		if scripts[name] {
			steps = append(steps, pm+" run "+name)
		}
	}
	return strings.Join(steps, " && ")
}

// nodePackageManager names the package manager of a package.json repository
// by its lock file: pnpm, yarn, bun, else npm.
func nodePackageManager(repoRoot string) string {
	for _, lock := range []struct{ file, pm string }{
		{"pnpm-lock.yaml", "pnpm"},
		{"yarn.lock", "yarn"},
		{"bun.lockb", "bun"},
		{"bun.lock", "bun"},
	} {
		if isFile(filepath.Join(repoRoot, lock.file)) {
			return lock.pm
		}
	}
	return "npm"
}

// jsonScripts returns the names of the runnable scripts of a JSON manifest
// (package.json, composer.json): the keys of its top-level "scripts" object,
// matched exactly, whose value is a non-blank string. It is empty when the
// file is missing or does not parse, or when "scripts" is not an object.
func jsonScripts(path string) map[string]bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return nil
	}
	var scripts map[string]any
	if err := json.Unmarshal(top["scripts"], &scripts); err != nil {
		return nil
	}
	names := map[string]bool{}
	for name, v := range scripts {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			names[name] = true
		}
	}
	return names
}

// detectMore returns the test command of the build tools DetectTestCmd checks
// after Python, by their marker files at the repository root; "" for none.
func detectMore(repoRoot string) string {
	at := func(name string) bool { return isFile(filepath.Join(repoRoot, name)) }
	switch {
	case at("pom.xml"):
		return "mvn -q test"
	case at("build.gradle"), at("build.gradle.kts"):
		if at("gradlew") {
			return "./gradlew test"
		}
		return "gradle test"
	case hasRootFile(repoRoot, "*.sln"), hasRootFile(repoRoot, "*.csproj"):
		return "dotnet test"
	case jsonScripts(filepath.Join(repoRoot, "composer.json"))["test"]:
		return "composer test"
	case at("Gemfile") && at("Rakefile"):
		return "bundle exec rake test"
	case at("Package.swift"):
		return "swift test"
	case at("deno.json"), at("deno.jsonc"):
		return "deno test"
	}
	return ""
}

// isFile reports whether path is a regular file (a symlink to one counts).
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// hasRootFile reports whether a regular file at the repository root matches
// pattern.
func hasRootFile(repoRoot, pattern string) bool {
	matches, _ := filepath.Glob(filepath.Join(repoRoot, pattern))
	for _, m := range matches {
		if isFile(m) {
			return true
		}
	}
	return false
}
