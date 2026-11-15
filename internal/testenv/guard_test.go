package testenv

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGuardTestMainInEveryTestDir walks the module and checks that every
// directory with _test.go files has exactly one TestMain whose body is
// os.Exit(testenv.Main(m)), or os.Exit(Main(m)) only in internal/testenv.
// Run with: go test ./internal/testenv -run Guard
func TestGuardTestMainInEveryTestDir(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("finding module root: %v", err)
	}

	var badDirs []string
	err = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if name == ".git" || name == "testdata" || name == "vendor" {
				return filepath.SkipDir
			}
		}
		if !d.IsDir() {
			return nil
		}
		entries, err := os.ReadDir(path)
		if err != nil {
			return nil
		}
		var testFiles []string
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
				testFiles = append(testFiles, e.Name())
			}
		}
		if len(testFiles) == 0 {
			return nil
		}

		testMains, badFile, reason := checkDir(path, testFiles)
		if testMains == 0 {
			badDirs = append(badDirs, path+": missing TestMain (add home_main_test.go)")
		} else if testMains > 1 {
			badDirs = append(badDirs, path+": multiple TestMain functions in "+badFile)
		} else if reason != "" {
			badDirs = append(badDirs, path+": wrong TestMain in "+badFile+": "+reason)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking module: %v", err)
	}

	if len(badDirs) > 0 {
		sort.Strings(badDirs)
		t.Errorf("directories with missing or wrong TestMain:\n%s", strings.Join(badDirs, "\n"))
	}
}

// moduleRoot finds the directory containing go.mod.
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", os.ErrNotExist
		}
		dir = parent
	}
}

// checkDir checks all _test.go files in a directory for exactly one valid TestMain.
// Returns the count of TestMain functions, the file with issues (if any), and the reason.
func checkDir(dir string, testFiles []string) (count int, badFile, reason string) {
	fset := token.NewFileSet()
	isTestenv := isTestenvPackage(dir)

	for _, fname := range testFiles {
		fpath := filepath.Join(dir, fname)
		f, err := parser.ParseFile(fset, fpath, nil, parser.ParseComments)
		if err != nil {
			continue
		}

		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "TestMain" {
				continue
			}
			count++
			if !validTestMain(fn, isTestenv) {
				return count, fname, "invalid form"
			}
		}
	}
	return count, "", ""
}

// isTestenvPackage reports whether dir is the internal/testenv package.
func isTestenvPackage(dir string) bool {
	return strings.HasSuffix(dir, "/internal/testenv")
}

// validTestMain checks that fn is exactly: os.Exit(testenv.Main(m))
// or os.Exit(Main(m)) only when isTestenv is true.
func validTestMain(fn *ast.FuncDecl, isTestenv bool) bool {
	// Check signature: func TestMain(m *testing.M)
	if fn.Recv != nil || fn.Type.Params == nil || len(fn.Type.Params.List) != 1 {
		return false
	}
	param := fn.Type.Params.List[0]
	if len(param.Names) != 1 || param.Names[0].Name != "m" {
		return false
	}
	star, ok := param.Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := star.X.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "M" {
		return false
	}

	// Body must be exactly one statement.
	if fn.Body == nil || len(fn.Body.List) != 1 {
		return false
	}
	stmt := fn.Body.List[0]
	exprStmt, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := exprStmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}

	// Must be os.Exit(...)
	exitSel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || exitSel.Sel.Name != "Exit" {
		return false
	}
	// Check receiver is "os"
	osIdent, ok := exitSel.X.(*ast.Ident)
	if !ok || osIdent.Name != "os" {
		return false
	}

	// Must have exactly one argument.
	if len(call.Args) != 1 {
		return false
	}
	argCall, ok := call.Args[0].(*ast.CallExpr)
	if !ok {
		return false
	}

	// Check it's testenv.Main(m) or Main(m) (only in testenv package).
	var valid bool
	switch fun := argCall.Fun.(type) {
	case *ast.SelectorExpr:
		// Must be testenv.Main
		if x, ok := fun.X.(*ast.Ident); ok && x.Name == "testenv" && fun.Sel.Name == "Main" {
			valid = true
		}
	case *ast.Ident:
		// Main(m) only allowed in internal/testenv
		if isTestenv && fun.Name == "Main" {
			valid = true
		}
	}
	if !valid {
		return false
	}

	// Argument must be m.
	if len(argCall.Args) != 1 {
		return false
	}
	argIdent, ok := argCall.Args[0].(*ast.Ident)
	return ok && argIdent.Name == "m"
}
