package scopecheck

import (
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/config"
)

func TestDeclaresByLanguage(t *testing.T) {
	rows := []struct {
		name  string
		file  string
		text  string
		ident string
		want  bool
	}{
		{"js positive", "a.js", "function save() {}\n", "save", true},
		{"js negative", "a.js", "save();\n", "save", false},
		{"ts interface", "a.ts", "export interface Order {\n}\n", "Order", true},
		{"ts type", "a.ts", "type Order = { id: number };\n", "Order", true},
		{"ts generic type", "a.ts", "type Order<T> = { id: T };\n", "Order", true},
		{"ts type import", "a.ts", "import { type Order, load } from './order';\n", "Order", false},
		{"ts enum", "a.ts", "enum Order { Open }\n", "Order", true},
		{"ts namespace", "a.ts", "namespace Order {\n}\n", "Order", true},
		{"ts type used only", "a.ts", "function f(o: Order) {}\n", "Order", false},
		{"py positive", "a.py", "def load_user(user_id):\n    return user_id\n", "load_user", true},
		{"py negative", "a.py", "load_user(1)\n", "load_user", false},
		{"rs positive with lifetime", "a.rs", "fn first<'a>(x: &'a str) {}\nfn save() {}\n", "save", true},
		{"rs negative", "a.rs", "save(x);\n", "save", false},
		{"rs after a raw string", "a.rs", "let p = r\"C:\\dir\\\";\nfn save() {}\nlet q = \"x\";\n", "save", true},
		{"rs after a raw string with hashes", "a.rs", "let p = br#\"a \" b\"#;\nfn save() {}\nlet q = \"x\";\n", "save", true},
		{"rs inside a raw string", "a.rs", "let p = r#\"\nfn save() {}\n\"#;\n", "save", false},
		{"rs raw string that never ends", "a.rs", "let p = r#\"a\nfn save() {}\n", "save", true},
		{"rs name that ends in r", "a.rs", "bar!(\"a\"); fn save() {}\n", "save", true},
		{"sh export", "a.sh", "export TOKEN_DIR=/x\n", "TOKEN_DIR", true},
		{"sh readonly", "a.sh", "readonly TOKEN_DIR=/x\n", "TOKEN_DIR", true},
		{"sh export readonly", "a.sh", "export readonly TOKEN_DIR=/x\n", "TOKEN_DIR", true},
		{"sh variable named export", "a.sh", "export=/x\n", "export", true},
		{"sh exported variable named readonly", "a.sh", "export readonly=/x\n", "readonly", true},
		{"sh export of a name only", "a.sh", "export TOKEN_DIR\n", "TOKEN_DIR", false},
		{"sh positive", "a.sh", "function deploy() {\n  echo hi\n}\n", "deploy", true},
		{"sh negative", "a.sh", "deploy now\n", "deploy", false},
		{"abap positive", "a.abap", "METHOD save.\n", "SAVE", true},
		{"abap negative", "a.abap", "lo_doc->save( ).\n", "SAVE", false},
		{"jvm positive typed line", "a.java", "public void name() {\n", "name", true},
		{"jvm negative typed call", "a.java", "return name(x);\n", "name", false},
		{"c positive typed line", "a.c", "static int name(int x) {\n", "name", true},
		{"c negative typed call", "a.c", "return name(x);\n", "name", false},
		{"rb positive", "a.rb", "def save\nend\n", "save", true},
		{"rb negative", "a.rb", "save(1)\n", "save", false},
		{"php positive", "a.php", "function save() {}\n", "save", true},
		{"php negative", "a.php", "save();\n", "save", false},
		{"swift positive", "a.swift", "func save() {}\n", "save", true},
		{"swift negative", "a.swift", "save()\n", "save", false},
		{"markup negative attribute value", "a.xml", "<Button press=\".onSave\"/>\n", "onSave", false},
		{"keyword line declares nothing", "a.js", "if (cond) {\n}\n", "if", false},
		{"name in a comment", "a.js", "// function save() {}\n", "save", false},
		{"name in a string", "a.js", "var s = \"function save() {}\"\n", "save", false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			fam := familyOf(row.file)
			got := declares(mask(row.text, fam), row.ident, fam)
			if got != row.want {
				t.Errorf("declares(%s %q, %q) = %v, want %v", fam, row.text, row.ident, got, row.want)
			}
		})
	}
}

