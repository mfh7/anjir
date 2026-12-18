package briefcheck

import (
	"slices"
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

// TestAcceptanceNames: backtick spans of the Acceptance section give the
// filter names, paths and flags are dropped, prose outside spans is ignored,
// and duplicates keep their first place.
func TestAcceptanceNames(t *testing.T) {
	text := []byte("## Acceptance\n\n" +
		"Run `go test ./pkg/... -run 'TestA|TestB'` and `pytest -k \"test_a or test_b\"`.\n\n" +
		"Prose mentions TestOutsideSpan and TestAlsoOutside.\n\n" +
		"Again `go test ./pkg/... -run 'TestA'`.\n\n" +
		"Paths and flags `./tests/test_path.py -v --count=1` add no name.\n")
	got := AcceptanceNames(text, nil)
	want := []string{"TestA", "TestB", "test_a", "test_b"}
	if !slices.Equal(got, want) {
		t.Errorf("AcceptanceNames = %q, want %q", got, want)
	}
}

// TestAcceptanceNamesSectionRules: CRLF is read, a fenced `## Acceptance` is no
// heading, and a repeated heading uses its first occurrence.
func TestAcceptanceNamesSectionRules(t *testing.T) {
	text := "```\n" +
		"## Acceptance\n\n" +
		"`go test -run TestFencedHeading`\n" +
		"```\n\n" +
		"## Acceptance\n\n" +
		"`go test -run TestFirst`\n\n" +
		"```\n" +
		"## Other\n" +
		"```\n" +
		"`go test -run TestAfterFence`\n\n" +
		"## Acceptance\n\n" +
		"`go test -run TestSecond`\n"
	text = strings.ReplaceAll(text, "\n", "\r\n")
	got := AcceptanceNames([]byte(text), nil)
	want := []string{"TestFirst", "TestAfterFence"}
	if !slices.Equal(got, want) {
		t.Errorf("AcceptanceNames = %q, want %q", got, want)
	}
}

// TestAcceptanceNamesSkipsDiffBlocks: a diff or patch fence holds no command,
// while an sh fence is scanned.
func TestAcceptanceNamesSkipsDiffBlocks(t *testing.T) {
	text := []byte("## Acceptance\n\n" +
		"```diff\n" +
		"diff --git a/a.go b/a.go\n" +
		"+func TestInDiff() {}\n" +
		"```\n\n" +
		"```patch\n" +
		"+func TestInPatch() {}\n" +
		"```\n\n" +
		"```sh\n" +
		"go test -run TestInCmd\n" +
		"```\n")
	got := AcceptanceNames(text, nil)
	want := []string{"TestInCmd"}
	if !slices.Equal(got, want) {
		t.Errorf("AcceptanceNames = %q, want %q", got, want)
	}
}

// TestNewTestsDiffFence: a diff block ends only on a diff close, so a space
// close inside it and the lines after it declare nothing. A plain block still
// closes on an indented close.
func TestNewTestsDiffFence(t *testing.T) {
	text := []byte("## Required tests\n\n" +
		"```diff\n" +
		" ```\n" +
		"- TestInDiff (new)\n" +
		"## Other\n" +
		"```\n" +
		"- TestAfter (new)\n")
	got := NewTests(text)
	if !got["TestAfter"] {
		t.Errorf("NewTests lacks TestAfter: %v", got)
	}
	for _, notWant := range []string{"TestInDiff"} {
		if got[notWant] {
			t.Errorf("NewTests declares %q inside the diff block: %v", notWant, got)
		}
	}

	plain := []byte("## Required tests\n\n" +
		"```text\n" +
		"- TestInText (new)\n" +
		"  ```\n" +
		"- TestAfterPlain (new)\n")
	gotPlain := NewTests(plain)
	if !gotPlain["TestAfterPlain"] {
		t.Errorf("NewTests lacks TestAfterPlain after an indented close: %v", gotPlain)
	}
	if gotPlain["TestInText"] {
		t.Errorf("NewTests declares TestInText from the text block: %v", gotPlain)
	}
}

// TestAcceptanceNamesDiffFence: a diff block ends only on a diff close, so a
// space close inside it leaves the block open and its lines add no name. An sh
// block still closes on an indented close.
func TestAcceptanceNamesDiffFence(t *testing.T) {
	text := []byte("## Acceptance\n\n" +
		"```diff\n" +
		" ```\n" +
		"+func TestInDiff() {}\n" +
		"## Other\n" +
		"```\n\n" +
		"`go test -run TestAfter`\n\n" +
		"```sh\n" +
		"go test -run TestInSh\n" +
		"  ```\n\n" +
		"`go test -run TestAfterSh`\n")
	got := AcceptanceNames(text, nil)
	want := []string{"TestAfter", "TestInSh", "TestAfterSh"}
	if !slices.Equal(got, want) {
		t.Errorf("AcceptanceNames = %q, want %q", got, want)
	}
}

// TestAcceptanceNamesSkipsRequired: names in the required list are skipped,
// while a launch line in the text is read like any other span.
func TestAcceptanceNamesSkipsRequired(t *testing.T) {
	text := []byte("## Acceptance\n\n" +
		"`go test -run 'TestReq|TestOther'`\n\n" +
		"`anjir2 run \"do it\" --require-tests TestLaunch`\n")
	got := AcceptanceNames(text, []string{"TestReq"})
	want := []string{"TestOther", "TestLaunch"}
	if !slices.Equal(got, want) {
		t.Errorf("AcceptanceNames = %q, want %q", got, want)
	}
}
