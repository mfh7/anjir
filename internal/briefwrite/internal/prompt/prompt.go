// Package prompt builds the one prompt a brief-writing call gives its seat:
// the seat's position, duties, profile and text rule, the user rules, the task
// and its input, the shape of the brief it must write, and the report line. It
// imports the standard library only.
package prompt

import (
	"errors"
	"strings"
)

// Seat is the brief-writer seat the prompt runs as: the three parts of its
// profile text, and the text rule of a seat that writes.
type Seat struct {
	Position string
	Duties   string
	Profile  string
	TextRule string
}

// Task is one brief-writing call. Draft is the full path of the draft the seat
// writes, and Exe is the raw path of the anjir2 binary of the report line,
// which Build quotes. Fix marks a fix round: the seat then reads the brief at
// Brief and fixes it by the decision DecisionID answers or by the fix list at
// FixList. A new brief reads the design note or facts file at Note.
type Task struct {
	ID       string
	Worktree string
	Draft    string
	Exe      string

	Fix  bool
	Note string
	// Brief is the input brief of a fix round.
	Brief string

	// DecisionID and DecisionAnswer name the decision a fix round answers.
	// Build prints the decision and ignores FixList when DecisionID is set.
	DecisionID     string
	DecisionAnswer string
	// FixList is the path of the fix list a fix round works from.
	FixList string
}

// Build returns the prompt of one brief-writing call. It is pure: it reads no
// file, clock or environment, and it trusts its caller for every id and path.
// A seat with no profile or no text rule is refused, so no section of the
// prompt is ever empty.
func Build(seat Seat, task Task, rules string) (string, error) {
	if strings.TrimSpace(seat.Profile) == "" {
		return "", errors.New("brief write: the brief-writer seat has no profile")
	}
	if strings.TrimSpace(seat.TextRule) == "" {
		return "", errors.New("brief write: the brief-writer seat has no text rule")
	}

	var b strings.Builder
	b.WriteString("You are " + seat.Position + " on this team. Your duties: " + seat.Duties + ".\n\n")
	b.WriteString(seat.Profile)
	b.WriteString("\n\n## How you write\n\n")
	b.WriteString(seat.TextRule)
	if strings.TrimSpace(rules) != "" {
		b.WriteString("\n\nUser rules (they win over this prompt where they apply):\n")
		b.WriteString(rules)
	}
	b.WriteString("\n\n## The task\n\nThis is task " + task.ID + ". You may read the worktree at ")
	b.WriteString(task.Worktree + ". Write the brief to " + task.Draft + " and to no other file.")
	b.WriteString("\n\n## The input\n\n")
	if task.Fix {
		b.WriteString("Fix the brief at " + task.Brief + ".")
		if task.DecisionID != "" {
			b.WriteString("\n\nThe fix answers decision " + task.DecisionID + ", whose answer is: ")
			b.WriteString(task.DecisionAnswer)
		} else {
			b.WriteString("\n\nThe fix list is the file at " + task.FixList + ".")
		}
	} else {
		b.WriteString("The brief is new: read the design note or facts file at " + task.Note + ".")
	}
	b.WriteString("\n\n## The brief's shape\n\n")
	b.WriteString("Write the sections and answers `anjir2 brief check` reads:\n\n")
	b.WriteString("- a \"## Brief questions\" section that answers the brief questions 1 to 10, one line each;\n")
	b.WriteString("- a \"## Gap checks\" section that answers 1 to 5: contract, boundaries, reach, ripple and pins;\n")
	b.WriteString("- exactly one `anjir2 run` line, carrying its --scope and --require-tests flags, which ")
	b.WriteString("`anjir2 brief check` reads before the launch;\n")
	b.WriteString("- a \"## Failure modes\" table with the columns case, input, result and test, one row for ")
	b.WriteString("each way the change can fail;\n")
	b.WriteString("- a \"## Size\" section whose first non-blank line is \"Estimate: N changed lines\", ")
	b.WriteString("counting code and tests, which `anjir2 run` refuses a brief without;\n")
	b.WriteString("- a \"## Pins\" section that records the old texts the task changes and the test that holds each one.")
	b.WriteString("\n\n## When done\n\nReport once, with a short summary as the body of this command:\n\n")
	b.WriteString(shellQuote(task.Exe) + " report " + task.ID + " -")
	b.WriteString("\n\ndo not commit; do not push; do not merge\n")
	b.WriteString("write only the draft path; change nothing in the worktree\n")
	return b.String(), nil
}

// shellQuote quotes s as one POSIX shell word, the rule the flow's report
// command uses: inside single quotes every character is literal, and a single
// quote is written by closing the quote, a backslash, a quote, and reopening
// it. This package cannot import the flow, so it holds its own copy.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
