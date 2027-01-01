// Package depcheck provides a test that verifies dependency direction rules.
// Lower packages must not import higher packages.
// Dependency direction: (cmd, api) -> app -> watchdog/loop -> (flow, watchdog) -> (tier, report, decide, quota, usage) -> (ledger, herdr, harness, gitx, config, plan)
package depcheck

import (
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
)

// Dependency levels from highest to lowest.
// Higher levels can import lower levels, but not vice versa.
// Each key is the package's directory relative to the module root.
var dependencyLevels = map[string]int{
	"cmd/anjir2":                                6,
	"cmd/herdrcheck":                            6,
	"cmd/anjir2/internal/api":                   6,
	"cmd/anjir2/internal/app":                   5,
	"internal/flow":                             3,
	"cmd/anjir2/internal/app/internal/watchdog": 3,
	"cmd/anjir2/internal/app/internal/tier":     2,
	"internal/report":                           2,
	"internal/decide":                           2,
	"internal/quota":                            2,
	"internal/usage":                            2,
	"internal/board":                            2,
	// deliver sends one message to a seat by its harness path, with the inbox
	// fallback; it reads herdr and ledger settings through small interfaces only.
	"internal/deliver": 2,
	// board/view is the drawing and the live loop of the board; it sits above
	// board and term, so board must not import it.
	"cmd/anjir2/internal/view":    3,
	"internal/install":            2,
	"internal/occupancy":          2,
	"internal/flow/internal/plan": 1,
	"internal/ledger":             1,
	"internal/herdr":              1,
	"internal/harness":            1,
	"internal/gitx":               1,
	"internal/config":             1,
	// winpipe dials Windows named pipes and checks a pipe's owner; it imports
	// the standard library only, so it sits at level 1 with herdr, which uses it.
	"internal/winpipe": 1,
	// rules is the user layer of rules: the file and its history; it fits neither
	// config (per repo) nor ledger (storage only), so it sits at level 1.
	"internal/rules":           1,
	"internal/ctxmeter":        1,
	"cmd/anjir2/internal/term": 1,
	// pick is the pick list of init and set (MODELPICK): it imports term, so it
	// sits one level above it.
	"cmd/anjir2/internal/pick": 2,
	// disk reads the free space of a path (syscall.Statfs) and imports nothing
	// of ours; the disk guard of anjir2 run and the watchdog uses it.
	"internal/disk": 1,
	// scratch owns the per-task scratch folder: it creates and removes it. It
	// imports config only, for the repository key, so it sits at level 1 (level 0
	// is for test helpers and assets, which import nothing of ours).
	"internal/scratch": 1,
	// cmdline splits a command line and names a program the way each system does; it imports the standard library only.
	"internal/cmdline": 1,
	// proc lists the processes of the machine (one ps call on macOS and Linux, a
	// Toolhelp snapshot on Windows) and builds the process tree; it imports the
	// standard library only, so it sits at level 1.
	"internal/proc": 1,
	// stopreq sends and listens for the stop request of another process: a
	// signal on macOS and Linux, a named event on Windows. It imports the
	// standard library only, so it sits at level 1.
	"internal/stopreq": 1,
	// remotetest runs one command on a commit on an SSH host; it imports gitx
	// (level 1) and the standard library only, so it sits at level 1.
	"internal/remotetest": 1,
	// reap stops the processes a stopped task leaves running; it imports proc
	// (level 1), so it sits at level 2, below flow and app, which call it.
	"internal/reap": 2,
	// briefwrite runs one brief-writing call; it imports config, ledger, gitx,
	// harness, herdr, report and scratch, so it sits at level 3.
	"internal/briefwrite": 3,
	// briefwrite/internal/lock is the collision lock of a brief-writing call. It
	// imports proc (level 1) for the liveness probe, so it sits at level 1.
	"internal/briefwrite/internal/lock": 1,
	// briefwrite/internal/check holds the stateless checks of a brief-writing
	// call. It imports the standard library only, so it sits at level 1.
	"internal/briefwrite/internal/check": 1,
	// briefwrite/internal/outfile moves an accepted brief to its output path. It
	// imports the standard library only, so it sits at level 1.
	"internal/briefwrite/internal/outfile": 1,
	// briefwrite/internal/prompt builds the prompt of one brief-writing call. It
	// imports the standard library only, so it sits at level 1.
	"internal/briefwrite/internal/prompt": 1,
	// inputline reads the input line of a Claude Code screen and decides whether
	// text may be typed into a pane; it is the one copy of that safety rule. It
	// imports the standard library only, so it sits at level 1.
	"internal/inputline": 1,
	// permprompt reads the command of a Claude Code permission prompt from a
	// pane screen; it imports the standard library only, so it sits at level 1.
	"internal/permprompt": 1,
	// seatbg is the one rule for a seat that waits for a background job, shared
	// by the board and the watchdog. It imports the standard library only.
	"internal/seatbg": 1,
	// seathold is the one rule for a seat that is being refreshed: a line to it
	// waits from the wrap request until its continue line.
	"internal/seathold": 1,
	// watchdogstate is the one staleness rule of the watchdog: the heartbeat,
	// the lock and the mode of the ledger; it imports proc (level 1) for the
	// liveness probe and the standard library only.
	"internal/watchdogstate": 1,
	// exewatch tells whether the running executable's file changed and replaces
	// the process with it; it imports the standard library only.
	"cmd/anjir2/internal/exewatch": 1,

	// watchdog/loop is the long-running watchdog loop; it sits above watchdog
	// (level 3), so watchdog must not import it, and below app (level 5), which
	// wires it and must not be imported by it. cmd and api (level 6) stay above
	// app, so app still may not import them.
	"cmd/anjir2/internal/app/internal/loop": 4,
	// watchdog/seat observes the manager and architect seats: the observed model
	// and the background jobs (D-21). It imports herdr, proc, inputline and ctxmeter,
	// all at level 1, so the lowest level above them is 2; it stays below
	// watchdog/loop (4), which wires it, and must not import loop.
	"cmd/anjir2/internal/app/internal/loop/internal/seat": 2,
	// diskclaim keeps the shared low-disk record of a volume: one file per
	// volume naming the repository that sent the notice and the escalate. It
	// imports internal/disk (level 1) and the standard library only, so it sits
	// at level 2, below loop (4) and app (5), which wire it.
	"cmd/anjir2/internal/app/internal/diskclaim": 2,

	// architect feeds the events of a run to the architect pane and watches it.
	"cmd/anjir2/internal/app/internal/architect": 3,
	// refresher keeps the manager and architect sessions under their context
	// limit (wrap request, /clear, continue prompt); it imports level 1 only.
	"cmd/anjir2/internal/app/internal/refresher": 3,
	// permcheck is the one pure check of a command against the [permissions]
	// allow list; it reads the command and the file system through Paths and
	// imports config (level 1) only, so it sits at level 2.
	"cmd/anjir2/internal/app/internal/permcheck": 2,
	// dashboard is anjir2 dashboard: the live loop and, under it, the pure
	// layout of a frame; it reads internal/quota (2) and term (1).
	"cmd/anjir2/internal/dashboard": 3,
	// testenv is the test-only helper that builds the environment of a child
	// process; production code never imports it.
	"internal/testenv": 0,
	// assets holds the embedded skill text; it imports nothing from internal/.
	"assets": 0,
}

