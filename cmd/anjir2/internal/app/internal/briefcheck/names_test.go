package briefcheck

import (
	"strings"
	"testing"
)

// TestNewTests: a bullet line of the Required tests section that marks the
// name with "(new)" declares it; "(newer)", another section and no section at
// all do not.
func TestNewTests(t *testing.T) {
	text := []byte(`## Required tests

- TestX (new): checks the thing
- TestNewer (newer): checks another thing
- TestPlain: no marker

## Other

- TestElsewhere (new): other section
`)
	got := NewTests(text)
	for _, want := range []string{"TestX"} {
		if !got[want] {
			t.Errorf("NewTests lacks declared name %q: %v", want, got)
		}
	}
	for _, notWant := range []string{"TestNewer", "TestPlain", "TestElsewhere", "new"} {
		if got[notWant] {
			t.Errorf("NewTests declares %q, want it undeclared: %v", notWant, got)
		}
	}
	if got := NewTests([]byte("TestNoSection (new)\n")); got["TestNoSection"] {
		t.Errorf("NewTests with no section declares TestNoSection: %v", got)
	}
}

// TestNewTestsSectionRules: CRLF is read, a heading inside a fence is no
// section boundary, and a repeated heading uses its first occurrence.
func TestNewTestsSectionRules(t *testing.T) {
	text := "```\n" +
		"## Required tests\n\n" +
		"- TestFencedOpening (new)\n" +
		"```\n\n" +
		"## Required tests\n\n" +
		"- TestFirst (new)\n\n" +
		"```\n" +
		"## Other\n" +
		"```\n" +
		"- TestAfterFence (new)\n\n" +
		"## Required tests\n\n" +
		"- TestSecond (new)\n"
	text = strings.ReplaceAll(text, "\n", "\r\n")
	got := NewTests([]byte(text))
	for _, want := range []string{"TestFirst", "TestAfterFence"} {
		if !got[want] {
			t.Errorf("NewTests lacks %q: %v", want, got)
		}
	}
	for _, notWant := range []string{"TestFencedOpening", "TestSecond"} {
		if got[notWant] {
			t.Errorf("NewTests declares %q, want it undeclared: %v", notWant, got)
		}
	}
}

// TestNewTestsFencedExample: a fenced "- TestFooo (new)" declares nothing,
// while a later item outside the fence still declares its name.
func TestNewTestsFencedExample(t *testing.T) {
	text := []byte("## Required tests\n\n" +
		"```\n" +
		"- TestFooo (new)\n" +
		"```\n\n" +
		"- TestLater (new)\n")
	got := NewTests(text)
	if got["TestFooo"] {
		t.Errorf("NewTests declares TestFooo from a fenced example: %v", got)
	}
	if !got["TestLater"] {
		t.Errorf("NewTests lacks TestLater after the fence: %v", got)
	}
}

// TestNewTestsProseNotNew: prose that mentions a name and "new", an unbulleted
// item and an item holding two names declare nothing.
func TestNewTestsProseNotNew(t *testing.T) {
	text := []byte("## Required tests\n\n" +
		"TestFooo is not new.\n" +
		"- TestBar is not new.\n" +
		"TestUnbulleted (new)\n" +
		"- TestOne TestTwo (new)\n")
	got := NewTests(text)
	if len(got) != 0 {
		t.Errorf("NewTests declares names from prose or bad bullets: %v", got)
	}
}
