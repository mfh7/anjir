package scopecheck

import (
	"fmt"
	"strings"
	"testing"
)

// diffBrief wraps a prose line and a diff body in the fenced diff block
// briefcheck.DiffBlock reads.
func diffBrief(prose, diff string) string {
	return prose + "\n\n```diff\n" + diff + "\n```\n"
}

func TestScopeWarningsDiffDeclarations(t *testing.T) {
	rows := []goScopeRow{
		{
			name: "changed func signature",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Alpha(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Alpha(1) }\n",
			},
			brief: diffBrief("Change the signature of the function:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,3 +3,3 @@\n-func Alpha(x int) int {\n+func Alpha(x int64) int {\n \treturn x\n }"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Alpha (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "changed method signature",
			files: map[string]string{
				"a/a.go": "package a\n\ntype T struct{}\n\nfunc (t T) Work(x int) int {\n\treturn x\n}\n",
				"b/b.go": "package b\n\nimport \"example.com/test/a\"\n\nfunc Use(t a.T) int { return t.Work(1) }\n",
			},
			brief: diffBrief("Change the signature of the method:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -5,3 +5,3 @@\n-func (t T) Work(x int) int {\n+func (t T) Work(x int64) int {\n \treturn x\n }"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Work (defined in a/a.go) is used outside the scope: b/b.go"},
		},
		{
			name: "changed type with an inserted field",
			files: map[string]string{
				"a/a.go":   "package a\n\ntype Thing struct {\n\tName string\n}\n",
				"a/use.go": "package a\n\nvar x Thing\n",
			},
			brief: diffBrief("Add a field to the type:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,3 +3,4 @@\n type Thing struct {\n \tName string\n+\tAge int\n }"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Thing (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "changed constant in a group",
			files: map[string]string{
				"a/a.go":   "package a\n\nconst (\n\tFirst = 1\n\tSecond = 2\n)\n",
				"a/use.go": "package a\n\nfunc Use() int { return First + Second }\n",
			},
			brief: diffBrief("Change one constant of the group:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -4,3 +4,3 @@\n \tFirst = 1\n-\tSecond = 2\n+\tSecond = 3\n )"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Second (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "removed func",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Old(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Old(1) }\n",
			},
			brief: diffBrief("Remove the function:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -1,5 +1,1 @@\n package a\n \n-func Old(x int) int {\n-\treturn x\n-}"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Old (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "change only in a body",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Body(x int) int {\n\ty := x + 1\n\treturn y\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Body(1) }\n",
			},
			brief: diffBrief("Change the body only:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -4,1 +4,1 @@\n-\ty := x + 1\n+\ty := x + 2"),
			scope: []string{"a/a.go"},
		},
		{
			name: "change only in a doc comment",
			files: map[string]string{
				"a/a.go":   "package a\n\n// Doc is documented.\nfunc Doc() {}\n",
				"a/use.go": "package a\n\nfunc Use() { Doc() }\n",
			},
			brief: diffBrief("Change the doc comment only:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -2,3 +2,3 @@\n \n-// Doc is documented.\n+// Doc is now different.\n func Doc() {}"),
			scope: []string{"a/a.go"},
		},
		{
			name: "insertion between two declarations",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc One() {}\n\nfunc Two() {}\n",
				"a/use.go": "package a\n\nfunc Use() { One(); Two() }\n",
			},
			brief: diffBrief("Insert a comment between two declarations:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,3 +3,4 @@\n func One() {}\n \n+// Note.\n func Two() {}"),
			scope: []string{"a/a.go"},
		},
		{
			name: "name also in backticks in the brief",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Sugar(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Sugar(1) }\n",
			},
			brief: diffBrief("Change `Sugar` and its signature:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,3 +3,3 @@\n-func Sugar(x int) int {\n+func Sugar(x int64) int {\n \treturn x\n }"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Sugar (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "removed comment line starting with two dashes",
			files: map[string]string{
				"a/a.go":   "package a\n\nvar doc = `\n-- a note\n`\n\nfunc Sig(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Sig(1) }\n",
			},
			brief: diffBrief("Remove a comment line and change the signature:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,5 +3,4 @@\n var doc = `\n--- a note\n `\n \n-func Sig(x int) int {\n+func Sig(x int64) int {"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Sig (defined in a/a.go) is used outside the scope: a/use.go"},
		},
		{
			name: "one-line func whose body changes",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Short() int { return 1 }\n",
				"a/use.go": "package a\n\nfunc Use() int { return Short() }\n",
			},
			brief: diffBrief("Change the body of the one-line function:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,1 +3,1 @@\n-func Short() int { return 1 }\n+func Short() int { return 2 }"),
			scope: []string{"a/a.go"},
			want:  []string{"scope: Short (defined in a/a.go) is used outside the scope: a/use.go"},
		},
	}
	runScopeRows(t, rows)
}

func TestScopeWarningsDiffSkipped(t *testing.T) {
	rows := []goScopeRow{
		{
			name: "new file",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Kept() {}\n",
				"a/use.go": "package a\n\nfunc Use() { Kept() }\n",
			},
			brief: diffBrief("Add a new Go file:", "--- /dev/null\n+++ b/b/new.go\n@@ -0,0 +1,3 @@\n+package b\n+\n+func Added() {}"),
			scope: []string{"a/a.go", "b/new.go"},
		},
		{
			name: "file not in the repository",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Kept() {}\n",
				"a/use.go": "package a\n\nfunc Use() { Kept() }\n",
			},
			brief: diffBrief("Change the signature of the function:", "--- a/a/gone.go\n+++ b/a/gone.go\n@@ -3,3 +3,3 @@\n-func Gone(x int) int {\n+func Gone(x int64) int {\n \treturn x\n }"),
			scope: []string{"a/a.go"},
		},
		{
			name: "go file that does not parse",
			files: map[string]string{
				"a/bad.go": "package a\n\nfunc Broken( {\n",
				"a/use.go": "package a\n\nfunc Use() { Kept() }\n",
			},
			brief: diffBrief("Change the signature of the broken function:", "--- a/a/bad.go\n+++ b/a/bad.go\n@@ -3,1 +3,1 @@\n-func Broken( {\n+func Broken() {"),
			scope: []string{"a/bad.go"},
		},
		{
			name: "hunk not at its place",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Shifted(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Shifted(1) }\n",
			},
			brief: diffBrief("Change the signature of the function:", "--- a/a/a.go\n+++ b/a/a.go\n@@ -10,3 +10,3 @@\n-func Shifted(x int) int {\n+func Shifted(x int64) int {\n \treturn x\n }"),
			scope: []string{"a/a.go"},
		},
		{
			name: "header that is not a hunk header",
			files: map[string]string{
				"a/a.go":   "package a\n\nfunc Headed(x int) int {\n\treturn x\n}\n",
				"a/use.go": "package a\n\nfunc Use() int { return Headed(1) }\n",
			},
			brief: diffBrief("Change the signature of the function:", "--- a/a/a.go\n+++ b/a/a.go\n@@ nonsense @@\n-func Headed(x int) int {\n+func Headed(x int64) int {"),
			scope: []string{"a/a.go"},
		},
		{
			name: "python file",
			files: map[string]string{
				"app/core.py":        "def load_user(user_id):\n    return user_id\n",
				"tests/test_core.py": "from app.core import load_user\n\nload_user(1)\n",
			},
			brief: diffBrief("Change the function signature:", "--- a/app/core.py\n+++ b/app/core.py\n@@ -1,2 +1,2 @@\n-def load_user(user_id):\n+def load_user(user_id, name):\n     return user_id"),
			scope: []string{"app/core.py"},
		},
	}
	runScopeRows(t, rows)
}

func TestScopeWarningsDiffNamesOutsideCap(t *testing.T) {
	repo := goScopeRepo(t, map[string]string{
		"a/a.go":   "package a\n\nfunc Target(x int) int {\n\treturn x\n}\n",
		"a/use.go": "package a\n\nfunc Use() int { return Target(1) }\n",
	})
	var b strings.Builder
	for i := 0; i < scopeMaxNames; i++ {
		fmt.Fprintf(&b, "`TextName%02d` ", i)
	}
	diff := "--- a/a/a.go\n+++ b/a/a.go\n@@ -3,3 +3,3 @@\n-func Target(x int) int {\n+func Target(x int64) int {\n \treturn x\n }"
	brief := b.String() + "\n\n```diff\n" + diff + "\n```\n"
	want := []string{"scope: Target (defined in a/a.go) is used outside the scope: a/use.go"}
	checkScopeLines(t, repo, brief, []string{"a/a.go"}, want)
}