// modulePrefix is the Go module path prefix for this project.
const modulePrefix = "github.com/mfh7/anjir/v2"

// violations walks the tree rooted at rootDir, parses Go files, and returns
// a list of dependency direction violations. It also reports a package under
// internal/ or cmd/ that has no key in the level map.
func violations(rootDir string) ([]string, error) {
	var errs []string

	err := filepath.Walk(rootDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		relPath, err := filepath.Rel(rootDir, path)
		if err != nil {
			return err
		}
		pkgDir := filepath.ToSlash(filepath.Dir(relPath))
		if !trackedDir(pkgDir) {
			return nil
		}

		pkgName := packageKey(pkgDir)
		pkgLevel, ok := dependencyLevels[pkgName]
		if !ok {
			errs = append(errs, "unknown package: "+pkgDir)
			return nil
		}

		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return nil // Skip files that can't be parsed
		}

		// Check all imports
		for _, imp := range f.Imports {
			importPath := strings.Trim(imp.Path.Value, `"`)

			// Only check imports within our module
			if !strings.HasPrefix(importPath, modulePrefix+"/") {
				continue
			}

			importDir := strings.TrimPrefix(importPath, modulePrefix+"/")
			if !trackedDir(importDir) {
				continue
			}
			importPkg := packageKey(importDir)

			// Check if it's one of our tracked packages
			importLevel, ok := dependencyLevels[importPkg]
			if !ok {
				continue
			}

			// Lower packages cannot import higher packages
			if importLevel > pkgLevel {
				errs = append(errs,
					"dependency violation: "+pkgName+" (level "+itoa(pkgLevel)+") imports "+importPkg+" (level "+itoa(importLevel)+") in "+relPath)
			}
		}

		return nil
	})

	if err != nil {
		return nil, err
	}

	return errs, nil
}

