package flow

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// gateTestInbox is a report inbox with multi-byte runes, so byte and rune
// counts differ: 25 runes, the inbox-relative path of its gate logs is 6 runes
// longer than the rest of the absolute path. filepath.Abs gives it a drive
// letter on Windows, where "/données/rapports/inbox-ü" is not absolute; the
// drive's runes are taken from the first folder so the inbox is 25 runes on
// every system.
var gateTestInbox = func() string {
	dir, err := filepath.Abs("/données/rapports/inbox-ü")
	if err != nil {
		panic(err)
	}
	if vol := filepath.VolumeName(dir); vol != "" {
		name := []rune("données")
		extra := utf8.RuneCountInString(vol)
		dir = filepath.Join(vol+string(filepath.Separator), string(name[:len(name)-extra]), "rapports", "inbox-ü")
	}
	return dir
}()

// setGateTestEnv points HOME and CLAUDE_CONFIG_DIR at fresh temp directories,
// so no gate test can reach a real session folder.
func setGateTestEnv(t *testing.T) {
	t.Helper()
	testenv.Home(t, t.TempDir())
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
}

// gateTestSaved returns a gate log path under inbox that is exactly n runes
// long: the task folder T-1, a run of g's, then .log.
func gateTestSaved(t *testing.T, inbox string, n int) string {
	t.Helper()
	head := filepath.Join(inbox, "T-1") + string(filepath.Separator)
	pad := n - utf8.RuneCountInString(head) - len(".log")
	if pad < 1 {
		t.Fatalf("a path of %d runes cannot hold %q", n, head)
	}
	path := head + strings.Repeat("g", pad) + ".log"
	if got := utf8.RuneCountInString(path); got != n {
		t.Fatalf("path has %d runes, want %d", got, n)
	}
	return path
}

// verify names the command that failed and names none when the gate passed:
// the name is what the event line and the stop reason carry.
func TestVerifyNamesOnlyTheCommandThatFailed(t *testing.T) {
	setGateTestEnv(t)
	const mainCmd = "go test ./..."
	boom := errors.New("exit status 1")
	cases := []struct {
		name     string
		testFail bool
		extra    string
		extraErr error
		wantCmd  string
		wantFail bool
	}{
		{name: "pass", wantCmd: ""},
		{name: "main command fails", testFail: true, wantCmd: mainCmd, wantFail: true},
		{name: "extra check fails", extra: "make lint", extraErr: boom, wantCmd: "make lint", wantFail: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := Deps{Git: &fakeGit{}, TestRunner: func(_ context.Context, _, cmd string) (string, error) {
				switch {
				case cmd == mainCmd && tc.testFail:
					return "FAIL", boom
				case tc.extraErr != nil && cmd == tc.extra:
					return "LINT", tc.extraErr
				}
				return "ok", nil
			}}
			g, err := d.verify(context.Background(), t.TempDir(), "main", mainCmd, tc.extra, requiredCheck{}, nil, nil, mergeIdentity{})
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if g.cmd != tc.wantCmd {
				t.Fatalf("gate cmd = %q, want %q", g.cmd, tc.wantCmd)
			}
			if g.failed() != tc.wantFail {
				t.Fatalf("gate failed = %v, want %v", g.failed(), tc.wantFail)
			}
		})
	}
}

// failedCmd names the failing command, and only when the scope alone failed
// does it fall back to the main test command.
func TestFailedCmdNamesTheFailingCommand(t *testing.T) {
	setGateTestEnv(t)
	if got := failedCmd("main", gate{cmd: "extra"}); got != "extra" {
		t.Fatalf("failedCmd with a failing extra check = %q, want extra", got)
	}
	if got := failedCmd("main", gate{}); got != "main" {
		t.Fatalf("failedCmd with no failing command = %q, want main", got)
	}
}

