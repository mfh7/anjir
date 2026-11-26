package main

import (
	"context"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// fakeDetacher records the start cmdRun asked for instead of starting a
// process, and answers with err.
type fakeDetacher struct {
	argv   []string
	err    error
	starts int
}

func (f *fakeDetacher) DetachRun(_ context.Context, _ string, argv []string, _, _ io.Writer) error {
	f.argv = argv
	f.starts++
	return f.err
}

// withDetach replaces the App a detached run builds, so cmdRun starts nothing.
func withDetach(t *testing.T) *fakeDetacher {
	t.Helper()
	f := &fakeDetacher{}
	saved := runDetach
	runDetach = func(app.Opts) detachRunner { return f }
	t.Cleanup(func() { runDetach = saved })
	return f
}

// hasDetachFlag reports whether argv carries a detach flag of any spelling.
func hasDetachFlag(argv []string) bool {
	for _, arg := range argv {
		if arg == "--detach" || arg == "-detach" ||
			strings.HasPrefix(arg, "--detach=") || strings.HasPrefix(arg, "-detach=") {
			return true
		}
	}
	return false
}

// TestRunDetachChildArgv: the detached child is the parsed command line again.
// Every case runs cmdRun with --detach, checks the child argv the parent built,
// then runs cmdRun on that argv (minus "run") and checks that the run App gets
// the same task, test command and no-board value. A child argv holds no detach
// flag, so the child runs inline.
func TestRunDetachChildArgv(t *testing.T) {
	cases := []struct {
		name        string
		args        []string
		wantArgv    []string
		wantTask    string
		wantTestCmd string
		wantNoBoard bool
	}{
		{
			name:        "flag after the task",
			args:        []string{"work", "--detach", "--no-board"},
			wantArgv:    []string{"run", "--no-board=true", "--", "work"},
			wantTask:    "work",
			wantNoBoard: true,
		},
		{
			name:     "the Sol test command that reads as a flag",
			args:     []string{"work", "--detach", "--test-cmd", "-detach", "--no-board"},
			wantArgv: []string{"run", "--no-board=true", "--test-cmd=-detach", "--", "work"},
			wantTask: "work", wantTestCmd: "-detach", wantNoBoard: true,
		},
		{
			name:     "a positional that is a flag terminator",
			args:     []string{"--detach", "--", "--"},
			wantArgv: []string{"run", "--", "--"},
			wantTask: "--",
		},
		{
			name:     "a positional that reads as a flag",
			args:     []string{"--detach", "--", "-x"},
			wantArgv: []string{"run", "--", "-x"},
			wantTask: "-x",
		},
		{
			name:     "a terminator after the task",
			args:     []string{"work", "--detach", "--"},
			wantArgv: []string{"run", "--", "work"},
			wantTask: "work",
		},
		{
			name:     "a size answer",
			args:     []string{"work", "--detach", "--size-ok", "D-7"},
			wantArgv: []string{"run", "--size-ok=D-7", "--", "work"},
			wantTask: "work",
		},
		{
			name:     "a string flag given twice",
			args:     []string{"work", "--test-cmd", "a", "--test-cmd", "b", "--detach"},
			wantArgv: []string{"run", "--test-cmd=b", "--", "work"},
			wantTask: "work", wantTestCmd: "b",
		},
	}
	for _, spelling := range []string{"--detach", "-detach", "--detach=1", "--detach=t", "--detach=T", "--detach=true", "--detach=TRUE", "--detach=True"} {
		cases = append(cases, struct {
			name        string
			args        []string
			wantArgv    []string
			wantTask    string
			wantTestCmd string
			wantNoBoard bool
		}{
			name:     "detach spelling " + spelling,
			args:     []string{spelling, "work"},
			wantArgv: []string{"run", "--", "work"},
			wantTask: "work",
		})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := initRepo(t)
			t.Chdir(repo)
			det := withDetach(t)
			run := withRunApp(t)
			run.id = ""
			if err := cmdRun(context.Background(), tc.args); err != nil {
				t.Fatalf("cmdRun(%q): %v", tc.args, err)
			}
			if run.req.Prompt != "" {
				t.Fatalf("--detach ran the task inline: %q", run.req.Prompt)
			}
			if !slices.Equal(det.argv, tc.wantArgv) {
				t.Fatalf("child argv = %q, want %q", det.argv, tc.wantArgv)
			}
			if hasDetachFlag(det.argv) {
				t.Errorf("child argv = %q, want no detach flag", det.argv)
			}
			// Reparse the child's command line with the run flags.
			if err := cmdRun(context.Background(), det.argv[1:]); err != nil {
				t.Fatalf("child cmdRun(%q): %v", det.argv[1:], err)
			}
			if run.req.Prompt != tc.wantTask {
				t.Errorf("child task = %q, want %q", run.req.Prompt, tc.wantTask)
			}
			if run.req.TestCmd != tc.wantTestCmd {
				t.Errorf("child --test-cmd = %q, want %q", run.req.TestCmd, tc.wantTestCmd)
			}
			if run.opts.NoBoard != tc.wantNoBoard {
				t.Errorf("child --no-board = %v, want %v", run.opts.NoBoard, tc.wantNoBoard)
			}
			if det.starts != 1 {
				t.Errorf("detach starts = %d, want 1 (the child must not start another)", det.starts)
			}
		})
	}
}

