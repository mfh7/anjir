// Package gitx also holds the scan that keeps every writing git subcommand
// behind the temp-directory guard.
package gitx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writingSubcommands are the git subcommands that change a repository. The
// rule the scan enforces: an exported function of internal/gitx that runs one
// of them must call guardWrites first, because a test that reached one with a
// real repository would merge into the real base branch or commit into it.
// worktree list only reads; every other worktree subcommand still writes.
var writingSubcommands = []string{"worktree", "merge", "commit", "checkout", "reset", "branch", "push", "add", "apply", "read-tree"}

// scan writers reports every exported function of the package's non-test files
// that runs a writing git subcommand without calling guardWrites. It reads the
// source rather than the tests, so a new writer added without the guard fails
// here before it can write anything.
func scanWriters(root string) ([]string, error) {
	var out []string
	fset := token.NewFileSet()
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(root, name)
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || !fn.Name.IsExported() || fn.Body == nil {
				continue
			}
			if !runsWritingSubcommand(fn, fset) || callsGuard(fn) {
				continue
			}
			out = append(out, path+": "+fn.Name.Name+" runs a writing git subcommand without guardWrites")
		}
	}
	return out, nil
}

// runsWritingSubcommand reports whether fn runs git with one of the writing
// subcommands: the subcommand word in a literal argument of run (whose first
// argument is the repository), of worktreeBusy (whose first argument is the
// repository and the next two are the runner and the retry step), of
// worktreeBusyCtx (whose first argument is the context and whose next three
// are the repository, the runner and the retry step), of runWorktreesGit
// (whose first argument is the context and whose second is the repository) or
// of exec.Command after the "git" word. A literal "worktree" followed by a literal "list" only
// reads; every other worktree subcommand counts as a write.
func runsWritingSubcommand(fn *ast.FuncDecl, fset *token.FileSet) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := calleeName(call.Fun)
		args := literalArgs(call)
		start := -1
		switch name {
		case "run":
			start = 1
		case "worktreeBusy":
			start = 3
		case "worktreeBusyCtx":
			start = 4
		case "runWorktreesGit":
			start = 2
		case "exec.Command", "exec.CommandContext":
			for i, a := range args {
				if a == "git" {
					start = i + 1
					break
				}
			}
		default:
			return true
		}
		for i := start; start >= 0 && i < len(args); {
			a := args[i]
			if a == "" {
				// An argument that is not a literal may be the option or the
				// subcommand; the call is judged by what is visible here.
				break
			}
			if a == "worktree" {
				if i+1 < len(args) && args[i+1] == "list" {
					break
				}
				found = true
				break
			}
			if isWritingSubcommand(a) {
				found = true
				break
			}
			if !strings.HasPrefix(a, "-") {
				break
			}
			// A git global option: -C <path>, -c name=value, --git-dir <path>,
			// --namespace <name>, --exec-path <path>, --work-tree <path>,
			// --config-env name=env take a value, which the next argument
			// may supply, so skip it rather than testing it as the
			// subcommand. Anything else written in the joined form
			// (--git-dir=/x) or as a bare flag consumes nothing.
			if optionTakesAValue(a) {
				i += 2
				continue
			}
			i++
		}
		return true
	})
	return found
}

// optionTakesAValue reports whether a git global option in its separate form
// (-C <path>, --git-dir <path>) takes the next argument as its value.
func optionTakesAValue(option string) bool {
	switch option {
	case "-C", "-c", "--git-dir", "--work-tree", "--namespace", "--exec-path", "--config-env":
		return true
	}
	return false
}

// isWritingSubcommand reports whether s is a writing git subcommand.
func isWritingSubcommand(s string) bool {
	for _, w := range writingSubcommands {
		if s == w {
			return true
		}
	}
	return false
}

// literalArgs returns the string literals among call's arguments, in order,
// with "" for an argument that is not a literal.
func literalArgs(call *ast.CallExpr) []string {
	out := make([]string, 0, len(call.Args))
	for _, a := range call.Args {
		switch x := a.(type) {
		case *ast.BasicLit:
			if x.Kind == token.STRING {
				out = append(out, strings.Trim(x.Value, "`\""))
				continue
			}
		}
		out = append(out, "")
	}
	return out
}

// callsGuard reports whether fn calls guardWrites.
func callsGuard(fn *ast.FuncDecl) bool {
	found := false
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if ok && calleeName(call.Fun) == "guardWrites" {
			found = true
		}
		return !found
	})
	return found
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