func TestMaskKeepsNamesInMarkup(t *testing.T) {
	masked := mask("<Button press=\".onSave\"/>\n<!-- press=\".onClose\" -->\n", famMarkup)
	if !strings.Contains(masked, ".onSave") {
		t.Errorf("mask dropped the attribute name: %q", masked)
	}
	if strings.Contains(masked, "onClose") {
		t.Errorf("mask kept the comment name: %q", masked)
	}
}

func TestMaskUnterminated(t *testing.T) {
	masked := mask("var s = \"secret\nfunc Keep() {}\n", famJS)
	if strings.Contains(masked, "secret") {
		t.Errorf("unterminated string kept its text: %q", masked)
	}
	if !strings.Contains(masked, "Keep") {
		t.Errorf("unterminated string masked past its line: %q", masked)
	}
	masked = mask("/* secret\nfunc Keep() {}\n", famJS)
	if strings.Contains(masked, "secret") || strings.Contains(masked, "Keep") {
		t.Errorf("unterminated block comment masked to the line: %q", masked)
	}
	masked = mask("let p = r#\"secret\"\nfn keep() {}\n", famRs)
	if strings.Contains(masked, "secret") || !strings.Contains(masked, "keep") {
		t.Errorf("unterminated raw string does not end with its line: %q", masked)
	}
}

