// Package depcheck also holds the test-file scan that keeps every test away
// from the real herdr and from every real repository.
package depcheck

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// What a program expression names.
const (
	kindHerdr  = "herdr"
	kindAnjir2 = "anjir2"
	// liveMarker is spelled in two pieces so this file does not trip its own
	// escape-hatch rule.
	liveMarker = "ANJIR_" + "LIVE_HERDR"
)

// execPattern documents what execViolations rejects in a *_test.go file. Each
// rule exists because a test that bypassed it once reached the machine's real
// herdr or wrote the real ledger:
//
//  1. exec.Command("herdr", ...) or exec.CommandContext(ctx, "herdr", ...), and
//     the same with any expression that resolves to the herdr CLI (a
//     filepath.Join, a concatenation, or a variable that holds one): a test
//     injects a fake herdr.Runner instead of running the CLI.
//  2. herdr.NewClient(...): a client wired to a real runner by the test.
//  3. NewRunner("") or NewRunner("herdr") anywhere: no test names the herdr
//     binary. The runner's own process handling is exercised against /bin/sh
//     (NewRunner("sh") after fakeShellRunnerForTest), which is a fake runner.
//  4. exec.Command / exec.CommandContext whose program is the built anjir2
//     binary: a literal containing "anjir2", an expression such as
//     filepath.Join(dir, "anjir2"), a variable assigned from one of those, a
//     variable named like a binary, the result of testenv.Bin, or a variable
//     filled by `go build -o <var> ./cmd/anjir2`. A child started by a test
//     must go through testenv.Command / testenv.Env, which hands it a fake
//     herdr, a temp home and ANJIR_UNDER_TEST=1.
//  5. testenv.BareCommand outside internal/testenv: that helper leaves the
//     child without the guarded environment, so only the fail-closed proof in
//     internal/testenv may use it.
//  6. the live-herdr marker in a test file: that escape hatch is gone, so
//     no test may even look for it.
func execViolations(path, src string) []string {
	f, err := parser.ParseFile(token.NewFileSet(), path, src, parser.ParseComments)
	if err != nil {
		return []string{path + ": parse: " + err.Error()}
	}
	vars := binaryVars(f)
	var out []string
	if strings.Contains(src, liveMarker) {
		out = append(out, path+": live-herdr escape hatch removed; a test must use a fake")
	}
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch calleeName(call.Fun) {
		case "exec.Command", "exec.CommandContext":
			i := 0
			if calleeName(call.Fun) == "exec.CommandContext" {
				i = 1
			}
			if i >= len(call.Args) {
				return true
			}
			switch kind, name := programKind(call.Args[i], vars); kind {
			case kindHerdr:
				out = append(out, path+": exec of the herdr CLI; inject a fake herdr.Runner")
			case kindAnjir2:
				out = append(out, path+": exec of the anjir2 binary "+name+"; use testenv.Command")
			}
		case "NewRunner":
			if len(call.Args) == 0 {
				return true
			}
			if lit, ok := stringLiteral(call.Args[0]); ok && (lit == "" || filepath.Base(lit) == "herdr") {
				out = append(out, path+": NewRunner("+`"`+lit+`"`+") names the real herdr; inject a fake runner or use a shell")
			}
		case "herdr.NewClient":
			out = append(out, path+": herdr.NewClient builds a client over a real runner; use herdr.New with a fake")
		case "testenv.BareCommand":
			if !strings.Contains(filepath.ToSlash(path), "internal/testenv/") {
				out = append(out, path+": testenv.BareCommand outside internal/testenv; use testenv.Command")
			}
		}
		return true
	})
	return out
}

// binaryVars returns the variables a file assigns the herdr CLI or the built
// anjir2 binary to, so an exec through one of them is caught. It reads plain
// assignments and `go build -o <var> ./cmd/anjir2`, then repeats until nothing
// new appears, so chains such as a := b; b := filepath.Join(..., "anjir2")
// resolve.
func binaryVars(f *ast.File) map[string]string {
	vars := map[string]string{}
	for pass := 0; pass < 5; pass++ {
		before := len(vars)
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				if len(x.Lhs) == len(x.Rhs) {
					for i, lhs := range x.Lhs {
						recordBinaryVar(vars, lhs, x.Rhs[i])
					}
				}
			case *ast.ValueSpec:
				if len(x.Names) == len(x.Values) {
					for i, lhs := range x.Names {
						recordBinaryVar(vars, lhs, x.Values[i])
					}
				}
			case *ast.CallExpr:
				if name := calleeName(x.Fun); name == "exec.Command" || name == "exec.CommandContext" {
					recordBuildOutput(vars, x)
				}
			}
			return true
		})
		if len(vars) == before {
			break
		}
	}
	return vars
}

// recordBinaryVar marks lhs when rhs is the herdr CLI or the anjir2 binary.
func recordBinaryVar(vars map[string]string, lhs, rhs ast.Expr) {
	id, ok := lhs.(*ast.Ident)
	if !ok {
		return
	}
	if kind, _ := programKind(rhs, vars); kind != "" {
		vars[id.Name] = kind
	}
}

// recordBuildOutput marks the `-o` target of a go build of ./cmd/anjir2.
func recordBuildOutput(vars map[string]string, call *ast.CallExpr) {
	build := false
	for _, a := range call.Args {
		if lit, ok := stringLiteral(a); ok && (strings.Contains(lit, "./cmd/anjir2") || strings.Contains(lit, "github.com/mfh7/anjir/v2/cmd/anjir2")) {
			build = true
		}
	}
	if !build {
		return
	}
	for i, a := range call.Args {
		if lit, ok := stringLiteral(a); ok && lit == "-o" && i+1 < len(call.Args) {
			if id, ok := call.Args[i+1].(*ast.Ident); ok {
				vars[id.Name] = kindAnjir2
			}
		}
	}
}

