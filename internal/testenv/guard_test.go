package testenv

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// TestGuardTestMainInEveryTestDir walks the module and checks every directory
// with _test.go files for exactly one TestMain of the exact form.
func TestGuardTestMainInEveryTestDir(t *testing.T) {
	root, err := moduleRoot()
	if err != nil {
		t.Fatalf("finding module root: %v", err)
	}

	var problems []string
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
		testFiles := testFilesIn(path)
		if len(testFiles) == 0 {
			return nil
		}
		problems = append(problems, checkDir(root, path, testFiles)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walking module: %v", err)
	}

	if len(problems) > 0 {
		sort.Strings(problems)
		t.Errorf("directories with missing or wrong TestMain:\n%s", strings.Join(problems, "\n"))
	}
}

// testFilesIn returns the names of the _test.go files directly in dir.
func testFilesIn(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			files = append(files, e.Name())
		}
	}
	return files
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

// checkDir checks the _test.go files named in testFiles, all in dir under root,
// and returns one line per problem; each line names the file to create or fix.
func checkDir(root, dir string, testFiles []string) []string {
	rel, relErr := filepath.Rel(root, dir)
	name := filepath.ToSlash(rel)
	if relErr != nil {
		name = filepath.ToSlash(dir)
	}
	home := name + "/home_main_test.go"
	ownTestenv := relErr == nil && name == "internal/testenv"

	fset := token.NewFileSet()
	var count int
	var files []string
	badFile := ""
	for _, fname := range testFiles {
		f, err := parser.ParseFile(fset, filepath.Join(dir, fname), nil, parser.ParseComments)
		if err != nil {
			continue
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Name.Name != "TestMain" {
				continue
			}
			count++
			files = append(files, fname)
			if badFile == "" && !validTestMain(fn, ownTestenv) {
				badFile = fname
			}
		}
	}

	switch {
	case count == 0:
		return []string{name + ": missing TestMain; add " + home + " with func TestMain(m *testing.M) { os.Exit(testenv.Main(m)) }"}
	case count > 1:
		return []string{fmt.Sprintf("%s: %d TestMain (%s); keep one, in %s", name, count, strings.Join(files, ", "), home)}
	case badFile != "":
		return []string{name + "/" + badFile + ": TestMain is not exactly os.Exit(testenv.Main(m)); replace it with " + home + " holding that form"}
	}
	return nil
}

// validTestMain reports whether fn is exactly os.Exit(testenv.Main(m)), or
// os.Exit(Main(m)) when ownTestenv is true.
func validTestMain(fn *ast.FuncDecl, ownTestenv bool) bool {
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

	if fn.Body == nil || len(fn.Body.List) != 1 {
		return false
	}
	exprStmt, ok := fn.Body.List[0].(*ast.ExprStmt)
	if !ok {
		return false
	}
	call, ok := exprStmt.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	exitSel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || exitSel.Sel.Name != "Exit" {
		return false
	}
	osIdent, ok := exitSel.X.(*ast.Ident)
	if !ok || osIdent.Name != "os" {
		return false
	}
	if len(call.Args) != 1 {
		return false
	}
	argCall, ok := call.Args[0].(*ast.CallExpr)
	if !ok {
		return false
	}

	var valid bool
	switch fun := argCall.Fun.(type) {
	case *ast.SelectorExpr:
		if x, ok := fun.X.(*ast.Ident); ok && x.Name == "testenv" && fun.Sel.Name == "Main" {
			valid = true
		}
	case *ast.Ident:
		if ownTestenv && fun.Name == "Main" {
			valid = true
		}
	}
	if !valid {
		return false
	}

	if len(argCall.Args) != 1 {
		return false
	}
	argIdent, ok := argCall.Args[0].(*ast.Ident)
	return ok && argIdent.Name == "m"
}