func TestScopeWarningsLanguages(t *testing.T) {
	ui5Project := config.Project{Files: config.Files{Source: []string{"**/*.js", "**/*.xml"}}}
	abapProject := config.Project{Files: config.Files{Source: []string{"**/*.abap", "**/*.py"}}}
	rows := []struct {
		name    string
		files   map[string]string
		brief   string
		scope   []string
		project config.Project
		want    []string
	}{
		{
			name: "rust fn declared and called",
			files: map[string]string{
				"src/lib.rs":    "pub fn run_thing() -> i32 {\n    0\n}\n",
				"src/caller.rs": "fn main() {\n    run_thing();\n}\n",
				"src/own.rs":    "let run_thing = 1;\n",
			},
			brief: "change `run_thing`",
			scope: []string{"src/lib.rs"},
			want: []string{
				"scope: run_thing (declared in src/lib.rs) is used outside the scope: src/caller.rs",
			},
		},
		{
			name: "python def declared and called",
			files: map[string]string{
				"app/core.py":        "def load_user(user_id):\n    return user_id\n",
				"tests/test_core.py": "from app.core import load_user\n\nload_user(1)\n",
			},
			brief: "change `load_user`",
			scope: []string{"app/core.py"},
			want: []string{
				"scope: load_user (declared in app/core.py) is used outside the scope: tests/test_core.py",
			},
		},
		{
			name: "ui5 controller method used in a view",
			files: map[string]string{
				"webapp/controller/App.controller.js": "sap.ui.define([], function () {\n\treturn {\n\t\tonSave: function () {\n\t\t};\n\t};\n});\n",
				"webapp/view/App.view.xml":            "<mvc:View xmlns:mvc=\"sap.ui.core.mvc\" xmlns=\"sap.m\">\n  <Button text=\"Save\" press=\".onSave\"/>\n</mvc:View>\n",
			},
			brief:   "change `onSave`",
			scope:   []string{"webapp/controller/App.controller.js"},
			project: ui5Project,
			want: []string{
				"scope: onSave (declared in webapp/controller/App.controller.js) is used outside the scope: webapp/view/App.view.xml",
			},
		},
		{
			name: "shell function declared and called",
			files: map[string]string{
				"scripts/lib.sh": "deploy_app() {\n  echo hi\n}\n",
				"scripts/run.sh": "deploy_app now\n",
			},
			brief: "change `deploy_app`",
			scope: []string{"scripts/lib.sh"},
			want: []string{
				"scope: deploy_app (declared in scripts/lib.sh) is used outside the scope: scripts/run.sh",
			},
		},
		{
			name: "typescript interface used in another file",
			files: map[string]string{
				"src/order.ts": "export interface Order {\n  id: number;\n}\n",
				"src/list.ts":  "const orders: Order[] = [];\n",
			},
			brief: "change `Order`",
			scope: []string{"src/order.ts"},
			want: []string{
				"scope: Order (declared in src/order.ts) is used outside the scope: src/list.ts",
			},
		},
		{
			name: "exported shell variable used in another file",
			files: map[string]string{
				"scripts/env.sh": "export TOKEN_DIR=/x\n",
				"scripts/run.sh": "ls $TOKEN_DIR\n",
			},
			brief: "change `TOKEN_DIR`",
			scope: []string{"scripts/env.sh"},
			want: []string{
				"scope: TOKEN_DIR (declared in scripts/env.sh) is used outside the scope: scripts/run.sh",
			},
		},
		{
			name: "rust fn declared after a raw string",
			files: map[string]string{
				"src/lib.rs":    "const DIR: &str = r\"C:\\dir\\\";\npub fn run_thing() {}\nconst END: &str = \"x\";\n",
				"src/caller.rs": "fn main() {\n    run_thing();\n}\n",
			},
			brief: "change `run_thing`",
			scope: []string{"src/lib.rs"},
			want: []string{
				"scope: run_thing (declared in src/lib.rs) is used outside the scope: src/caller.rs",
			},
		},
		{
			name: "python name in lua js and go files",
			files: map[string]string{
				"app/core.py":      "def load_user(user_id):\n    return user_id\n",
				"scripts/tool.lua": "local u = load_user(1)\n",
				"web/app.js":       "load_user(1);\n",
				"cmd/main.go":      "package main\n\nfunc main() { load_user() }\n",
			},
			brief: "change `load_user`",
			scope: []string{"app/core.py"},
			want: []string{
				"scope: load_user (declared in app/core.py) is used outside the scope: scripts/tool.lua",
			},
		},
		{
			name: "word only in a comment outside",
			files: map[string]string{
				"app/core.py":        "def load_user(user_id):\n    return user_id\n",
				"tests/test_core.py": "# load_user is mentioned here\n",
			},
			brief: "change `load_user`",
			scope: []string{"app/core.py"},
		},
		{
			name: "word only in a string outside",
			files: map[string]string{
				"app/core.py":  "def load_user(user_id):\n    return user_id\n",
				"app/other.py": "MESSAGE = \"load_user\"\n",
			},
			brief: "change `load_user`",
			scope: []string{"app/core.py"},
		},
		{
			name: "abap method save called in lower case",
			files: map[string]string{
				"src/zcl_doc.abap": "CLASS zcl_doc IMPLEMENTATION.\n  METHOD SAVE.\n  ENDMETHOD.\nENDCLASS.\n",
				"src/zcl_use.abap": "REPORT zuse.\n  lo_doc->save( ).\n",
				"script.py":        "save = 1\n",
			},
			brief:   "change `SAVE`",
			scope:   []string{"src/zcl_doc.abap"},
			project: abapProject,
			want: []string{
				"scope: SAVE (declared in src/zcl_doc.abap) is used outside the scope: src/zcl_use.abap",
			},
		},
		{
			name: "unknown extension keeps the word rule",
			files: map[string]string{
				"lib/a.lua": "save_doc = 1\n",
				"lib/b.lua": "save_doc()\n",
			},
			brief: "change `save_doc`",
			scope: []string{"lib/a.lua"},
			want: []string{
				"scope: save_doc (named in lib/a.lua) is used outside the scope: lib/b.lua",
			},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := scopeRepo(t, row.files)
			got := Warnings(repo, row.brief, row.scope, row.project)
			if len(got) != len(row.want) {
				t.Fatalf("Warnings = %q, want %q", got, row.want)
			}
			for i := range row.want {
				if got[i] != row.want[i] {
					t.Errorf("line %d = %q, want %q", i, got[i], row.want[i])
				}
			}
		})
	}
}

func TestScopeWarningsShortDeclaredName(t *testing.T) {
	rows := []struct {
		name  string
		files map[string]string
		brief string
		scope []string
		want  []string
	}{
		{
			name: "short function called through use shape",
			files: map[string]string{
				"lib/a.js": "function ab() {\n  return 1;\n}\n",
				"lib/b.js": "ab();\n",
			},
			brief: "change `ab`",
			scope: []string{"lib/a.js"},
			want: []string{
				"scope: ab (declared in lib/a.js) is used outside the scope: lib/b.js",
			},
		},
		{
			name: "short python name held as a bare word",
			files: map[string]string{
				"app/a.py": "ix = 0\n",
				"app/b.py": "for ix in rows:\n    print(ix)\n",
			},
			brief: "change `ix`",
			scope: []string{"app/a.py"},
		},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			repo := scopeRepo(t, row.files)
			got := Warnings(repo, row.brief, row.scope, config.Project{})
			if len(got) != len(row.want) {
				t.Fatalf("Warnings = %q, want %q", got, row.want)
			}
			for i := range row.want {
				if got[i] != row.want[i] {
					t.Errorf("line %d = %q, want %q", i, got[i], row.want[i])
				}
			}
		})
	}
}
