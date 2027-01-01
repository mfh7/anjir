package flow

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFailedTestsNamesGoFailures(t *testing.T) {
	for _, tt := range []struct {
		name, out, want string
	}{
		{
			"tests",
			"=== RUN   TestA\n    --- FAIL: TestA/sub (0.00s)\n--- FAIL: TestA (0.01s)\n--- FAIL: TestB (9.67s)\nFAIL\nFAIL\tgithub.com/x/flow\t126.020s\n--- FAIL: TestA (0.01s)\n",
			"TestA, TestB",
		},
		{
			"packages only",
			"panic: boom\nFAIL\tgithub.com/x/app\t401.846s\nFAIL\tgithub.com/x/rules\t0.1s\nFAIL\n",
			"github.com/x/app, github.com/x/rules",
		},
		{"other runner", "1 failing\n  AssertionError: expected 1\n", ""},
		{"empty", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := strings.Join(failedTests(tt.out), ", "); got != tt.want {
				t.Errorf("failedTests = %q, want %q", got, tt.want)
			}
		})
	}
	five := failedPart([]string{"T1", "T2", "T3", "T4", "T5"}, maxFailedNames)
	if five != "; failed: T1, T2, T3, +2 more" {
		t.Errorf("failedPart of five = %q", five)
	}
}

// TestLandFailLineKeepsTestsAndPath pins the overflow order: the command goes
// first, then the names beyond the first, then the first name; the saved path
// and a save-error note are never cut, even when the line runs over.
func TestLandFailLineKeepsTestsAndPath(t *testing.T) {
	inbox := filepath.FromSlash("/r/.anjir2/inbox")
	saved := filepath.Join(inbox, "T-9", "gate-1.log")
	inboxPath := filepath.Join("inbox", "T-9", "gate-1.log")
	out := "--- FAIL: TestSlow (10.97s)\nFAIL\n"
	lead := "land: tests fail on the merge with main abc1234"

	if got, want := landFailLine("main", "abc1234", "go test ./...", out, saved, inbox, nil),
		lead+": go test ./...; failed: TestSlow; output: "+saved; got != want {
		t.Errorf("short line = %q, want %q", got, want)
	}

	// A long command takes the inbox path, then is cut; the names stay whole.
	got := landFailLine("main", "abc1234", strings.Repeat("c", 300), out, saved, inbox, nil)
	if runeLen(got) != maxGateLine || !strings.HasSuffix(got, "cc; failed: TestSlow; output: "+inboxPath) {
		t.Errorf("long command line = %q (%d runes)", got, runeLen(got))
	}

	// A long absolute path gives way to the inbox path before the command is cut.
	deep := filepath.FromSlash("/" + strings.Repeat("d", 120) + "/inbox")
	got = landFailLine("main", "abc1234", "go test ./...", out, filepath.Join(deep, "T-9", "gate-1.log"), deep, nil)
	if got != lead+": go test ./...; failed: TestSlow; output: "+inboxPath {
		t.Errorf("deep path line = %q", got)
	}

	// Long names: the command goes, then the names beyond the first.
	long := func(c string) string { return "Test" + strings.Repeat(c, 40) }
	three := "--- FAIL: " + long("a") + " (1s)\n--- FAIL: " + long("b") + " (1s)\n--- FAIL: " + long("c") + " (1s)\n"
	got = landFailLine("main", "abc1234", "go test ./...", three, saved, inbox, nil)
	if got != lead+"; failed: "+long("a")+", +2 more; output: "+inboxPath {
		t.Errorf("long names line = %q", got)
	}

	// A name too long for any line is dropped; the path stays whole.
	huge := "--- FAIL: Test" + strings.Repeat("h", 200) + " (1s)\n"
	got = landFailLine("main", "abc1234", "go test ./...", huge, saved, inbox, nil)
	if got != lead+"; output: "+inboxPath {
		t.Errorf("huge name line = %q", got)
	}

	// A file name longer than the line is kept whole and the line runs over.
	name := "gate-" + strings.Repeat("9", 200) + ".log"
	got = landFailLine("main", "abc1234", "go test ./...", out, filepath.Join(inbox, "T-9", name), "/elsewhere", nil)
	if !strings.HasSuffix(got, "; output: "+name) {
		t.Errorf("long file name line = %q, want the file name whole", got)
	}

	// A save error is named whole, even past the line's bound.
	reason := strings.Repeat("e", 250)
	got = landFailLine("main", "abc1234", "make test", "error: 1 failing\n", "", inbox, errors.New(reason))
	if got != lead+"; output not saved: "+reason {
		t.Errorf("save error line = %q", got)
	}
}

// redMergeLine runs a one-shot task whose merge test fails with out and returns
// the land line and the saved log it names, resolved against the report dir.
func redMergeLine(t *testing.T, e env, out string) (string, string) {
	t.Helper()
	movedBase(&e)
	e.deps.TestRunner = func(_ context.Context, dir, _ string) (string, error) {
		if strings.HasSuffix(dir, ".land") {
			return out, errors.New("exit status 1")
		}
		return "ok", nil
	}
	id, err := runOneShot(t, e)
	if err == nil || !strings.Contains(err.Error(), "tests fail on the merge with main at sha-1") {
		t.Fatalf("Run error = %v, want the red merge stop", err)
	}
	var line string
	for _, l := range eventLines(t, e.led, id, "test") {
		if strings.HasPrefix(l, "land: tests fail on the merge") {
			line = l
		}
	}
	_, path, ok := strings.Cut(line, "; output: ")
	if !ok {
		t.Fatalf("land line = %q, want an output path", line)
	}
	if rest, ok := strings.CutPrefix(path, "inbox"+string(filepath.Separator)); ok {
		path = filepath.Join(e.reportDir, rest)
	}
	return line, path
}

// TestLandRedMergeNamesFailingTest: the land line names the failing Go test
// and the saved log, and that log holds the runner's whole output.
func TestLandRedMergeNamesFailingTest(t *testing.T) {
	out := "--- FAIL: TestSpecPhaseStallGuard (14.16s)\nFAIL\nFAIL\tgithub.com/x/flow\t100.9s\n"
	line, path := redMergeLine(t, newEnv(t), out)
	if !strings.Contains(line, ": true; failed: TestSpecPhaseStallGuard; output: ") || runeLen(line) > maxGateLine {
		t.Fatalf("land line = %q, want the command, the failing test and the saved log within %d runes", line, maxGateLine)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != out {
		t.Fatalf("saved log %s = %q, %v; want the runner output %q", path, data, err, out)
	}
}

// TestLandRedMergeLongReportDirKeepsPath: under a report dir long enough that the
// absolute log path cannot fit, the line names the inbox path whole and keeps
// the command.
func TestLandRedMergeLongReportDirKeepsPath(t *testing.T) {
	e := newEnv(t)
	e.reportDir = filepath.Join(e.reportDir, strings.Repeat("p", 180))
	if err := os.MkdirAll(e.reportDir, 0o755); err != nil {
		t.Fatal(err)
	}
	e.deps.ReportDir = e.reportDir
	out := "--- FAIL: TestX (1s)\n"
	line, path := redMergeLine(t, e, out)
	if !strings.Contains(line, ": true; failed: TestX; output: inbox"+string(filepath.Separator)) || runeLen(line) > maxGateLine {
		t.Fatalf("land line = %q, want the command and the inbox path within %d runes", line, maxGateLine)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != out {
		t.Fatalf("saved log %s = %q, %v; want %q", path, data, err, out)
	}
}
