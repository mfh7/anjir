package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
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
			name:     "a rounds answer",
			args:     []string{"work", "--detach", "--rounds-ok", "D-7"},
			wantArgv: []string{"run", "--rounds-ok=D-7", "--", "work"},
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
// TestRunMergeFlagRefusals: a supplied --merge is refused before any app run,
// detach or task row for each bad input, tier and brief-only, with a line that
// names the input or cause. A line without --merge still reaches the old
// request with an empty MergeSHA.
func TestRunMergeFlagRefusals(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)
	run := withRunApp(t)
	det := withDetach(t)

	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"empty value", []string{"work", "--merge="}, []string{"--merge", "revision"}},
		{"blank value", []string{"work", "--merge", "  "}, []string{"--merge", "revision"}},
		{"bare flag", []string{"work", "--merge"}, []string{"flag needs an argument"}},
		{"option shaped -x", []string{"work", "--merge", "-x"}, []string{"-x", "option"}},
		{"option shaped --all", []string{"work", "--merge", "--all"}, []string{"--all", "option"}},
		{"unknown rev", []string{"work", "--merge", "nosuch"}, []string{"nosuch", "names no commit"}},
		{"tree rev", []string{"work", "--merge", "HEAD^{tree}"}, []string{"HEAD^{tree}", "names no commit"}},
		{"reviewed tier", []string{"work", "--merge", "main", "--tier", "reviewed"}, []string{"--merge", "one-shot", "reviewed"}},
		{"spec tier", []string{"work", "--merge", "main", "--tier", "spec"}, []string{"--merge", "one-shot", "spec"}},
		{"facts reviewed", []string{"work", "--merge", "main", "--facts", "review"}, []string{"--merge", "one-shot", "reviewed"}},
		{"facts spec", []string{"work", "--merge", "main", "--facts", "multi-session"}, []string{"--merge", "one-shot", "spec"}},
		{"brief only", []string{"work", "--merge", "main", "--brief-only"}, []string{"--merge", "--brief-only"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := cmdRun(context.Background(), tc.args)
			if err == nil {
				t.Fatalf("cmdRun(%q) = nil, want a refusal", tc.args)
			}
			for _, want := range tc.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
			if run.req.Prompt != "" {
				t.Errorf("the run App got %q, want no run", run.req.Prompt)
			}
			if det.starts != 0 {
				t.Errorf("detach starts = %d, want none", det.starts)
			}
		})
	}
	// The refusals are distinct lines, not one catch-all text.
	tiers := map[string]bool{
		mustErrText(t, []string{"work", "--merge", "main", "--tier", "reviewed"}): true,
		mustErrText(t, []string{"work", "--merge", "main", "--tier", "spec"}):     true,
		mustErrText(t, []string{"work", "--merge", "main", "--brief-only"}):       true,
	}
	if len(tiers) != 3 {
		t.Errorf("tier and brief-only refusals = %v, want three distinct lines", tiers)
	}

	if err := cmdRun(context.Background(), []string{"work"}); err != nil {
		t.Fatalf("cmdRun(work): %v", err)
	}
	if run.req.Prompt != "work" || run.req.MergeSHA != "" {
		t.Fatalf("no-merge request = prompt %q, merge %q; want work and an empty merge", run.req.Prompt, run.req.MergeSHA)
	}
}

// mustErrText returns the error cmdRun gives for words, failing when it gives
// none.
func mustErrText(t *testing.T, words []string) string {
	t.Helper()
	err := cmdRun(context.Background(), words)
	if err == nil {
		t.Fatalf("cmdRun(%q) = nil, want an error", words)
	}
	return err.Error()
}