// trackedDir reports whether a module-relative directory belongs to the
// internal/ or cmd/ tree, the two trees the level map tracks.
func trackedDir(relDir string) bool {
	return strings.HasPrefix(relDir, "internal/") || strings.HasPrefix(relDir, "cmd/")
}

// packageKey names the package a directory belongs to: the longest key in
// dependencyLevels that equals the directory or is one of its parents. It
// returns "" when no keyed ancestor exists.
func packageKey(relDir string) string {
	for dir := relDir; dir != "" && dir != "."; dir = path.Dir(dir) {
		if _, ok := dependencyLevels[dir]; ok {
			return dir
		}
	}
	return ""
}

// itoa converts an int to string (simple helper to avoid strconv import).
func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := i < 0
	if neg {
		i = -i
	}
	var buf [12]byte
	j := len(buf)
	for i > 0 {
		j--
		buf[j] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		j--
		buf[j] = '-'
	}
	return string(buf[j:])
}

// TestDependencyDirection verifies that the actual repository has no dependency violations.
func TestDependencyDirection(t *testing.T) {
	// Test runs from internal/depcheck, so go up two levels to repo root
	root := ".." + string(filepath.Separator) + ".."

	vs, err := violations(root)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}

	if len(vs) > 0 {
		for _, v := range vs {
			t.Error(v)
		}
	}
}

// TestDependencyDirectionFakeViolation creates a fake tree with a violation and verifies the checker catches it.
func TestDependencyDirectionFakeViolation(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a clean tree structure
	internalDir := filepath.Join(tmpDir, "internal")
	configDir := filepath.Join(internalDir, "config")
	appDir := filepath.Join(tmpDir, "cmd", "anjir2", "internal", "app")

	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.MkdirAll(appDir, 0755); err != nil {
		t.Fatalf("mkdir app: %v", err)
	}

	// Create a file in config that imports app (violation: config is level 1, app is level 4)
	configFile := filepath.Join(configDir, "x.go")
	content := `package config

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"

var _ = app.SomeFunc
`
	if err := os.WriteFile(configFile, []byte(content), 0644); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	// Create a dummy file in app
	appFile := filepath.Join(appDir, "y.go")
	appContent := `package app

func SomeFunc() int { return 0 }
`
	if err := os.WriteFile(appFile, []byte(appContent), 0644); err != nil {
		t.Fatalf("write app file: %v", err)
	}

	// Run violations check
	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}

	// Should have exactly one violation
	if len(vs) != 1 {
		t.Fatalf("expected 1 violation, got %d: %v", len(vs), vs)
	}

	if !strings.Contains(vs[0], "config") || !strings.Contains(vs[0], "imports cmd/anjir2/internal/app") {
		t.Errorf("violation message incorrect: %s", vs[0])
	}
}

