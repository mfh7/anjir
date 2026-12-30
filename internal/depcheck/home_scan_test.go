package depcheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// homeViolations returns one finding per Setenv call whose first argument is
// the literal "HOME". A test outside internal/testenv must set both HOME and
// USERPROFILE through testenv.Home, so Windows tests keep their own home too.
func homeViolations(name, src string) []string {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		return []string{name + ": parse: " + err.Error()}
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		callee := calleeName(call.Fun)
		if callee != "Setenv" && !strings.HasSuffix(callee, ".Setenv") {
			return true
		}
		if len(call.Args) == 0 {
			return true
		}
		if lit, ok := stringLiteral(call.Args[0]); ok && lit == "HOME" {
			line := fset.Position(call.Pos()).Line
			out = append(out, name+":"+strconv.Itoa(line)+`: Setenv("HOME") outside internal/testenv; use testenv.Home`)
		}
		return true
	})
	return out
}

// scanTestHomes walks root and checks every _test.go file outside
// internal/testenv.
func scanTestHomes(root string) ([]string, error) {
	var out []string
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			if info.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(rel)
		if strings.HasPrefix(name, "internal/testenv/") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, homeViolations(name, string(src))...)
		return nil
	})
	return out, err
}

// TestHomeIsSetThroughTestenv is the repository-wide rule: no _test.go file
// outside internal/testenv calls Setenv("HOME"). It also runs on a small
// made-up tree with one bad and one good file, so the check is shown to catch
// the bad call with its file and line.
func TestHomeIsSetThroughTestenv(t *testing.T) {
	root := filepath.Join("..", "..")
	vs, err := scanTestHomes(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, v := range vs {
		t.Error(v)
	}

	dir := t.TempDir()
	write := func(rel, content string) {
		t.Helper()
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write %s: %v", rel, err)
		}
	}
	write("pkg/bad_test.go", `package pkg

import "testing"

func TestBad(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
}
`)
	write("pkg/good_test.go", `package pkg

import (
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestGood(t *testing.T) {
	testenv.Home(t, t.TempDir())
}
`)
	write("internal/testenv/own_test.go", `package testenv

import "testing"

func TestOwn(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
}
`)

	got, err := scanTestHomes(dir)
	if err != nil {
		t.Fatalf("scan fake tree: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %q, want one finding", got)
	}
	if !strings.HasPrefix(got[0], "pkg/bad_test.go:6:") {
		t.Errorf("finding %q does not name pkg/bad_test.go:6", got[0])
	}
	if !strings.Contains(got[0], `Setenv("HOME")`) {
		t.Errorf("finding %q does not name the Setenv call", got[0])
	}
}
