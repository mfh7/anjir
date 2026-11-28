package main

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
)

// fakeEventApp records the repository and stdin it was given and returns err.
// For session-start it writes out to stdout and returns sessionErr; for
// pre-tool-use it writes preOut to stdout and returns preErr; for user-prompt
// it writes upOut to stdout and returns upErr.
type fakeEventApp struct {
	repo       string
	stdin      io.Reader
	err        error
	calls      int
	out        string
	sessionErr error
	sessions   int
	preOut     string
	preErr     error
	preTool    int
	upOut      string
	upErr      error
	userPrompt int
}

func (f *fakeEventApp) ForwardManagerTurn(_ context.Context, repo string, stdin io.Reader) error {
	f.calls++
	f.repo = repo
	f.stdin = stdin
	return f.err
}

func (f *fakeEventApp) SessionStartContext(_ context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	f.sessions++
	f.repo = repo
	f.stdin = stdin
	io.WriteString(stdout, f.out)
	return f.sessionErr
}

func (f *fakeEventApp) PreToolUseDecision(_ context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	f.preTool++
	f.repo = repo
	f.stdin = stdin
	io.WriteString(stdout, f.preOut)
	return f.preErr
}

func (f *fakeEventApp) UserPromptContext(_ context.Context, repo string, stdin io.Reader, stdout io.Writer) error {
	f.userPrompt++
	f.repo = repo
	f.stdin = stdin
	io.WriteString(stdout, f.upOut)
	return f.upErr
}

// useFakeEventApp puts f in place of the real App for the duration of the test.
func useFakeEventApp(t *testing.T, f *fakeEventApp) {
	t.Helper()
	saved := eventAppFor
	eventAppFor = func() eventApp { return f }
	t.Cleanup(func() { eventAppFor = saved })
}

// TestEventCommandIsRegistered: event is in the command table, registered from
// event_cmd.go.
func TestEventCommandIsRegistered(t *testing.T) {
	if commands["event"] == nil {
		t.Fatal(`commands["event"] is not registered`)
	}
}

// TestEventUnknownSubcommand: only manager-turn is a subcommand; anything else
// is a normal usage error with exit code 1.
func TestEventUnknownSubcommand(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{"event"},
		{"event", "nope"},
		{"event", "manager-turn", "extra"},
		{"event", "session-start", "extra"},
		{"event", "session-start", "--json"},
	} {
		var code int
		_, stderr := capture(t, func() { code = execute(args) })
		if code != 1 {
			t.Errorf("%v: exit code = %d, want 1", args, code)
		}
		if !strings.Contains(stderr, usageEvent) {
			t.Errorf("%v: stderr = %q, want the usage line", args, stderr)
		}
	}
}

