package briefcheck

import (
	"strings"
	"testing"
)

// TestReportFormatAndCounts: the report prints the file, its sha256, one line
// per check in order, then the counts, in the singular or the plural.
func TestReportFormatAndCounts(t *testing.T) {
	rep := Report{SHA: sum([]byte("hello")), Lines: []Line{
		{Tag: tagOK, Text: "questions: 10 answers"},
		{Tag: tagFail, Text: "launch: no anjir2 run line"},
		{Tag: tagWarn, Text: "launch: no --scope: the run has no path limit"},
		{Tag: tagSkip, Text: "tests: no launch flags"},
	}}
	var b strings.Builder
	if err := rep.Print(&b, "/x/t.md"); err != nil {
		t.Fatalf("Print: %v", err)
	}
	want := "brief: /x/t.md sha256 2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824\n" +
		"ok    questions: 10 answers\n" +
		"FAIL  launch: no anjir2 run line\n" +
		"warn  launch: no --scope: the run has no path limit\n" +
		"skip  tests: no launch flags\n" +
		"brief check: 1 finding, 1 warning\n"
	if b.String() != want {
		t.Fatalf("report =\n%s\nwant\n%s", b.String(), want)
	}
	if rep.Findings() != 1 || rep.Warnings() != 1 {
		t.Errorf("findings = %d, warnings = %d, want 1 and 1", rep.Findings(), rep.Warnings())
	}

	two := Report{Lines: []Line{{Tag: tagFail, Text: "a"}, {Tag: tagFail, Text: "b"}}}
	b.Reset()
	if err := two.Print(&b, "/x/t.md"); err != nil {
		t.Fatalf("Print: %v", err)
	}
	want = "brief: /x/t.md\nFAIL  a\nFAIL  b\nbrief check: 2 findings, no warnings\n"
	if b.String() != want {
		t.Fatalf("report =\n%s\nwant\n%s", b.String(), want)
	}

	over := OverSize("/x/t.md")
	b.Reset()
	if err := over.Print(&b, "/x/t.md"); err != nil {
		t.Fatalf("Print: %v", err)
	}
	want = "brief: /x/t.md\n" +
		"FAIL  brief: /x/t.md is over 128 KiB, the limit of one command-line argument on Linux\n" +
		"brief check: 1 finding, no warnings\n"
	if b.String() != want {
		t.Fatalf("over-size report =\n%s\nwant\n%s", b.String(), want)
	}
}
