package prompt

import (
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home. The guard of
// internal/testenv asks for one TestMain per test directory.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// wantsErr fails unless err's text is exactly want.
func wantsErr(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil {
		t.Fatalf("no error, want %q", want)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

// testSeat is a filled brief-writer seat.
func testSeat() Seat {
	return Seat{
		Position: "Brief Writer",
		Duties:   "writes a brief or one fix round of a brief",
		Profile:  "You write only the draft path your prompt names.",
		TextRule: "use humanizer on the prose you write",
	}
}

// testTask is a new-mode task.
func testTask() Task {
	return Task{
		ID:       "T-1143",
		Worktree: "/work/tree",
		Draft:    "/scratch/brief.md",
		Exe:      "/opt/anjir2",
		Note:     "/notes/design-note.md",
	}
}

// build returns the prompt of a seat and a task, and fails the test when Build
// refuses them.
func build(t *testing.T, seat Seat, task Task, rules string) string {
	t.Helper()
	p, err := Build(seat, task, rules)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return p
}

// hasLine reports whether s holds line as a whole line of its own.
func hasLine(s, line string) bool {
	return strings.Contains(s, "\n"+line+"\n")
}

func TestPromptNewMode(t *testing.T) {
	s, task := testSeat(), testTask()
	p := build(t, s, task, "")
	for _, want := range []string{
		s.Position, s.Duties, s.Profile, s.TextRule,
		task.ID, task.Worktree, task.Draft, task.Note,
		"'/opt/anjir2' report T-1143 -",
		"do not commit; do not push; do not merge",
		"write only the draft path; change nothing in the worktree",
		"## Goal", "## Behaviour and boundaries", "## Scope", "## Required tests", "## Acceptance",
		"anjir2 run", "--scope", "--require-tests", "## Pins",
		"## Failure modes", "case, input, result and test", "## Size", "Estimate: N changed lines",
	} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "User rules") {
		t.Errorf("prompt with empty rules carries the user rules heading:\n%s", p)
	}
}

func TestPromptFixModeDecision(t *testing.T) {
	s, task := testSeat(), testTask()
	task.Fix = true
	task.Note = ""
	task.Brief = "/briefs/brief.md"
	task.DecisionID = "D-2444"
	task.DecisionAnswer = "package pick A"
	rules := "U-16 english-between-seats (locked)"
	p := build(t, s, task, rules)
	for _, want := range []string{task.Brief, task.DecisionID, task.DecisionAnswer, rules} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestPromptFixModeFixList(t *testing.T) {
	s, task := testSeat(), testTask()
	task.Fix = true
	task.Note = ""
	task.Brief = "/briefs/brief.md"
	task.FixList = "/notes/fix-list.md"
	p := build(t, s, task, "")
	for _, want := range []string{task.Brief, task.FixList} {
		if !strings.Contains(p, want) {
			t.Errorf("prompt lacks %q:\n%s", want, p)
		}
	}
}

func TestPromptOrder(t *testing.T) {
	s, task := testSeat(), testTask()
	rules := "U-16 english-between-seats (locked)"
	p := build(t, s, task, rules)
	parts := []string{
		s.Profile, s.TextRule, rules, task.ID, task.Note,
		"## Goal", "'/opt/anjir2' report T-1143 -",
		"do not commit", "write only the draft path",
	}
	at := 0
	for _, part := range parts {
		i := strings.Index(p[at:], part)
		if i < 0 {
			t.Fatalf("%q is not in the prompt after offset %d:\n%s", part, at, p)
		}
		at += i + len(part)
	}
}

func TestPromptNoOldSections(t *testing.T) {
	p := build(t, testSeat(), testTask(), "")
	for _, notWant := range []string{"## Brief questions", "## Gap checks"} {
		if strings.Contains(p, notWant) {
			t.Errorf("prompt holds old heading %q:\n%s", notWant, p)
		}
	}
}

func TestPromptRefusesMissingSeatText(t *testing.T) {
	s := testSeat()
	s.Profile = " "
	_, err := Build(s, testTask(), "")
	wantsErr(t, err, "brief write: the brief-writer seat has no profile")

	s = testSeat()
	s.TextRule = ""
	_, err = Build(s, testTask(), "")
	wantsErr(t, err, "brief write: the brief-writer seat has no text rule")
}

func TestPromptQuotesExe(t *testing.T) {
	for _, tc := range []struct{ exe, line string }{
		{"/opt/my dir/anjir2", "'/opt/my dir/anjir2' report T-1143 -"},
		{"/opt/it's/anjir2", `'/opt/it'\''s/anjir2' report T-1143 -`},
	} {
		task := testTask()
		task.Exe = tc.exe
		p := build(t, testSeat(), task, "")
		if !hasLine(p, tc.line) {
			t.Errorf("prompt lacks the line %q:\n%s", tc.line, p)
		}
	}
}
