package permprompt

import (
	"os"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// TestMain sets HOME and CLAUDE_CONFIG_DIR to temp directories before any test
// runs, so no test reads or writes the real user's home.
func TestMain(m *testing.M) {
	os.Exit(testenv.Main(m))
}

// simpleScreen is the prompt block of the recorded simple screen, from the
// solid line to the footer.
const simpleScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run all Go tests in the project

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 go test ./...
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go test *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// outsideScreen is the prompt block of the recorded outside screen, from the
// solid line to the footer.
const outsideScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Create empty file outside.txt in scratchpad path

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 touch /nonexistent/permprompt-test/scratchpad/outside.txt
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and always allow access to /nonexistent/permprompt-test/scratchpad from this project
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// pipeScreen is the prompt block of the recorded pipe screen, from the
// solid line to the footer.
const pipeScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run go vet on all packages and show last lines

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 go vet ./... 2>&1 | tail -3
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go vet *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// longScreen is the prompt block of the recorded long screen, from the
// solid line to the footer.
const longScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run selected named Go tests in sub and all packages

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 │ go test -count=1 -timeout 90s -run '^(TestAlphaAlphaAlphaAlpha|TestBetaBetaBetaBetaBeta|TestGammaGammaGammaGamma|TestDeltaDeltaDeltaDelta|TestEpsilonEp
 │ silonEpsilon|TestZetaZetaZetaZeta)$' ./sub/... ./...
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go test *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// newlineScreen is the prompt block of the recorded newline screen, from the
// solid line to the footer.
const newlineScreen = `──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run go vet on the sub package and the root package

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 │ go vet ./sub
 │ go vet .
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and don’t ask again for: go vet *
   3. Yes, and switch to auto mode · auto mode handles these prompts for you
   4. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// multiScreen is the prompt block of the recorded multi screen, from the
// solid line to the footer.
const multiScreen = `───────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Bash command
 Run go vet on sub and current package, then print GOOS

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
 for d in sub .; do go vet $d; done && echo "$(go env GOOS)"
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 A variable in this command can't be checked before it runs

 Do you want to proceed?
 ❯ 1. Yes
   2. Yes, and switch to auto mode · auto mode handles these prompts for you
   3. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// writeScreen is the prompt block of the recorded write screen, from the
// solid line to the footer.
const writeScreen = `──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────
 Create file
 note.txt

╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌
  1 hi
╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌╌

 Do you want to create note.txt?
 ❯ 1. Yes
   2. Yes, and switch to accept edits (auto-approve file edits and common file commands) for this session (shift+tab)
   3. No

 tab to amend · ctrl+x r to report unwanted prompt · esc to cancel
`

// TestReadPrompt checks the recorded screens and the mutations that must be
// refused. Every error case is the simple screen with one change.
func TestReadPrompt(t *testing.T) {
	t.Run("reads recorded screens", func(t *testing.T) {
		tests := []struct {
			name   string
			screen string
			want   Prompt
		}{
			{"simple", simpleScreen, Prompt{Command: "go test ./...", Yes: 1, No: 4, Cursor: 1}},
			{"outside", outsideScreen, Prompt{Command: "touch /nonexistent/permprompt-test/scratchpad/outside.txt", Yes: 1, No: 4, Cursor: 1}},
			{"pipe", pipeScreen, Prompt{Command: "go vet ./... 2>&1 | tail -3", Yes: 1, No: 4, Cursor: 1}},
			{"cursor moved", simpleCursorMoved(t), Prompt{Command: "go test ./...", Yes: 1, No: 4, Cursor: 2}},
			{"multi without warning", multiWithoutWarning(t), Prompt{Command: "for d in sub .; do go vet $d; done && echo \"$(go env GOOS)\"", Yes: 1, No: 3, Cursor: 1}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Read(tt.screen)
				if err != nil {
					t.Fatalf("Read: %v", err)
				}
				if got != tt.want {
					t.Errorf("Read = %+v, want %+v", got, tt.want)
				}
			})
		}
	})

	t.Run("refuses bad screens", func(t *testing.T) {
		dashed := strings.Repeat("╌", 20)
		tests := []struct {
			name   string
			screen string
			want   []string
		}{
			{"long", longScreen, []string{"2 command lines", "go test -count=1", "silonEpsilon"}},
			{"newline", newlineScreen, []string{"2 command lines", "go vet ./sub", "go vet ."}},
			{"multi warning", multiScreen, []string{"A variable in this command can't be checked before it runs"}},
			{"write", writeScreen, []string{"missing the question", "Do you want to proceed?"}},
			{"no cursor", replaceOnce(t, simpleScreen, " ❯ 1. Yes", "   1. Yes"), []string{"0 cursors"}},
			{"two cursors", replaceOnce(t, simpleScreen, "   2. Yes, and don’t ask again for: go test *", " ❯ 2. Yes, and don’t ask again for: go test *"), []string{"2 cursors"}},
			{"no footer", replaceOnce(t, simpleScreen, " tab to amend · ctrl+x r to report unwanted prompt · esc to cancel", " tab to amend · ctrl+x r to report unwanted prompt"), []string{"footer"}},
			{"two No", replaceOnce(t, simpleScreen, "   3. Yes, and switch to auto mode · auto mode handles these prompts for you", "   3. No"), []string{"2 options are \"No\""}},
			{"no No", replaceOnce(t, simpleScreen, "   4. No", "   4. Nope"), []string{"0 options are \"No\""}},
			{"option 1 not Yes", replaceOnce(t, simpleScreen, " ❯ 1. Yes", " ❯ 1. Yep"), []string{"option 1"}},
			{"number gap", dropLineContaining(t, simpleScreen, "2. Yes, and don’t ask again for: go test *"), []string{"gap"}},
			{"missing solid line", dropLineContaining(t, simpleScreen, "─"), []string{"solid header line"}},
			{"third dashed line", replaceOnce(t, simpleScreen, " Run all Go tests in the project\n", " Run all Go tests in the project\n"+dashed+"\n"), []string{"third dashed line"}},
			{"pipe character line", replaceOnce(t, simpleScreen, " go test ./...\n", " │ go test ./...\n"), []string{"│"}},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				got, err := Read(tt.screen)
				if err == nil {
					t.Fatalf("Read = %+v, want an error", got)
				}
				if got.Command != "" {
					t.Errorf("Command = %q on error, want empty", got.Command)
				}
				for _, want := range tt.want {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("error = %q, want it to name %q", err.Error(), want)
					}
				}
			})
		}
	})
}

func simpleCursorMoved(t *testing.T) string {
	t.Helper()
	s := replaceOnce(t, simpleScreen, " ❯ 1. Yes", "   1. Yes")
	return replaceOnce(t, s, "   2. Yes, and don’t ask again for: go test *", " ❯ 2. Yes, and don’t ask again for: go test *")
}

func multiWithoutWarning(t *testing.T) string {
	t.Helper()
	return replaceOnce(t, multiScreen, "\n A variable in this command can't be checked before it runs\n\n", "\n")
}

func replaceOnce(t *testing.T, screen, old, new string) string {
	t.Helper()
	if !strings.Contains(screen, old) {
		t.Fatalf("screen does not hold %q", old)
	}
	return strings.Replace(screen, old, new, 1)
}

func dropLineContaining(t *testing.T, screen, sub string) string {
	t.Helper()
	lines := strings.Split(screen, "\n")
	for i, line := range lines {
		if strings.Contains(line, sub) {
			return strings.Join(append(lines[:i], lines[i+1:]...), "\n")
		}
	}
	t.Fatalf("screen has no line containing %q", sub)
	return ""
}