// TestDependencyDirectionCleanTree verifies that a clean tree has no violations.
func TestDependencyDirectionCleanTree(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a clean tree with proper dependency direction
	internalDir := filepath.Join(tmpDir, "internal")
	configDir := filepath.Join(internalDir, "config")
	ledgerDir := filepath.Join(internalDir, "ledger")

	if err := os.MkdirAll(configDir, 0755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	if err := os.MkdirAll(ledgerDir, 0755); err != nil {
		t.Fatalf("mkdir ledger: %v", err)
	}

	// config (level 1) can import ledger (level 1) - same level is OK
	configFile := filepath.Join(configDir, "x.go")
	content := `package config

import "github.com/mfh7/anjir/v2/internal/ledger"

var _ = ledger.SomeFunc
`
	if err := os.WriteFile(configFile, []byte(content), 0644); err != nil {
		t.Fatalf("write config file: %v", err)
	}

	// ledger file with no internal imports
	ledgerFile := filepath.Join(ledgerDir, "y.go")
	ledgerContent := `package ledger

func SomeFunc() int { return 0 }
`
	if err := os.WriteFile(ledgerFile, []byte(ledgerContent), 0644); err != nil {
		t.Fatalf("write ledger file: %v", err)
	}

	// Run violations check
	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}

	if len(vs) != 0 {
		t.Errorf("expected no violations in clean tree, got: %v", vs)
	}
}

// TestDependencyDirectionUnknownPackage verifies that unknown packages under internal/ are reported.
func TestDependencyDirectionUnknownPackage(t *testing.T) {
	tmpDir := t.TempDir()

	// Create a tree with an unknown package
	internalDir := filepath.Join(tmpDir, "internal")
	unknownDir := filepath.Join(internalDir, "unknownpkg")

	if err := os.MkdirAll(unknownDir, 0755); err != nil {
		t.Fatalf("mkdir unknownpkg: %v", err)
	}

	// Create a Go file in the unknown package
	unknownFile := filepath.Join(unknownDir, "x.go")
	content := `package unknownpkg
`
	if err := os.WriteFile(unknownFile, []byte(content), 0644); err != nil {
		t.Fatalf("write unknown file: %v", err)
	}

	// Run violations check
	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}

	// Should have exactly one error for unknown package
	if len(vs) != 1 {
		t.Fatalf("expected 1 error for unknown package, got %d: %v", len(vs), vs)
	}

	if !strings.Contains(vs[0], "unknown package") {
		t.Errorf("error message should mention unknown package: %s", vs[0])
	}
}

// TestDependencyDirectionNestedPackage verifies that a nested package keeps its own level: board/view
// (level 3) may import board, but board (level 2) must not import board/view.
func TestDependencyDirectionNestedPackage(t *testing.T) {
	tmpDir := t.TempDir()

	boardViewDir := filepath.Join(tmpDir, "cmd", "anjir2", "internal", "view")
	if err := os.MkdirAll(boardViewDir, 0755); err != nil {
		t.Fatalf("mkdir board/view: %v", err)
	}

	// board/view imports board: allowed (3 >= 2).
	viewFile := filepath.Join(boardViewDir, "x.go")
	viewContent := `package view

import "github.com/mfh7/anjir/v2/internal/board"

var _ = board.Snapshot{}
`
	if err := os.WriteFile(viewFile, []byte(viewContent), 0644); err != nil {
		t.Fatalf("write view file: %v", err)
	}

	// A file directly in board imports board/view: a violation (2 < 3).
	boardDir := filepath.Join(tmpDir, "internal", "board")
	if err := os.MkdirAll(boardDir, 0755); err != nil {
		t.Fatalf("mkdir board: %v", err)
	}
	boardFile := filepath.Join(boardDir, "snapshot.go")
	boardContent := `package board

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/view"

var _ = view.Once
`
	if err := os.WriteFile(boardFile, []byte(boardContent), 0644); err != nil {
		t.Fatalf("write board file: %v", err)
	}

	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}

	if len(vs) != 1 {
		t.Fatalf("expected 1 violation, got %d: %v", len(vs), vs)
	}
	if !strings.Contains(vs[0], "internal/board (level 2) imports cmd/anjir2/internal/view") {
		t.Errorf("violation message incorrect: %s", vs[0])
	}
}

