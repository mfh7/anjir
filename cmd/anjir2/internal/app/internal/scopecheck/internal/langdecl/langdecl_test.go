package langdecl

import (
	"strings"
	"testing"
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
			fam := FamilyOf(row.file)
			got := Declares(Mask(row.text, fam), row.ident, fam)
			if got != row.want {
				t.Errorf("declares(%s %q, %q) = %v, want %v", fam, row.text, row.ident, got, row.want)
			}
		})
	}
}

func TestMaskKeepsNamesInMarkup(t *testing.T) {
	masked := Mask("<Button press=\".onSave\"/>\n<!-- press=\".onClose\" -->\n", FamMarkup)
	if !strings.Contains(masked, ".onSave") {
		t.Errorf("mask dropped the attribute name: %q", masked)
	}
	if strings.Contains(masked, "onClose") {
		t.Errorf("mask kept the comment name: %q", masked)
	}
}

func TestMaskUnterminated(t *testing.T) {
	masked := Mask("var s = \"secret\nfunc Keep() {}\n", famJS)
	if strings.Contains(masked, "secret") {
		t.Errorf("unterminated string kept its text: %q", masked)
	}
	if !strings.Contains(masked, "Keep") {
		t.Errorf("unterminated string masked past its line: %q", masked)
	}
	masked = Mask("/* secret\nfunc Keep() {}\n", famJS)
	if strings.Contains(masked, "secret") || strings.Contains(masked, "Keep") {
		t.Errorf("unterminated block comment masked to the line: %q", masked)
	}
	masked = Mask("let p = r#\"secret\"\nfn keep() {}\n", famRs)
	if strings.Contains(masked, "secret") || !strings.Contains(masked, "keep") {
		t.Errorf("unterminated raw string does not end with its line: %q", masked)
	}
}
