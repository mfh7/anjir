package unlisted

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// sources accepts the source files of the tests' languages, not Markdown.
func sources(f string) bool {
	return slices.Contains([]string{".go", ".py", ".js", ".rs"}, path.Ext(f))
}

// changeNames is the declared names of changes, in order.
func changeNames(changes []change) []string {
	var out []string
	for _, c := range changes {
		out = append(out, c.name)
	}
	return out
}

// goDiff changes a Go file and one with a Git-quoted path and deletes a third,
// with lines that declare nothing, a multi-line raw string and comment too.
const goDiff = `diff --git a/flow/flow.go b/flow/flow.go
@@ -10,6 +10,12 @@ func (t *T) fromBrief(ctx int) error {
 	keep := 1
+func NewThing(x int) error {
-type Old struct {
+	local := 1
+// func Commented(x int)
+	var inner int
+const Top = 1
+var (
+func (r R[K]) Method(x K) {
+	go func(x int) {
+	s := "func Quoted("
+func main() {
+func NewThing() {
` + "+const doc = `\n+func Fake() {\n+`\n" + `+/*
+type Hidden int
+*/
diff --git "a/flow/sp ace.go" "b/flow/sp ace.go"
@@ -1 +1,2 @@
+func Spaced() {
diff --git a/flow/gone.go b/flow/gone.go
deleted file mode 100644
@@ -1,3 +0,0 @@
-package flow
-func Gone() {}
`

// TestChangedNamesGo: each hunk side is scanned as Go tokens: the hunk's
// enclosing declaration, then every top-level func, method, type, const and
// var on a changed line of the new side and of the old side, in first-seen
// order; comments and strings (one-line or multi-line), indented lines,
// grouped specs, closures, main and repeats declare nothing; a Git-quoted path
// is unquoted; every touched file is in the diff's files, a deleted one
// included.
func TestChangedNamesGo(t *testing.T) {
	changes, files, cut := changedNames(goDiff, sources)
	want := []string{"fromBrief", "NewThing", "Top", "Method", "doc", "Old", "Spaced", "Gone"}
	if got := changeNames(changes); !slices.Equal(got, want) || cut != 0 {
		t.Fatalf("names = %q, cut %d; want %q, 0", got, cut, want)
	}
	if changes[6].file != "flow/sp ace.go" || changes[7].file != "flow/gone.go" {
		t.Errorf("files of Spaced, Gone = %q, %q", changes[6].file, changes[7].file)
	}
	if !files["flow/flow.go"] || !files["flow/sp ace.go"] || !files["flow/gone.go"] || len(files) != 3 {
		t.Errorf("files = %v, want the three touched files", files)
	}
}

// genericDiff changes Python, JavaScript, Rust and Markdown files.
const genericDiff = `diff --git a/shop.py b/shop.py
@@ -1,3 +1,4 @@ class Shop:
+    def add_item(self):
+    count = 1
diff --git a/web/load.js b/web/load.js
@@ -1 +1,4 @@
+export function loadAll(a) {
+const LIMIT = 3
+  const inner = 1
+export default function (x) {
diff --git a/src/parse.rs b/src/parse.rs
@@ -1 +1,2 @@
+pub fn parse_line(s: &str) -> u8 {
+struct Point {
diff --git a/README.md b/README.md
@@ -1 +1 @@
+the type of thing
`

// TestChangedNamesGeneric: other languages give a declaration word's next
// identifier, const, let and var only at a line's start; Markdown gives none.
func TestChangedNamesGeneric(t *testing.T) {
	changes, files, _ := changedNames(genericDiff, sources)
	want := []string{"Shop", "add_item", "loadAll", "LIMIT", "parse_line", "Point"}
	if got := changeNames(changes); !slices.Equal(got, want) {
		t.Fatalf("names = %q, want %q", got, want)
	}
	if !files["README.md"] || len(files) != 4 {
		t.Errorf("files = %v, want the four touched files", files)
	}
}

// fakeGrep returns the files of each name from hits, or err.
func fakeGrep(hits map[string][]string, err error) func(string) ([]string, error) {
	return func(name string) ([]string, error) { return hits[name], err }
}

// texts is "tag text" of each line.
func texts(lines []briefcheck.Line) []string {
	var out []string
	for _, l := range lines {
		out = append(out, l.Tag+" "+l.Text)
	}
	return out
}