// TestRunMergeRefusesBlob: a file literally named f^{commit} makes HEAD:f read
// as that path, so the first read gives a blob id and the second refuses it.
// The refusal names the revision, inline and detached, and starts nothing.
func TestRunMergeRefusesBlob(t *testing.T) {
	for _, detached := range []bool{false, true} {
		name := "inline"
		if detached {
			name = "detached"
		}
		t.Run(name, func(t *testing.T) {
			repo := initRepo(t)
			writeProject(t, repo, "true", t.TempDir())
			if err := os.WriteFile(filepath.Join(repo, "f^{commit}"), []byte("x\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			git(t, repo, "add", "-A")
			git(t, repo, "commit", "-m", "blob")
			t.Chdir(repo)
			run := withRunApp(t)
			det := withDetach(t)
			args := []string{"work", "--merge", "HEAD:f"}
			if detached {
				args = append(args, "--detach")
			}
			err := cmdRun(context.Background(), args)
			if err == nil {
				t.Fatalf("cmdRun(%q) = nil, want the no-commit refusal", args)
			}
			for _, want := range []string{"HEAD:f", "names no commit"} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q lacks %q", err, want)
				}
			}
			if run.req.Prompt != "" {
				t.Errorf("the run App got %q, want no run", run.req.Prompt)
			}
			if det.starts != 0 {
				t.Errorf("detach starts = %d, want none", det.starts)
			}
			if _, statErr := os.Stat(filepath.Join(repo, ".anjir2", "ledger.db")); !os.IsNotExist(statErr) {
				t.Errorf("a refused blob created a ledger: %v", statErr)
			}
		})
	}
}

// TestRunMergeDetachSHA: the detached child gets the resolved full sha, never
// the symbolic revision, and re-resolves it to the same MergeSHA without a
// second detach.
func TestRunMergeDetachSHA(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	sha := gitSHA(t, repo)
	t.Chdir(repo)
	det := withDetach(t)
	withRunApp(t)

	if err := cmdRun(context.Background(), []string{"work", "--detach", "--merge", "main"}); err != nil {
		t.Fatalf("cmdRun: %v", err)
	}
	if det.starts != 1 {
		t.Fatalf("detach starts = %d, want 1", det.starts)
	}
	var got []string
	for _, arg := range det.argv {
		if strings.HasPrefix(arg, "--merge=") {
			got = append(got, arg)
		}
	}
	if !slices.Equal(got, []string{"--merge=" + sha}) {
		t.Fatalf("child merge flags = %q, want --merge=%s", got, sha)
	}
	for _, arg := range det.argv {
		if arg == "main" {
			t.Errorf("child argv %q carries the symbolic revision", det.argv)
		}
	}
	if hasDetachFlag(det.argv) {
		t.Errorf("child argv %q carries a detach flag", det.argv)
	}

	child := withRunApp(t)
	if err := cmdRun(context.Background(), det.argv[1:]); err != nil {
		t.Fatalf("child cmdRun(%q): %v", det.argv[1:], err)
	}
	if child.req.MergeSHA != sha {
		t.Fatalf("child MergeSHA = %q, want %q", child.req.MergeSHA, sha)
	}
	if det.starts != 1 {
		t.Errorf("detach starts = %d after the child, want 1", det.starts)
	}
}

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

// TestRunDetachHoldFlagForwarded: a detached run forwards --hold=true and reparses with Hold.
func TestRunDetachHoldFlagForwarded(t *testing.T) {
	repo := initRepo(t)
	writeProject(t, repo, "true", t.TempDir())
	t.Chdir(repo)
	det := withDetach(t)
	run := withRunApp(t)
	if err := cmdRun(context.Background(), []string{"work", "--hold", "--detach"}); err != nil {
		t.Fatalf("cmdRun --detach: %v", err)
	}
	if !slices.Contains(det.argv, "--hold=true") || hasDetachFlag(det.argv) {
		t.Fatalf("child argv = %q, want --hold=true and no detach flag", det.argv)
	}
	if err := cmdRun(context.Background(), det.argv[1:]); err != nil || !run.req.Hold {
		t.Fatalf("child cmdRun(%q): err %v, Hold %v; want Hold true", det.argv[1:], err, run.req.Hold)
	}
}
