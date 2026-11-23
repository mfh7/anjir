package textcheck

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/briefcheck"
)

// pinFake is the repository seams of the textcheck tests: it records each
// search and answers from its maps.
type pinFake struct {
	names []string
	texts []string
	files map[string][]string
	tests map[string]bool
	err   error
}

// Repo builds the seams from the fake. Hits are keyed "name:<name>" and
// "text:<text>", so a name and a text never share a hit list.
func (f *pinFake) Repo() Repo {
	return Repo{
		Grep: func(name string) ([]string, error) {
			f.names = append(f.names, name)
			return f.hits("name:" + name)
		},
		GrepFixed: func(text string) ([]string, error) {
			f.texts = append(f.texts, text)
			return f.hits("text:" + text)
		},
		IsTest: func(p string) bool { return f.tests[p] },
	}
}

func (f *pinFake) hits(key string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.files[key], nil
}

// pinLineTexts returns the texts of the lines with the given tag.
func pinLineTexts(lines []briefcheck.Line, tag string) []string {
	var out []string
	for _, l := range lines {
		if l.Tag == tag {
			out = append(out, l.Text)
		}
	}
	return out
}

// TestPinsSpans: the span reader and the search each span asks for, from the
// quoted, backticked and line-wrapped spans to the 60-text cap.
func TestPinsSpans(t *testing.T) {
	t.Run("spans and searches", func(t *testing.T) {
		lines := []string{
			"### Pins",
			`"not a section text"`,
			"## Brief questions",
			"1 Goal: one",
			"## Pins",
			"",
			`double "quoted text" next.`,
			"a `wholeName` name and a `fixed text` text.",
			"a quote inside `said \"hi\"` stays whole.",
			"a span wrapped",
			"across two lines: `wrap",
			"ped text`.",
			`short "ab" and "fixed text" again.`,
			"```go `fenced text`",
			`anjir2 run "launch text" --scope a.go`,
			"## Pins",
			`"unclosed text`,
			"`after unclosed`",
		}
		f := &pinFake{}
		got := Pins([]byte(strings.Join(lines, "\n")+"\n"),
			briefcheck.Launch{Line: 15, Scope: []string{"a.go"}}, f.Repo())
		want := []string{
			fmt.Sprintf("pins: %q is in no test file", "quoted text"),
			fmt.Sprintf("pins: %q is in no test file", "wholeName"),
			fmt.Sprintf("pins: %q is in no test file", "fixed text"),
			fmt.Sprintf("pins: %q is in no test file", `said "hi"`),
			fmt.Sprintf("pins: %q is in no test file", "wrap ped text"),
		}
		if !equalStrings(pinLineTexts(got, briefcheck.TagOK), want) {
			t.Errorf("ok lines = %q, want %q", pinLineTexts(got, briefcheck.TagOK), want)
		}
		if !equalStrings(f.names, []string{"wholeName"}) {
			t.Errorf("name searches = %q, want [wholeName]", f.names)
		}
		wantTexts := []string{"quoted text", "fixed text", `said "hi"`, "wrap ped text"}
		if !equalStrings(f.texts, wantTexts) {
			t.Errorf("text searches = %q, want %q", f.texts, wantTexts)
		}
	})

	t.Run("sixty-one texts", func(t *testing.T) {
		lines := []string{"## Pins", ""}
		for i := 0; i < 61; i++ {
			lines = append(lines, fmt.Sprintf("`pin text %02d`", i))
		}
		f := &pinFake{}
		got := Pins([]byte(strings.Join(lines, "\n")+"\n"), briefcheck.Launch{}, f.Repo())
		if len(got) != 61 {
			t.Fatalf("%d lines, want 61", len(got))
		}
		want := "pins: 61 texts in the Pins section; only the first 60 are checked"
		if got[0].Tag != briefcheck.TagWarn || got[0].Text != want {
			t.Errorf("first line = %#v, want the warn %q", got[0], want)
		}
		if len(f.texts) != 60 || f.texts[59] != "pin text 59" {
			t.Errorf("searched %d texts, the last %q, want 60 and %q", len(f.texts), f.texts[len(f.texts)-1], "pin text 59")
		}
		if n := len(pinLineTexts(got, briefcheck.TagOK)); n != 60 {
			t.Errorf("%d ok lines, want 60", n)
		}
	})
}

// TestPinsNoSection: a brief with no Pins section gets the one warning, and a
// section that quotes no text gets the skip line.
func TestPinsNoSection(t *testing.T) {
	t.Run("no section", func(t *testing.T) {
		got := Pins([]byte("## Brief questions\n\n1 Goal: one\n"), briefcheck.Launch{}, (&pinFake{}).Repo())
		want := []string{`pins: no "## Pins" section: old texts not checked`}
		if !equalStrings(pinLineTexts(got, briefcheck.TagWarn), want) {
			t.Errorf("warn lines = %q, want %q", pinLineTexts(got, briefcheck.TagWarn), want)
		}
	})
	t.Run("no span", func(t *testing.T) {
		got := Pins([]byte("## Brief questions\n\n1 Goal: one\n\n## Pins\n\nnothing quoted\n"),
			briefcheck.Launch{}, (&pinFake{}).Repo())
		want := []string{`pins: the "## Pins" section quotes no text`}
		if !equalStrings(pinLineTexts(got, briefcheck.TagSkip), want) {
			t.Errorf("skip lines = %q, want %q", pinLineTexts(got, briefcheck.TagSkip), want)
		}
	})
}

// TestPinsGrepError: a search that fails is one finding with the error's text,
// never a pin left unchecked.
func TestPinsGrepError(t *testing.T) {
	f := &pinFake{err: errors.New("boom")}
	got := Pins([]byte("## Pins\n\n`some old text`\n"), briefcheck.Launch{}, f.Repo())
	want := []string{"pins: grep failed: boom"}
	if !equalStrings(pinLineTexts(got, briefcheck.TagFail), want) {
		t.Errorf("findings = %q, want %q", pinLineTexts(got, briefcheck.TagFail), want)
	}
}

// equalStrings reports whether a and b hold the same strings in the same order.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