// TestEventManagerTurnNoRepository: outside a repository the hook does nothing
// and exits 0, without calling the App.
func TestEventManagerTurnNoRepository(t *testing.T) {
	t.Chdir(t.TempDir())
	fake := &fakeEventApp{}
	useFakeEventApp(t, fake)

	var code int
	capture(t, func() { code = execute([]string{"event", "manager-turn"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if fake.calls != 0 {
		t.Errorf("App called %d times, want none", fake.calls)
	}
}

// TestEventManagerTurnAppErrorExitsZero: a send error is printed to stderr and
// the command still exits 0, because a Stop hook with exit code 2 blocks the
// stop.
func TestEventManagerTurnAppErrorExitsZero(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	fake := &fakeEventApp{err: errors.New("herdr: pane gone")}
	useFakeEventApp(t, fake)

	var code int
	_, stderr := capture(t, func() { code = execute([]string{"event", "manager-turn"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if !strings.Contains(stderr, "pane gone") {
		t.Errorf("stderr = %q, want the send error", stderr)
	}
	if fake.calls != 1 {
		t.Errorf("App called %d times, want 1", fake.calls)
	}
	if fake.repo == "" {
		t.Error("App got an empty repository")
	}
}

// TestEventSessionStartIsUsage: the usage line names both subcommands, so a bad
// command line says what is accepted.
func TestEventSessionStartIsUsage(t *testing.T) {
	if !strings.Contains(usageEvent, "manager-turn|session-start") {
		t.Errorf("usage = %q, want both subcommands", usageEvent)
	}
}

// TestEventSessionStartPrintsWhatTheAppWrites: the output of the App goes to
// stdout unchanged, nothing goes to stderr, the exit code is 0 and the App is
// called once with the repository.
func TestEventSessionStartPrintsWhatTheAppWrites(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	fake := &fakeEventApp{out: "anjir2 context refresh for the manager seat (clear)\n"}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "session-start"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != fake.out {
		t.Errorf("stdout = %q, want %q", stdout, fake.out)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want none", stderr)
	}
	if fake.sessions != 1 {
		t.Errorf("App called %d times, want 1", fake.sessions)
	}
	if fake.repo == "" {
		t.Error("App got an empty repository")
	}
}

// TestEventSessionStartAppErrorExitsZero: an error of the App goes to stderr as
// "anjir2: event session-start: <error>", and the command still returns nil
// (exit code 0), so a SessionStart hook never disturbs the session.
func TestEventSessionStartAppErrorExitsZero(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(repo)
	fake := &fakeEventApp{sessionErr: errors.New("ledger is a directory")}
	useFakeEventApp(t, fake)

	var code int
	_, stderr := capture(t, func() { code = execute([]string{"event", "session-start"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "anjir2: event session-start: ledger is a directory"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
}

// TestEventSessionStartNoRepositoryPrintsNothing: outside a repository the hook
// prints nothing, exits 0 and does not call the App.
func TestEventSessionStartNoRepositoryPrintsNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	fake := &fakeEventApp{out: "must not print"}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "session-start"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != "" || stderr != "" {
		t.Errorf("stdout = %q stderr = %q, want both empty", stdout, stderr)
	}
	if fake.sessions != 0 {
		t.Errorf("App called %d times, want none", fake.sessions)
	}
}

// TestEventPreToolUsePrintsWhatTheAppWrites: the decision the App writes goes to
// stdout unchanged, nothing goes to stderr, the exit code is 0 and the App is
// called once with the repository.
func TestEventPreToolUsePrintsWhatTheAppWrites(t *testing.T) {
	repo := initRepo(t)
	t.Setenv("HERDR_PANE_ID", "w1:pSEAT") // initRepo empties it; a seat runs in a pane
	t.Chdir(repo)
	fake := &fakeEventApp{preOut: "{\"hookSpecificOutput\":{\"permissionDecision\":\"deny\"}}\n"}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "pre-tool-use"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != fake.preOut {
		t.Errorf("stdout = %q, want %q", stdout, fake.preOut)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want none", stderr)
	}
	if fake.preTool != 1 {
		t.Errorf("App called %d times, want 1", fake.preTool)
	}
	if fake.repo == "" {
		t.Error("App got an empty repository")
	}
}

// TestEventPreToolUseAppErrorExitsZero: an error of the App goes to stderr as
// "anjir2: event pre-tool-use: <error>", nothing goes to stdout, and the command
// still returns nil (exit code 0), so a PreToolUse hook never blocks a call by
// its own failure.
func TestEventPreToolUseAppErrorExitsZero(t *testing.T) {
	repo := initRepo(t)
	t.Setenv("HERDR_PANE_ID", "w1:pSEAT") // initRepo empties it; a seat runs in a pane
	t.Chdir(repo)
	fake := &fakeEventApp{preErr: errors.New("ledger is a directory")}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "pre-tool-use"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "anjir2: event pre-tool-use: ledger is a directory"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want none", stdout)
	}
}

// TestEventUserPromptPrintsWhatTheAppWrites: the line the App writes goes to
// stdout unchanged, nothing goes to stderr, the exit code is 0 and the App is
// called once with the repository.
func TestEventUserPromptPrintsWhatTheAppWrites(t *testing.T) {
	repo := initRepo(t)
	t.Setenv("HERDR_PANE_ID", "w1:pSEAT") // initRepo empties it; a seat runs in a pane
	t.Chdir(repo)
	fake := &fakeEventApp{upOut: "Write in English ([language] seats); quote the user's words verbatim.\n"}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "user-prompt"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	if stdout != fake.upOut {
		t.Errorf("stdout = %q, want %q", stdout, fake.upOut)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want none", stderr)
	}
	if fake.userPrompt != 1 {
		t.Errorf("App called %d times, want 1", fake.userPrompt)
	}
	if fake.repo == "" {
		t.Error("App got an empty repository")
	}
}

// TestEventUserPromptAppErrorExitsZero: an error of the App goes to stderr as
// "anjir2: event user-prompt: <error>", nothing goes to stdout, and the command
// still returns nil (exit code 0), so a UserPromptSubmit hook never blocks a
// prompt.
func TestEventUserPromptAppErrorExitsZero(t *testing.T) {
	repo := initRepo(t)
	t.Setenv("HERDR_PANE_ID", "w1:pSEAT") // initRepo empties it; a seat runs in a pane
	t.Chdir(repo)
	fake := &fakeEventApp{upErr: errors.New("ledger is a directory")}
	useFakeEventApp(t, fake)

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"event", "user-prompt"}) })
	if code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	want := "anjir2: event user-prompt: ledger is a directory"
	if !strings.Contains(stderr, want) {
		t.Errorf("stderr = %q, want it to contain %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want none", stdout)
	}
}