// TestDependencyDirectionWatchdogLoop verifies the watchdog/loop key: watchdog
// (level 3) must not import watchdog/loop (level 4); watchdog/loop may import
// watchdog; and watchdog/loop must not import app (level 5), which wires it.
// App may import watchdog/loop.
func TestDependencyDirectionWatchdogLoop(t *testing.T) {
	tmpDir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(tmpDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	// watchdog imports watchdog/loop: a violation (3 < 4).
	write("cmd/anjir2/internal/app/internal/watchdog/rules.go", `package watchdog

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"

var _ = loop.Loop{}
`)
	// watchdog/loop imports watchdog: allowed (4 >= 3).
	write("cmd/anjir2/internal/app/internal/loop/loop.go", `package loop

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"

var _ = watchdog.Evaluate
`)
	// watchdog/loop imports app: a violation (4 < 5).
	write("cmd/anjir2/internal/app/internal/loop/wire.go", `package loop

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"

var _ = app.New
`)
	// app imports watchdog/loop: allowed (5 >= 4).
	write("cmd/anjir2/internal/app/watchdog.go", `package app

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"

var _ = loop.Loop{}
`)

	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}
	if len(vs) != 2 {
		t.Fatalf("expected 2 violations, got %d: %v", len(vs), vs)
	}
	want := []string{
		"cmd/anjir2/internal/app/internal/watchdog (level 3) imports cmd/anjir2/internal/app/internal/loop (level 4)",
		"cmd/anjir2/internal/app/internal/loop (level 4) imports cmd/anjir2/internal/app (level 5)",
	}
	for i, w := range want {
		found := false
		for _, v := range vs {
			if strings.Contains(v, w) {
				found = true
			}
		}
		if !found {
			t.Errorf("missing violation %q (case %d) in %v", w, i, vs)
		}
	}
}

// TestDependencyDirectionExistingBoundaries pins the directions that existed
// before watchdog/loop: app (level 5) must not import api or cmd (level 6), and
// api and cmd may import app. app may import watchdog/loop.
func TestDependencyDirectionExistingBoundaries(t *testing.T) {
	tmpDir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		path := filepath.Join(tmpDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(path, []byte(content), 0644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}

	// app imports api: a violation (5 < 6).
	write("cmd/anjir2/internal/app/a.go", `package app

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/api"

var _ = api.Server{}
`)
	// api imports app: allowed (6 >= 5).
	write("cmd/anjir2/internal/api/b.go", `package api

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"

var _ = app.New
`)
	// cmd imports app: allowed (6 >= 5).
	write("cmd/anjir2/c.go", `package main

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"

var _ = app.New
`)
	// app imports watchdog/loop: allowed (5 >= 4).
	write("cmd/anjir2/internal/app/d.go", `package app

import "github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"

var _ = loop.Loop{}
`)

	vs, err := violations(tmpDir)
	if err != nil {
		t.Fatalf("violations walk failed: %v", err)
	}
	if len(vs) != 1 {
		t.Fatalf("expected 1 violation, got %d: %v", len(vs), vs)
	}
	if !strings.Contains(vs[0], "cmd/anjir2/internal/app (level 5) imports cmd/anjir2/internal/api (level 6)") {
		t.Errorf("violation message incorrect: %s", vs[0])
	}
}