// programKind reports what a program expression names: the herdr CLI, the
// built anjir2 binary, or nothing. It looks through parentheses, string
// concatenation, calls such as filepath.Join(dir, "anjir2"), testenv.Bin, and
// the variables binaryVars collected.
func programKind(e ast.Expr, vars map[string]string) (kind, name string) {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return programKind(x.X, vars)
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", ""
		}
		lit := strings.Trim(x.Value, "`\"")
		base := filepath.Base(lit)
		if base == "herdr" {
			return kindHerdr, lit
		}
		if strings.Contains(base, "anjir2") {
			return kindAnjir2, lit
		}
	case *ast.Ident:
		if kind := vars[x.Name]; kind != "" {
			return kind, x.Name
		}
		if looksLikeBinaryName(x.Name) {
			return kindAnjir2, x.Name
		}
	case *ast.CallExpr:
		if calleeName(x.Fun) == "testenv.Bin" {
			return kindAnjir2, "testenv.Bin"
		}
		for _, a := range x.Args {
			if kind, name := programKind(a, vars); kind != "" {
				return kind, name
			}
		}
	case *ast.BinaryExpr:
		if kind, name := programKind(x.X, vars); kind != "" {
			return kind, name
		}
		return programKind(x.Y, vars)
	}
	return "", ""
}

// calleeName returns "pkg.Func" for a selector call and "Func" for a plain one.
func calleeName(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok {
			return id.Name + "." + f.Sel.Name
		}
		return f.Sel.Name
	case *ast.Ident:
		return f.Name
	}
	return ""
}

// stringLiteral returns the value of a basic string literal.
func stringLiteral(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	return strings.Trim(lit.Value, "`\""), true
}

// looksLikeBinaryName reports whether a variable name is a path to the built
// anjir2 binary, as every test that builds it calls it (bin, exe, anjirBin).
func looksLikeBinaryName(name string) bool {
	lower := strings.ToLower(name)
	return lower != "binaries" && (strings.Contains(lower, "bin") || strings.Contains(lower, "exe"))
}

// scanTestExecs walks root and runs execViolations on every *_test.go file.
func scanTestExecs(root string) ([]string, error) {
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
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		out = append(out, execViolations(path, string(src))...)
		return nil
	})
	return out, err
}

// TestNoTestFileReachesTheRealHerdrOrLedger is the repository-wide rule: every
// *_test.go under the module passes the scan above.
func TestNoTestFileReachesTheRealHerdrOrLedger(t *testing.T) {
	root := filepath.Join("..", "..")
	vs, err := scanTestExecs(root)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

// TestScanRejectsAnOffendingTestFile proves the scan fails on a synthetic test
// file, written to a temp directory, that commits each offence: a literal, a
// path expression, the same through a variable, and a go build result.
func TestScanRejectsAnOffendingTestFile(t *testing.T) {
	dir := t.TempDir()
	bad := `package x

import (
	"os"
	"os/exec"
	"path/filepath"

	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

func TestBad(t *testing.T) {
	_ = exec.Command("herdr", "pane", "split")
	_ = exec.Command(filepath.Join(t.TempDir(), "herdr"), "pane", "list")
	_ = herdr.NewClient(nil)
	_ = herdr.New(NewRunner(""))
	bin := "/tmp/anjir2"
	_ = exec.Command(bin, "report", "T-1", "x")
	_ = exec.CommandContext(nil, "anjir2", "ls")
	_ = exec.Command(filepath.Join(t.TempDir(), "anjir2"), "ls")
	p := filepath.Join(t.TempDir(), "anjir2")
	_ = exec.Command(p, "ls")
	q := filepath.Join(t.TempDir(), "x")
	_, _ = exec.Command("go", "build", "-o", q, "./cmd/anjir2").Output()
	_ = exec.Command(q, "ls")
	_ = exec.Command(testenv.Bin(t), "ls")
	_ = testenv.BareCommand("bin", ".", nil, "ls")
}
` + "\n// " + liveMarker + "\n"
	if err := os.WriteFile(filepath.Join(dir, "bad_test.go"), []byte(bad), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	vs, err := scanTestExecs(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, want := range []string{"herdr CLI", "herdr.NewClient", "NewRunner", "testenv.Command", "binary bin", "binary anjir2", "binary p", "binary q", "testenv.Bin", "BareCommand", "live-herdr escape hatch"} {
		found := false
		for _, v := range vs {
			if strings.Contains(v, want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("scan did not report %q; findings: %v", want, vs)
		}
	}
}

// TestScanAcceptsTheSharedHelper proves a test that uses testenv.Command and a
// fake runner is not reported, so the rule does not forbid the only correct
// way to start a child.
func TestScanAcceptsTheSharedHelper(t *testing.T) {
	dir := t.TempDir()
	good := `package x

import "github.com/mfh7/anjir/v2/internal/testenv"

func TestGood(t *testing.T) {
	_ = testenv.Command(t, "bin", t.TempDir(), "ls")
}
`
	if err := os.WriteFile(filepath.Join(dir, "good_test.go"), []byte(good), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	vs, err := scanTestExecs(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	if len(vs) != 0 {
		t.Fatalf("scan reported a good file: %v", vs)
	}
}
