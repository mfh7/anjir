package briefcheck

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// stubParse is a Parser that records the words it gets and answers with the
// launch and the errors given to it.
func stubParse(l Launch, errs []error, words *[]string) Parser {
	return func(args []string) (Launch, []error) {
		if words != nil {
			*words = args
		}
		return l, errs
	}
}

// findingTexts returns the texts of the finding lines, in order.
func findingTexts(lines []Line) []string {
	var out []string
	for _, l := range lines {
		if l.Tag == tagFail {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestLaunchLineExactlyOne: a plain line, a bullet, a backticked line and a
// fenced line each read as the one launch line, with the words intact.
func TestLaunchLineExactlyOne(t *testing.T) {
	for _, tc := range []struct{ name, line string }{
		{"plain", `anjir2 run "do it" --scope a.go`},
		{"bullet", `- anjir2 run "do it" --scope a.go`},
		{"prompt", `$ anjir2 run "do it" --scope a.go`},
		{"backticked", "`anjir2 run \"do it\" --scope a.go`"},
		{"fenced", "```anjir2 run \"do it\" --scope a.go```"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			parse := stubParse(Launch{Scope: []string{"a.go"}, Decision: "D-749"}, nil, &got)
			lines := checkLaunch([]string{"# a brief", tc.line, ""}, parse)
			if texts := findingTexts(lines); len(texts) != 0 {
				t.Fatalf("findings = %q, want none", texts)
			}
			want := []string{"do it", "--scope", "a.go"}
			if !slices.Equal(got, want) {
				t.Fatalf("words = %q, want %q", got, want)
			}
		})
	}
}

// TestLaunchLineNoneOrMany: no launch line and three launch lines each give
// one finding, and the flags are not read.
func TestLaunchLineNoneOrMany(t *testing.T) {
	var called bool
	parse := func([]string) (Launch, []error) {
		called = true
		return Launch{}, nil
	}
	got := checkLaunch([]string{"# a brief", "text", ""}, Parser(parse))
	want := []Line{{Tag: tagFail, Text: "launch: no anjir2 run line"}}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	got = checkLaunch([]string{
		"# a brief",
		`anjir2 run "a"`,
		"text",
		"- `anjir2 run \"b\"`",
		"```anjir2 run \"c\"```",
	}, Parser(parse))
	want = []Line{{Tag: tagFail, Text: "launch: 3 anjir2 run lines (lines 2, 4, 5); check the part's own task file"}}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
	if called {
		t.Error("the parser ran although there was no one launch line")
	}
}

// TestLaunchShellExpansion: every shell form but the task read from a file is
// a finding, and the allowed form passes only as the task word.
func TestLaunchShellExpansion(t *testing.T) {
	for _, tc := range []struct{ line, want string }{
		{`anjir2 run "$SCOPE"`, "launch: line 2 uses a shell expansion $SCOPE; write the values literally"},
		{`anjir2 run "${X}"`, "launch: line 2 uses a shell expansion ${X}; write the values literally"},
		{`anjir2 run "$(pwd)"`, "launch: line 2 uses a shell expansion $(pwd); write the values literally"},
		{"anjir2 run `date`", "launch: line 2 uses a shell expansion `; write the values literally"},
		// The cat form passes only as the task word: a flag value, a word with
		// text around it and an unquoted form are expansions like any other.
		{`anjir2 run "task" --scope a.go --test-cmd "$(cat /dev/null)"`,
			"launch: line 2 uses a shell expansion $(cat /dev/null); write the values literally"},
		{`anjir2 run "do $(cat /a)"`, "launch: line 2 uses a shell expansion $(cat /a); write the values literally"},
		{`anjir2 run x"$(cat /a)"`, "launch: line 2 uses a shell expansion $(cat /a); write the values literally"},
		{`anjir2 run $(cat /a)`, "launch: line 2 uses a shell expansion $(cat /a); write the values literally"},
		{`anjir2 run "$(cat /a)" --scope "$(cat /a)"`,
			"launch: line 2 uses a shell expansion $(cat /a); write the values literally"},
	} {
		got := checkLaunch([]string{"# a brief", tc.line},
			stubParse(Launch{Scope: []string{"a.go"}, Task: "task"}, nil, nil))
		if texts := findingTexts(got); !slices.Contains(texts, tc.want) {
			t.Errorf("%q: findings = %q, want one %q", tc.line, texts, tc.want)
		}
	}

	task := filepath.ToSlash(filepath.Join(t.TempDir(), "t.md"))
	if err := os.WriteFile(task, []byte("task\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var words []string
	word := "$(cat " + task + ")"
	line := `anjir2 run --detach "` + word + `" --scope a.go`
	got := checkLaunch([]string{"# a brief", line},
		stubParse(Launch{Scope: []string{"a.go"}, Task: word}, nil, &words))
	if texts := findingTexts(got); len(texts) != 0 {
		t.Fatalf("findings = %q, want none for %q", texts, line)
	}
	if want := []string{"--detach", word, "--scope", "a.go"}; !slices.Equal(words, want) {
		t.Fatalf("words = %q, want %q", words, want)
	}
	if warn := (Line{Tag: tagWarn, Text: "launch: the task file " + task + " does not exist yet"}); slices.Contains(got, warn) {
		t.Errorf("lines = %v, want no missing-file warning for an existing file", got)
	}

	// The cat form appears at most once, and that once only as the task word
	// (D-754): a second one is a finding even when its text equals the task.
	devnull := "$(cat /dev/null)"
	two := `anjir2 run "` + devnull + `" --scope a.go --test-cmd "` + devnull + `"`
	got = checkLaunch([]string{"# a brief", two},
		stubParse(Launch{Scope: []string{"a.go"}, Task: devnull}, nil, nil))
	want := []string{"launch: line 2 uses a shell expansion $(cat /dev/null); write the values literally"}
	if texts := findingTexts(got); !slices.Equal(texts, want) {
		t.Fatalf("findings = %q, want one %q for %q", texts, want, two)
	}

	// One cat word equal to the task passes.
	one := `anjir2 run "` + devnull + `" --scope a.go`
	got = checkLaunch([]string{"# a brief", one},
		stubParse(Launch{Scope: []string{"a.go"}, Task: devnull}, nil, nil))
	if texts := findingTexts(got); len(texts) != 0 {
		t.Fatalf("findings = %q, want none for %q", texts, one)
	}

	// A flag that did not parse reads no task, so the first whole-word form is
	// left to the flag finding; a second one is still the count's finding
	// (D-755).
	flagErr := []error{FlagError{Err: errors.New("flag provided but not defined: -bogus")}}
	twoBlind := `anjir2 run "$(cat /a)" --scope "$(cat /a)" --bogus`
	got = checkLaunch([]string{"# a brief", twoBlind}, stubParse(Launch{Scope: []string{"a.go"}}, flagErr, nil))
	want = []string{
		"launch: line 2 uses a shell expansion $(cat /a); write the values literally",
		"flag provided but not defined: -bogus",
	}
	if texts := findingTexts(got); !slices.Equal(texts, want) {
		t.Fatalf("findings = %q, want %q for %q", texts, want, twoBlind)
	}

	// A line whose flags parsed but that names no task has no task to compare
	// with, and no flag stopped it, so its cat form is a finding.
	blind := `anjir2 run --test-cmd "$(cat /dev/null)" --scope a.go`
	got = checkLaunch([]string{"# a brief", blind}, stubParse(Launch{Scope: []string{"a.go"}}, nil, nil))
	want = []string{"launch: line 2 uses a shell expansion $(cat /dev/null); write the values literally"}
	if texts := findingTexts(got); !slices.Equal(texts, want) {
		t.Fatalf("findings = %q, want one %q for %q", texts, want, blind)
	}
}

// TestLaunchWordsQuotes: single quotes, double quotes and a backslash each
// join their word, an escaped quote stays inside a double-quoted word, and an
// unclosed quote is one finding.
func TestLaunchWordsQuotes(t *testing.T) {
	var words []string
	line := `anjir2 run 'the task' "second one" a\ b --scope a.go`
	got := checkLaunch([]string{line}, stubParse(Launch{Scope: []string{"a.go"}, Task: "the task"}, nil, &words))
	if texts := findingTexts(got); len(texts) != 0 {
		t.Fatalf("findings = %q, want none", texts)
	}
	want := []string{"the task", "second one", "a b", "--scope", "a.go"}
	if !slices.Equal(words, want) {
		t.Fatalf("words = %q, want %q", words, want)
	}

	// An escaped quote and an escaped backslash stay in the word; a backslash
	// inside single quotes is a plain byte.
	for _, tc := range []struct{ line, task string }{
		{`"fix the \"quoted\" text" --scope a.go`, `fix the "quoted" text`},
		{`"a \\ b" --scope a.go`, `a \ b`},
		{`'a \ b' --scope a.go`, `a \ b`},
	} {
		got = checkLaunch([]string{"# a brief", "anjir2 run " + tc.line},
			stubParse(Launch{Scope: []string{"a.go"}, Task: tc.task}, nil, &words))
		if texts := findingTexts(got); len(texts) != 0 {
			t.Errorf("%s: findings = %q, want none", tc.line, texts)
		}
		if len(words) == 0 || words[0] != tc.task {
			t.Errorf("%s: words = %q, want the task %q", tc.line, words, tc.task)
		}
	}

	got = checkLaunch([]string{`anjir2 run "unclosed --scope a.go`}, stubParse(Launch{}, nil, nil))
	if texts := findingTexts(got); len(texts) != 1 || !strings.Contains(texts[0], "unclosed quote") {
		t.Fatalf("findings = %q, want one about an unclosed quote", texts)
	}
}

// TestLaunchDecisionPlaceholder: the template's D-NNN is a finding; a real
// decision is not.
func TestLaunchDecisionPlaceholder(t *testing.T) {
	got := checkLaunch([]string{`anjir2 run "a" --scope a.go --decision D-NNN`},
		stubParse(Launch{Scope: []string{"a.go"}, Decision: "D-NNN"}, nil, nil))
	want := "launch: --decision D-NNN is a placeholder"
	if texts := findingTexts(got); !slices.Equal(texts, []string{want}) {
		t.Fatalf("findings = %q, want %q", texts, want)
	}
	got = checkLaunch([]string{`anjir2 run "a" --scope a.go --decision D-749`},
		stubParse(Launch{Scope: []string{"a.go"}, Decision: "D-749"}, nil, nil))
	if texts := findingTexts(got); len(texts) != 0 {
		t.Fatalf("findings = %q, want none", texts)
	}
}

// TestLaunchNoScopeWarns: a launch line without --scope gets one warning, not
// a finding.
func TestLaunchNoScopeWarns(t *testing.T) {
	got := checkLaunch([]string{`anjir2 run "a"`}, stubParse(Launch{Decision: "D-749"}, nil, nil))
	want := []Line{{Tag: tagWarn, Text: "launch: no --scope: the run has no path limit"}}
	if !slices.Equal(got, want) {
		t.Fatalf("lines = %v, want %v", got, want)
	}
}

// TestLaunchTitleOnlyWithSections: a brief with a section heading whose launch
// line passes only a title is a finding naming the cure; the whole-word cat
// form passes, a heading inside a fence is no section, and a brief with no
// launch line keeps its old finding.
func TestLaunchTitleOnlyWithSections(t *testing.T) {
	const cure = `launch: line 5 passes only the title "do it", not the brief file; use "$(cat <brief file>)" as the task: a launch that passes only a title carries no brief to the writer`
	head := []string{"## Goal", "", "Deliver the thing.", ""}
	title := `anjir2 run "do it" --scope a.go`
	parse := func(task string) Parser {
		return stubParse(Launch{Scope: []string{"a.go"}, Task: task}, nil, nil)
	}
	got := checkLaunch(append(append([]string{}, head...), title), parse("do it"))
	want := []Line{{Tag: tagFail, Text: cure}}
	if !slices.Equal(got, want) {
		t.Errorf("title only: findings = %v, want %v", got, want)
	}

	// A heading inside a fence is no section, so the title passes as before.
	fenced := []string{"```", "## Goal", "```", "", title}
	if got := checkLaunch(fenced, parse("do it")); len(got) != 0 {
		t.Errorf("fenced heading: findings = %v, want none", got)
	}

	// A CRLF heading counts as a section.
	crlf := []string{"## Goal\r", "", "Deliver the thing.\r", "", title}
	if got := checkLaunch(crlf, parse("do it")); !slices.Equal(got, want) {
		t.Errorf("CRLF heading: findings = %v, want %v", got, want)
	}

	// The whole-word cat form as the task word passes.
	task := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(task, []byte("task\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	word := "$(cat " + task + ")"
	cat := `anjir2 run --detach "` + word + `" --scope a.go`
	if got := checkLaunch(append(append([]string{}, head...), cat), parse(word)); len(got) != 0 {
		t.Errorf("cat form: findings = %v, want none", got)
	}

	// A cat task whose file does not exist gives only the existing
	// missing-file warning, with no title finding.
	missing := filepath.Join(t.TempDir(), "missing.md")
	missingWord := "$(cat " + missing + ")"
	missingLine := `anjir2 run --detach "` + missingWord + `" --scope a.go`
	got = checkLaunch(append(append([]string{}, head...), missingLine), parse(missingWord))
	want = []Line{{Tag: tagWarn, Text: "launch: the task file " + missing + " does not exist yet"}}
	if !slices.Equal(got, want) {
		t.Errorf("missing cat file: findings = %v, want %v", got, want)
	}

	// A brief with sections and no launch line keeps today's finding.
	got = checkLaunch(head, parse("do it"))
	want = []Line{{Tag: tagFail, Text: "launch: no anjir2 run line"}}
	if !slices.Equal(got, want) {
		t.Errorf("no launch line: findings = %v, want %v", got, want)
	}
}

// TestLaunchTitleOnlyWithoutSections: a brief with no section heading keeps
// today's silence for a title-only task word, so a light-path task is
// untouched.
func TestLaunchTitleOnlyWithoutSections(t *testing.T) {
	got := checkLaunch([]string{"# a brief", "", `anjir2 run "do it" --scope a.go`},
		stubParse(Launch{Scope: []string{"a.go"}, Task: "do it"}, nil, nil))
	if len(got) != 0 {
		t.Errorf("findings = %v, want none for a brief with no sections", got)
	}
}