// oneFile is a diff block that changes Helper and Other in a.go.
const oneFile = "diff --git a/a.go b/a.go\n--- a/a.go\n+++ b/a.go\n@@ -1 +1,2 @@ func Helper() {\n+func Other() {\n"

// TestLines: a use in a diff file or a file the brief names (by base name, not
// inside a longer name) is no warning; any other use is one warning, five
// files shown; a grep error ends the group; no declared name gives no lines.
func TestLines(t *testing.T) {
	cases := []struct {
		name  string
		brief string
		hits  map[string][]string
		err   error
		want  []string
	}{
		{
			name:  "all listed",
			brief: "The task also reads pkg/b.go.",
			hits:  map[string][]string{"Helper": {"a.go", "pkg/b.go"}, "Other": {"a.go"}},
			want:  []string{"ok unlisted: names the diff block declares: 2; every use is in the diff's files or in a file the brief names"},
		},
		{
			name:  "unlisted use",
			brief: "Callers: xb.go and b.go.bak are other files.",
			hits:  map[string][]string{"Helper": {"a.go", "pkg/b.go"}, "Other": {"c.go", "d.go", "e.go", "f.go", "g.go", "h.go", "i.go"}},
			want: []string{
				"ok unlisted: names the diff block declares: 2; 2 used in files neither the diff nor the brief names (warnings, not findings):",
				"warn unlisted: Helper (a.go) is used in files neither the diff nor the brief names: pkg/b.go",
				"warn unlisted: Other (a.go) is used in files neither the diff nor the brief names: c.go, d.go, e.go, f.go, g.go (+2 more)",
			},
		},
		{
			name: "grep fails",
			err:  errors.New("git grep: boom\nexit 2"),
			want: []string{
				"ok unlisted: names the diff block declares: 2; the search stopped:",
				"warn unlisted: grep failed: git grep: boom; exit 2",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := texts(Lines(oneFile, tc.brief, sources, fakeGrep(tc.hits, tc.err)))
			if !slices.Equal(got, tc.want) {
				t.Errorf("lines =\n%q\nwant\n%q", got, tc.want)
			}
		})
	}
	if got := Lines("diff --git a/x.md b/x.md\n@@ -1 +1 @@\n+func Nope() {\n", "", sources, fakeGrep(nil, nil)); got != nil {
		t.Errorf("no declarations: lines = %q, want none", texts(got))
	}
}

// TestLinesCaps: past maxNames the heading counts declared and followed names
// and never claims all uses; past maxLines the rest are counted on one line; a
// grep error after both caps is the last line.
func TestLinesCaps(t *testing.T) {
	var b strings.Builder
	b.WriteString("diff --git a/a.go b/a.go\n@@ -1 +1 @@\n")
	hits := map[string][]string{}
	for i := range maxNames + 5 {
		fmt.Fprintf(&b, "+func F%d() {\n", i)
		if i < maxLines+5 {
			hits[fmt.Sprintf("F%d", i)] = []string{"far.go"}
		}
	}
	declares := fmt.Sprintf("ok unlisted: names the diff block declares: %d, followed: %d (cap %d)", maxNames+5, maxNames, maxNames)
	lines := texts(Lines(b.String(), "", sources, fakeGrep(hits, nil)))
	head := fmt.Sprintf("%s; %d used in files neither the diff nor the brief names (warnings, not findings):", declares, maxLines+5)
	tail := fmt.Sprintf("warn unlisted: ... and 5 more names with unlisted uses (cap %d lines)", maxLines)
	if len(lines) != maxLines+2 || lines[0] != head || lines[len(lines)-1] != tail {
		t.Errorf("%d lines, head %q, tail %q; want %d, %q, %q", len(lines), lines[0], lines[len(lines)-1], maxLines+2, head, tail)
	}
	clear := texts(Lines(b.String(), "", sources, fakeGrep(nil, nil)))
	if want := []string{declares + "; every use of the names followed is in the diff's files or in a file the brief names"}; !slices.Equal(clear, want) {
		t.Errorf("no uses: lines = %q, want %q", clear, want)
	}
	failAt := maxLines + 3
	failing := func(name string) ([]string, error) {
		if name == fmt.Sprintf("F%d", failAt) {
			return nil, errors.New("boom")
		}
		return hits[name], nil
	}
	want := []string{declares + "; the search stopped:", "warn unlisted: grep failed: boom"}
	if got := texts(Lines(b.String(), "", sources, failing)); !slices.Equal(got, want) {
		t.Errorf("failure after the caps: lines = %q, want %q", got, want)
	}
}
