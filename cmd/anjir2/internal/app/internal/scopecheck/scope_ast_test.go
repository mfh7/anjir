package scopecheck

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

// goScopeRepo builds a fixture git repository with a root go.mod declaring
// module example.com/test.
func goScopeRepo(t *testing.T, files map[string]string) string {
	t.Helper()
	all := map[string]string{"go.mod": "module example.com/test\n\ngo 1.27\n"}
	for name, content := range files {
		all[name] = content
	}
	return scopeRepo(t, all)
}

// checkScopeLines compares the whole warning lines of one fixture.
func checkScopeLines(t *testing.T, repo, brief string, scope, want []string) {
	t.Helper()
	got := Warnings(repo, brief, scope, config.Project{})
	if len(got) != len(want) {
		t.Fatalf("Warnings = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}
}

type goScopeRow struct {
	name  string
	files map[string]string
	brief string
	scope []string
	want  []string
}

func runScopeRows(t *testing.T, rows []goScopeRow) {
	t.Helper()
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := goScopeRepo(t, row.files)
			checkScopeLines(t, repo, row.brief, row.scope, row.want)
		})
	}
}

func TestScopeWarningsGoDeclarations(t *testing.T) {
	rows := []goScopeRow{
		{
			name: "func used in the same package",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Foo() {}\n",
				"a/use.go": "package a\n\nfunc Use() { Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "func used through an import",
			files: map[string]string{
				"a/a.go": "package a\n\nfunc Foo() {}\n",
				"b/b.go": "package b\n\nimport \"example.com/test/a\"\n\nfunc Use() { a.Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "func used through an alias",
			files: map[string]string{
				"a/a.go": "package a\n\nfunc Foo() {}\n",
				"b/b.go": "package b\n\nimport aa \"example.com/test/a\"\n\nfunc Use() { aa.Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "func used through a dot import",
			files: map[string]string{
				"a/a.go": "package a\n\nfunc Foo() {}\n",
				"b/b.go": "package b\n\nimport . \"example.com/test/a\"\n\nfunc Use() { Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "package name differs from its directory",
			files: map[string]string{
				"a/a.go": "package alpha\n\nfunc Foo() {}\n",
				"b/b.go": "package b\n\nimport \"example.com/test/a\"\n\nfunc Use() { alpha.Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "type used",
			files: map[string]string{
				"a/a.go":   "package a\n\ntype Thing struct{}\n",
				"a/use.go": "package a\n\nvar x Thing\n",
			},
			brief: "change `Thing`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Thing (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "var used",
			files: map[string]string{
				"a/a.go":   "package a\n\nvar Count int\n",
				"a/use.go": "package a\n\nfunc Use() int { return Count }\n",
			},
			brief: "change `Count`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Count (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "const used",
			files: map[string]string{
				"a/a.go":   "package a\n\nconst Limit = 3\n",
				"a/use.go": "package a\n\nfunc Use() int { return Limit }\n",
			},
			brief: "change `Limit`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Limit (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "const used only as a map literal key",
			files: map[string]string{
				"a/a.go":   "package a\n\nconst Key = 1\n",
				"a/use.go": "package a\n\nvar m = map[int]int{Key: 1}\n",
			},
			brief: "change `Key`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Key (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "map literal key is a parameter",
			files: map[string]string{
				"a/a.go":   "package a\n\nconst Key = 1\n",
				"a/use.go": "package a\n\nfunc Use(Key int) map[int]int {\n\treturn map[int]int{Key: 1}\n}\n",
			},
			brief: "change `Key`",
			scope: []string{"a/a.go"},
		},
		{
			name: "second defining directory used through it",
			files: map[string]string{
				"a/a.go": "package a\n\nfunc Foo() {}\n",
				"c/c.go": "package c\n\nfunc Foo() {}\n",
				"d/d.go": "package d\n\nimport \"example.com/test/c\"\n\nfunc Use() { c.Foo() }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go", "c/c.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: d/d.go"},
		},
		{
			name: "local variable of the same name",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Foo() {}\n",
				"a/use.go": "package a\n\nfunc Use() { Foo := 1; _ = Foo }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
		},
		{
			name: "parameter of the same name",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Foo() {}\n",
				"a/use.go": "package a\n\nfunc Use(Foo int) { _ = Foo }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
		},
		{
			name: "import alias of the same name",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Foo() {}\n",
				"a/use.go": "package a\n\nimport Foo \"fmt\"\n\nfunc Use() { _ = Foo.Scan }\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
		},
		{
			name: "comment of the same name",
			files: map[string]string{
				"a/a.go": "package a\n\nfunc Foo() {}\n",
				"b/b.go": "package b\n\n// Foo is only a comment.\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
		},
		{
			name: "one-letter func used",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc f() {}\n",
				"a/use.go": "package a\n\nfunc Use() { f() }\n",
			},
			brief: "change `f`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: f (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "one-letter func not used",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc f() {}\n",
				"a/use.go": "package a\n\n// f is only a comment.\n",
			},
			brief: "change `f`",
			scope: []string{"a/a.go"},
		},
	}
	runScopeRows(t, rows)
}

func TestScopeWarningsGoMethods(t *testing.T) {
	rows := []goScopeRow{
		{
			name: "selector use",
			files: map[string]string{
				"a/a.go": "package a\n\ntype T struct{}\n\nfunc (t T) Work() {}\n",
				"b/b.go": "package b\n\nimport \"example.com/test/a\"\n\nfunc Use(t a.T) { t.Work() }\n",
			},
			brief: "change `T.Work`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Work (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "interface lists the method",
			files: map[string]string{
				"a/a.go": "package a\n\ntype T struct{}\n\nfunc (t T) Work() {}\n",
				"b/b.go": "package b\n\ntype I interface {\n\tWork()\n}\n",
			},
			brief: "change `T.Work`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Work (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "short method with the import",
			files: map[string]string{
				"a/a.go": "package a\n\ntype T struct{}\n\nfunc (t T) Do() {}\n",
				"b/b.go": "package b\n\nimport \"example.com/test/a\"\n\nfunc Use(t a.T) { t.Do() }\n",
			},
			brief: "change `T.Do`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Do (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "short method without the import",
			files: map[string]string{
				"a/a.go": "package a\n\ntype T struct{}\n\nfunc (t T) Do() {}\n",
				"b/b.go": "package b\n\ntype X struct{}\n\nfunc (x X) Do() {}\n\nfunc Use(x X) { x.Do() }\n",
			},
			brief: "change `T.Do`",
			scope: []string{"a/a.go"},
		},
	}
	runScopeRows(t, rows)
}

func TestScopeWarningsGoFallback(t *testing.T) {
	rows := []goScopeRow{
		{
			name: "unparseable go file uses the text rule",
			files: map[string]string{
				"a/a.go":       "package a\n\nfunc Foo() {}\n",
				"a/comment.go": "package a\n\n// Foo is only a comment.\n",
				"a/broken.go":  "package a\n\nfunc Broken( { Foo()\n",
			},
			brief: "change `Foo`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: a/broken.go"},
		},
		{
			name: "python scope beside a go scope",
			files: map[string]string{
				"app/core.py":        "def load_user(user_id):\n    return user_id\n",
				"a/a.go":             "package a\n\nfunc Run() {}\n",
				"tests/test_core.py": "from app.core import load_user\n\nload_user(1)\n",
				"a/use.go":           "package a\n\nfunc Use() { Run() }\n",
			},
			brief: "change `load_user` and `Run`",
			scope: []string{"app/core.py", "a/a.go"},
			want: []string{
				"scope: load_user (declared in app/core.py) is used outside the scope: tests/test_core.py",
				"scope: Run (defined in a/a.go) is used outside the scope: a/use.go",
			},
		},
		{
			name: "python file holds go names of three and two letters",
			files: map[string]string{
				"a/a.go":    "package a\n\nfunc Foo() {}\n\nfunc ab() {}\n",
				"script.py": "# Foo and ab are both mentioned here.\n",
			},
			brief: "change `Foo` and `ab`",
			scope: []string{"a/a.go"},
			want:  []string{"scope: Foo (defined in a/a.go) is used outside the scope: script.py"},
		},
	}
	runScopeRows(t, rows)

	t.Run("directory without go.mod uses today's rule", func(t *testing.T) {
		repo := scopeRepo(t, map[string]string{
			"a/a.go":   "package a\n\nfunc Run() {}\n\nfunc f() {}\n",
			"a/use.go": "package a\n\nfunc Use() { Run(); f() }\n",
		})
		want := []string{"scope: Run (defined in a/a.go) is used outside the scope: a/use.go"}
		checkScopeLines(t, repo, "change `Run` and `f`", []string{"a/a.go"}, want)
	})
}

func TestBriefIdentifiersShortNamesOutsideCap(t *testing.T) {
	long := make([]string, scopeMaxNames+1)
	parts := []string{"`x`"}
	for i := range long {
		long[i] = fmt.Sprintf("LongName%02d", i)
		parts = append(parts, "`"+long[i]+"`")
	}
	got := briefIdentifiers(strings.Join(parts, " "))
	if len(got) != scopeMaxNames+1 {
		t.Fatalf("got %d names, want %d: %v", len(got), scopeMaxNames+1, got)
	}
	if got[0] != "x" {
		t.Errorf("first name = %q, want x", got[0])
	}
	for i := 0; i < scopeMaxNames; i++ {
		if got[i+1] != long[i] {
			t.Errorf("name %d = %q, want %q", i+1, got[i+1], long[i])
		}
	}
	for _, n := range got {
		if n == long[scopeMaxNames] {
			t.Errorf("name %q past the cap was handed out", n)
		}
	}
}