// TestEveryWriterCallsTheGuard is the package-wide rule: no exported function
// of internal/gitx runs a writing git subcommand without guardWrites.
func TestEveryWriterCallsTheGuard(t *testing.T) {
	vs, err := scanWriters(".")
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, v := range vs {
		t.Error(v)
	}
}

// TestScanRejectsAnUnguardedWriter proves the scan fails on a synthetic file
// that adds a writer without the guard.
func TestScanRejectsAnUnguardedWriter(t *testing.T) {
	dir := t.TempDir()
	bad := `package gitx

func Reset(repo, rev string) error {
	_, err := run(repo, "reset", "--hard", rev)
	return err
}

func Push(repo, branch string) error {
	_, err := run(repo, "push", "origin", branch)
	return err
}

func ResetWithC(repo string) error {
	_, err := exec.Command("git", "-C", repo, "reset", "--hard").CombinedOutput()
	return err
}

func CommitWithConfig(repo string) error {
	_, err := exec.Command("git", "-c", "user.name=x", "--git-dir", repo, "commit", "-m", "x").CombinedOutput()
	return err
}

func Guarded(repo string) error {
	if err := guardWrites(repo); err != nil {
		return err
	}
	_, err := run(repo, "commit", "-m", "x")
	return err
}

func Branch(repo string) (string, error) {
	return run(repo, "symbolic-ref", "--short", "HEAD")
}

func DiffWithC(repo string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "diff", "--stat").Output()
	return string(out), err
}

func Retried(repo string) error {
	_, err := worktreeBusy(repo, run, nil, "reset", "--hard")
	return err
}

func ListWithRun(repo string) (string, error) {
	return run(repo, "worktree", "list", "--porcelain")
}

func AddWithRun(repo string) error {
	_, err := run(repo, "worktree", "add", repo)
	return err
}

func ListWithBusy(repo string) (string, error) {
	return worktreeBusy(repo, run, nil, "worktree", "list", "--porcelain")
}

func AddWithBusy(repo string) error {
	_, err := worktreeBusy(repo, run, nil, "worktree", "add", repo)
	return err
}

func ListWithBusyCtx(repo string) (string, error) {
	return worktreeBusyCtx(context.Background(), repo, run, nil, "worktree", "list", "--porcelain")
}

func AddWithBusyCtx(repo string) error {
	_, err := worktreeBusyCtx(context.Background(), repo, run, nil, "worktree", "add", repo)
	return err
}

func ListWithExec(repo string) (string, error) {
	out, err := exec.Command("git", "-C", repo, "worktree", "list", "--porcelain").Output()
	return string(out), err
}

func AddWithExec(repo string) error {
	_, err := exec.Command("git", "-C", repo, "worktree", "add", repo).CombinedOutput()
	return err
}

func ListWithWorktreesGit(repo string) (string, error) {
	return runWorktreesGit(context.Background(), repo, "worktree", "list", "--porcelain")
}

func ResetWithWorktreesGit(repo string) error {
	_, err := runWorktreesGit(context.Background(), repo, "reset", "--hard")
	return err
}

func AddWithWorktreesGit(repo string) error {
	_, err := runWorktreesGit(context.Background(), repo, "worktree", "add", repo)
	return err
}
`
	if err := os.WriteFile(filepath.Join(dir, "bad.go"), []byte(bad), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	vs, err := scanWriters(dir)
	if err != nil {
		t.Fatalf("scan: %v", err)
	}
	for _, want := range []string{
		"Reset runs a writing git subcommand",
		"Push runs a writing git subcommand",
		"ResetWithC runs a writing git subcommand",
		"CommitWithConfig runs a writing git subcommand",
		"Retried runs a writing git subcommand",
		"AddWithRun runs a writing git subcommand",
		"AddWithBusy runs a writing git subcommand",
		"AddWithBusyCtx runs a writing git subcommand",
		"AddWithExec runs a writing git subcommand",
		"ResetWithWorktreesGit runs a writing git subcommand",
		"AddWithWorktreesGit runs a writing git subcommand",
	} {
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
	for _, v := range vs {
		if strings.Contains(v, "Guarded") {
			t.Errorf("scan reported the guarded writer: %v", v)
		}
		if strings.Contains(v, "Branch") {
			t.Errorf("scan reported the read-only function: %v", v)
		}
		if strings.Contains(v, "DiffWithC") {
			t.Errorf("scan reported the read-only function with a global option: %v", v)
		}
		for _, name := range []string{"ListWithRun", "ListWithBusy", "ListWithBusyCtx", "ListWithExec", "ListWithWorktreesGit"} {
			if strings.Contains(v, name) {
				t.Errorf("scan reported the read-only worktree list function %s: %v", name, v)
			}
		}
	}
}
