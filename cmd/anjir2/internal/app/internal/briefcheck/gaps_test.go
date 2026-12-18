package briefcheck

import (
	"slices"
	"strings"
	"testing"
)

// contractSections is a brief body with the five contract sections, each with
// one line of text. It holds five prose lines.
const contractSections = `## Goal

Deliver the thing.

## Behaviour and boundaries

The rule holds.

## Scope

a.go.

## Required tests

One test.

## Acceptance

The command passes.
`

// TestCheckContract: the five contract headings are whole lines outside fenced
// blocks, each with a non-blank line before the next `## ` heading, in any
// order. A heading inside a fence is no heading, and a repeated heading uses
// its first occurrence.
func TestCheckContract(t *testing.T) {
	crlf := strings.ReplaceAll(contractSections, "\n", "\r\n")
	fencedScope := strings.Replace(contractSections,
		"## Scope\n\na.go.\n", "```\n## Scope\n\na.go.\n```\n", 1)
	repeatedGoal := strings.Replace(contractSections,
		"## Goal\n\nDeliver the thing.\n", "## Goal\n\n## Goal\n\nDeliver the thing.\n", 1)
	for _, tc := range []struct {
		name, text string
		want       []Line
	}{
		{"all five", contractSections, []Line{{Tag: tagOK, Text: "contract: 5 sections"}}},
		{"one missing", strings.Replace(contractSections, "## Acceptance\n\nThe command passes.\n", "", 1),
			[]Line{{Tag: tagFail, Text: `contract: no "## Acceptance" section`}}},
		{"one empty", strings.Replace(contractSections, "## Scope\n\na.go.\n", "## Scope\n\n", 1),
			[]Line{{Tag: tagFail, Text: `contract: "## Scope" section is empty`}}},
		{"CRLF", crlf, []Line{{Tag: tagOK, Text: "contract: 5 sections"}}},
		{"indented heading", strings.Replace(contractSections, "## Scope", "  ## Scope", 1),
			[]Line{{Tag: tagFail, Text: `contract: no "## Scope" section`}}},
		{"decorated heading", strings.Replace(contractSections, "## Goal", "## Goal:", 1),
			[]Line{{Tag: tagFail, Text: `contract: no "## Goal" section`}}},
		{"fenced heading", fencedScope,
			[]Line{{Tag: tagFail, Text: `contract: no "## Scope" section`}}},
		{"repeated heading uses first", repeatedGoal,
			[]Line{{Tag: tagFail, Text: `contract: "## Goal" section is empty`}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkContract(splitLines([]byte(tc.text))); !slices.Equal(got, tc.want) {
				t.Errorf("checkContract = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCheckProse: prose is every line outside fenced blocks that is not blank
// and does not start with `#`. Over 40 lines it is one warning, never a
// finding.
func TestCheckProse(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []Line
	}{
		{"40 lines ok", strings.Repeat("line\n", 40),
			[]Line{{Tag: tagOK, Text: "prose: 40 lines"}}},
		{"41 lines warn", strings.Repeat("line\n", 41),
			[]Line{{Tag: tagWarn, Text: "prose: 41 lines outside code blocks, over the 40-line target"}}},
		{"fenced lines not counted", "one\ntwo\n```\n" + strings.Repeat("inside\n", 50) + "```\nthree\n",
			[]Line{{Tag: tagOK, Text: "prose: 3 lines"}}},
		{"heading lines not counted", "one\ntwo\n## Heading\n" + strings.Repeat("# another\n", 45),
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
		{"CRLF", strings.Repeat("line\r\n", 40),
			[]Line{{Tag: tagOK, Text: "prose: 40 lines"}}},
		{"inline triple backticks are prose", "one\na ```b``` line\n",
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
		{"indented fence skipped", "  ```\n" + strings.Repeat("inside\n", 50) + "  ```\none\ntwo\n",
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
		{"unclosed fence skipped to EOF", "one\ntwo\n```go\n" + strings.Repeat("inside\n", 50),
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkProse(splitLines([]byte(tc.text))); !slices.Equal(got, tc.want) {
				t.Errorf("checkProse = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCheckContractDiffFence: a diff or patch block closes only on a diff
// close, so a diff context line holding three backticks and a `## Scope`
// heading stay inside the block and the five contract sections still hold.
func TestCheckContractDiffFence(t *testing.T) {
	for _, opener := range []string{"```diff", "```patch"} {
		t.Run(opener, func(t *testing.T) {
			text := strings.Replace(contractSections,
				"## Goal\n\nDeliver the thing.\n",
				"## Goal\n\nDeliver the thing.\n\n"+opener+"\n ```\n## Scope\nx\n```\n", 1)
			got := checkContract(splitLines([]byte(text)))
			want := []Line{{Tag: tagOK, Text: "contract: 5 sections"}}
			if !slices.Equal(got, want) {
				t.Errorf("checkContract = %v, want %v", got, want)
			}
		})
	}
}

// TestCountProseDiffFence: a diff block keeps its lines out of the prose count
// until a diff close, while a block opened with an empty info string still
// closes on a space close.
func TestCountProseDiffFence(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		want       []Line
	}{
		{"diff block with space close", "one\n```diff\n ```\n" + strings.Repeat("+inside\n", 50) + "```\ntwo\n",
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
		{"plain block with space close", "one\n```\ninside\n ```\ntwo\n",
			[]Line{{Tag: tagOK, Text: "prose: 2 lines"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkProse(splitLines([]byte(tc.text))); !slices.Equal(got, tc.want) {
				t.Errorf("checkProse = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestCheckOrdersContractFirst: Check reports the contract line first and the
// prose line second, before the launch line.
func TestCheckOrdersContractFirst(t *testing.T) {
	rep, _, _ := Check([]byte(contractSections), nil)
	if len(rep.Lines) < 3 ||
		rep.Lines[0].Text != "contract: 5 sections" ||
		rep.Lines[1].Text != "prose: 5 lines" ||
		rep.Lines[2].Text != "launch: no anjir2 run line" {
		t.Fatalf("first lines = %v, want contract then prose then launch", rep.Lines)
	}
}
