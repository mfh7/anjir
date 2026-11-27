package briefcheck

import (
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// TestTmpLines: every line that names a shared temp path, prose included, is
// one FAIL line with its line number; the first closed diff block, $TMPDIR,
// paths that only contain tmp and the anjir2 run line are no finding.
func TestTmpLines(t *testing.T) {
	ok := []Line{{Tag: tagOK, Text: "tmp: no line names a shared temp path"}}
	fail := func(n int, p string) Line {
		return Line{Tag: tagFail, Text: "tmp: line " + strconv.Itoa(n) + " names the shared path " + p +
			"; a brief names it in words or uses \"$TMPDIR\", the task's scratch folder"}
	}
	for _, tc := range []struct {
		name string
		text string
		want []Line
	}{
		{"indented", "x\n    awk '/x/' b.md > /tmp/mp1.diff\n", []Line{fail(2, "/tmp/mp1.diff")}},
		{"prose", "never write the patch to /tmp/x.diff.\n", []Line{fail(1, "/tmp/x.diff")}},
		{"prose comma", "the folders /tmp, /var/tmp\n", []Line{fail(1, "/tmp")}},
		{"one-line fence", "```cp a /tmp/x```\n", []Line{fail(1, "/tmp/x")}},
		{"after semicolon", "    true;/tmp/tool\n", []Line{fail(1, "/tmp/tool")}},
		{"pipe and amp", "    a|/tmp/b && c&/tmp/d\n", []Line{fail(1, "/tmp/b")}},
		{"quoted", "```sh\ngit apply \"/tmp/a b\"\n```\n", []Line{fail(2, "/tmp/a")}},
		{"redirect", "    cd /tmp>/dev/null\n", []Line{fail(1, "/tmp")}},
		{"crlf", "```sh\r\ncp a /tmp/x\r\n```\r\n", []Line{fail(2, "/tmp/x")}},
		{"unclosed diff", "```diff\n+x\n    cp a /tmp/x\n", []Line{fail(3, "/tmp/x")}},
		{"second diff block", "```diff\n+a\n```\n```diff\n+\tp := \"/tmp/x\"\n```\n", []Line{fail(5, "/tmp/x")}},
		{"span", "- run `cp a /private/tmp/b` first\n", []Line{fail(1, "/private/tmp/b")}},
		{"var tmp", "\tcp a /var/tmp/b\n", []Line{fail(1, "/var/tmp/b")}},
		{"private var tmp", "cp a /private/var/tmp\n", []Line{fail(1, "/private/var/tmp")}},
		{"two lines", "    a > /tmp/x\n    b < /tmp/y\n", []Line{fail(1, "/tmp/x"), fail(2, "/tmp/y")}},
		{"prose after one-line run fence", "```anjir2 run \"$(cat a.md)\"``` then /tmp/x\n", []Line{fail(1, "/tmp/x")}},
		{"tmpdir", "    awk '/x/' b.md > \"$TMPDIR/mp1.diff\"\n", ok},
		{"tmpdir braces", "    cp a ${TMPDIR}/tmp/c\n", ok},
		{"relative tmp", "    cp a b/tmp/c\n", ok},
		{"home tmp", "    cp a ~/tmp/c\n", ok},
		{"tmp prefix", "    cp a /tmpfoo/c /tmp-x\n", ok},
		{"diff block", "```diff\n+\tp := \"/tmp/x\"\n```\n", ok},
		{"crlf diff block is no block", "```diff\r\n+\tp := \"/tmp/x\"\r\n```\r\n", []Line{fail(2, "/tmp/x")}},
		{"tmp plus a name", "    cp a /tmp+cache/b\n", ok},
		{"in parentheses", "the scratch folder (not /tmp.)\n", []Line{fail(1, "/tmp")}},
		{"option value", "    tool --out=/tmp/x\n", []Line{fail(1, "/tmp/x")}},
		{"path list", "    PATH=/usr/bin:/var/tmp/bin\n", []Line{fail(1, "/var/tmp/bin")}},
		{"link", "see [/private/tmp](x)\n", []Line{fail(1, "/private/tmp")}},
		{"run line", "```\nanjir2 run \"$(cat /tmp/t/task.md)\" --scope a.go\n```\n", ok},
		{"prompt run line", "```\n$ anjir2 run \"$(cat /tmp/t/task.md)\" --scope a.go\n```\n", ok},
		{"bullet run line", "- `anjir2 run \"$(cat /tmp/t/task.md)\"`\n", ok},
		{"empty", "", ok},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TmpLines(splitLines([]byte(tc.text))); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("TmpLines =\n%#v\nwant\n%#v", got, tc.want)
			}
		})
	}
}

// TestTmpLinesAfterFailedLaunch: the tmp line follows the launch lines also
// when the run line's flags do not parse, since it reads only the text.
func TestTmpLinesAfterFailedLaunch(t *testing.T) {
	text := "x\n    cp a /tmp/x\n```\nanjir2 run \"$(cat a.md)\" --bogus\n```\n"
	rep, _, ok := Check([]byte(text), func([]string) (Launch, []error) {
		return Launch{}, []error{errors.New("flag provided but not defined: -bogus")}
	})
	if ok {
		t.Fatal("Check ok = true, want false for a launch whose flags do not parse")
	}
	last := rep.Lines[len(rep.Lines)-1]
	if last.Tag != tagFail || !strings.HasPrefix(last.Text, "tmp: line 2 ") {
		t.Errorf("last line = %#v, want the tmp FAIL of line 2", last)
	}
}