// TestRunDetachChildArgvOneTerminatorBeforeEachPositional: a line with two
// positionals is refused before any start, so the builder is checked directly:
// each positional gets its own --, and the child parse gives them back.
func TestRunDetachChildArgvOneTerminatorBeforeEachPositional(t *testing.T) {
	fs, _ := newRunFlagSet()
	pos, err := parseArgs(fs, []string{"--detach", "--", "work", "--", "-x"})
	if err != nil {
		t.Fatalf("parse parent args: %v", err)
	}
	argv := childArgv("run", fs, pos)
	want := []string{"run", "--", "work", "--", "-x"}
	if !slices.Equal(argv, want) {
		t.Fatalf("child argv = %q, want %q", argv, want)
	}
	child, _ := newRunFlagSet()
	childPos, err := parseArgs(child, argv[1:])
	if err != nil {
		t.Fatalf("parse child args: %v", err)
	}
	if !slices.Equal(childPos, []string{"work", "-x"}) {
		t.Fatalf("child positionals = %q, want the two the parent parsed", childPos)
	}

	// The command itself refuses two positionals, so nothing is started.
	repo := initRepo(t)
	t.Chdir(repo)
	det := withDetach(t)
	err = cmdRun(context.Background(), []string{"--detach", "--", "work", "--", "-x"})
	if err == nil || !strings.Contains(err.Error(), "usage: anjir2 run") {
		t.Fatalf("cmdRun with two positionals = %v, want the usage line", err)
	}
	if det.starts != 0 {
		t.Errorf("detach starts = %d, want none", det.starts)
	}
}

// TestRunDetachRefusesBeforeStart: a bad --scope is refused with the same text
// as without --detach, and no child starts.
func TestRunDetachRefusesBeforeStart(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	det := withDetach(t)
	run := withRunApp(t)
	run.id = ""

	withDetachErr := cmdRun(context.Background(), []string{"work", "--detach", "--scope", "/abs"})
	inlineErr := cmdRun(context.Background(), []string{"work", "--scope", "/abs"})
	if withDetachErr == nil || !strings.Contains(withDetachErr.Error(), "absolute") {
		t.Fatalf("--detach error = %v, want the scope refusal", withDetachErr)
	}
	if inlineErr == nil || inlineErr.Error() != withDetachErr.Error() {
		t.Fatalf("--scope error = %v without --detach, %v with it; want the same", inlineErr, withDetachErr)
	}
	if det.starts != 0 {
		t.Errorf("detach starts = %d, want none", det.starts)
	}
	if run.req.Prompt != "" {
		t.Errorf("the run App got %q, want no inline run", run.req.Prompt)
	}
}

// TestRunDetachChildExitCode: a child that stopped before registering gives
// its exit code, and execute prints nothing more.
func TestRunDetachChildExitCode(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	det := withDetach(t)
	det.err = &app.ChildExitError{Code: 2}

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"run", "work", "--detach"}) })
	if code != 2 {
		t.Errorf("execute = %d, want the child's 2", code)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("execute printed %q and %q, want nothing more", stdout, stderr)
	}
}