// gatePath keeps a candidate whose length is exactly the room, and drops one
// that is a rune longer.
func TestGatePathKeepsACandidateOfExactlyTheRoom(t *testing.T) {
	setGateTestEnv(t)
	saved := gateTestSaved(t, gateTestInbox, 180)
	if got := gatePath(saved, gateTestInbox, 180); got != saved {
		t.Fatalf("gatePath at room 180 = %q, want the absolute path of 180 runes", got)
	}
	saved = gateTestSaved(t, gateTestInbox, 181)
	want := filepath.Join("inbox", strings.TrimPrefix(saved, gateTestInbox+string(filepath.Separator)))
	if got := gatePath(saved, gateTestInbox, 180); got != want {
		t.Fatalf("gatePath at room 180 for 181 runes = %q, want %q", got, want)
	}
}

// The failing test line fills maxGateLine exactly. The absolute output path is
// 181 runes, one over the 180-rune room, so the line names the inbox-relative
// path: 161 runes, a note of 172 runes, and a budget of 20 for the command and
// the message. The message (13 runes) stays whole and the command is cut to the
// 7 runes left. The four `-` terms of the budget each move the room, and so the
// path choice, the note and the cut, or the line length: an off-by-one in any
// of them changes the line.
func TestGateFailLineFillsTheLimitExactly(t *testing.T) {
	setGateTestEnv(t)
	saved := gateTestSaved(t, gateTestInbox, 181)
	testCmd := "go test ./..."
	testErr := fmt.Errorf("test command %q: exit status 1", testCmd)
	line := gateFailLine(testCmd, testErr, saved, gateTestInbox, nil)
	rel := strings.TrimPrefix(saved, gateTestInbox+string(filepath.Separator))
	want := "fail: go test: exit status 1 (output: " + filepath.Join("inbox", rel) + ")"
	if line != want {
		t.Fatalf("event line = %q, want %q", line, want)
	}
	if n := utf8.RuneCountInString(line); n != maxGateLine {
		t.Fatalf("event line has %d runes, want exactly %d: %q", n, maxGateLine, line)
	}
}

// An absolute output path of exactly the room (180 runes) stays in the line,
// whole: a room cut short by one term would name the inbox-relative path.
func TestGateFailLineKeepsTheAbsolutePathAtTheRoom(t *testing.T) {
	setGateTestEnv(t)
	saved := gateTestSaved(t, gateTestInbox, 180)
	line := gateFailLine("go test ./...", fmt.Errorf("test command %q: exit status 1", "go test ./..."), saved, gateTestInbox, nil)
	if !strings.HasPrefix(line, "fail: ") || !strings.HasSuffix(line, " (output: "+saved+")") {
		t.Fatalf("event line = %q, want the fail prefix and the absolute path %q", line, saved)
	}
	if n := utf8.RuneCountInString(line); n > maxGateLine {
		t.Fatalf("event line has %d runes, want at most %d", n, maxGateLine)
	}
}

// A "not saved" reason that fills the note leaves the budget at zero or below.
// At exactly zero the note stays whole and the line has no command or message.
// Below zero the note is cut to 193 runes and closed with a paren, so the line
// is exactly maxGateLine runes.
func TestGateFailLineNotSavedNoteUsesTheBudgetExactly(t *testing.T) {
	setGateTestEnv(t)
	saved := gateTestSaved(t, gateTestInbox, 181)
	cases := []struct {
		name   string
		reason string
		want   string
	}{
		{
			// The note is 192 runes: the budget is exactly zero.
			name:   "budget exactly zero",
			reason: strings.Repeat("é", 171),
			want:   "fail: " + " (output not saved: " + strings.Repeat("é", 171) + ")",
		},
		{
			// The note is 221 runes: the budget is -29, and the note keeps its
			// first 193 runes (20 of its opening, 173 of the reason) and a paren.
			name:   "budget below zero",
			reason: strings.Repeat("é", 200),
			want:   "fail: " + " (output not saved: " + strings.Repeat("é", 173) + ")",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			line := gateFailLine("go test ./...", errors.New("exit status 1"), saved, gateTestInbox, errors.New(tc.reason))
			if line != tc.want {
				t.Fatalf("event line = %q, want %q", line, tc.want)
			}
			if n := utf8.RuneCountInString(line); n > maxGateLine {
				t.Fatalf("event line has %d runes, want at most %d", n, maxGateLine)
			}
		})
	}
}
