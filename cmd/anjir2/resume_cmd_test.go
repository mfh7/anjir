package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

// withResumeApp replaces the App cmdResume builds for the rest of the test, so
// the command can be driven in process without a herdr.
func withResumeApp(t *testing.T, build func(app.Opts) appResumer) {
	t.Helper()
	saved := resumeApp
	resumeApp = build
	t.Cleanup(func() { resumeApp = saved })
}

// fakeResume is an appResumer a test decides the answer of; it records the
// task id the command passed and the options it was built with.
type fakeResume struct {
	gotID string
	opts  app.Opts
	err   error
}

func (f *fakeResume) Resume(_ context.Context, _, id string) (string, error) {
	f.gotID = id
	return id, f.err
}

// blockingResume is an appResumer whose Resume waits for the command context
// to be cancelled, so a test can prove a signal reaches it.
type blockingResume struct{ cancelled chan struct{} }

func (b *blockingResume) Resume(ctx context.Context, _, id string) (string, error) {
	<-ctx.Done()
	close(b.cancelled)
	return id, ctx.Err()
}

// capture runs f with os.Stdout and os.Stderr pointed at temp files and
// returns what each of them got.
func capture(t *testing.T, f func()) (stdout, stderr string) {
	t.Helper()
	dir := t.TempDir()
	outPath := filepath.Join(dir, "stdout")
	errPath := filepath.Join(dir, "stderr")
	outFile, err := os.Create(outPath)
	if err != nil {
		t.Fatal(err)
	}
	errFile, err := os.Create(errPath)
	if err != nil {
		t.Fatal(err)
	}
	savedOut, savedErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = outFile, errFile
	func() {
		defer func() { os.Stdout, os.Stderr = savedOut, savedErr }()
		f()
	}()
	out, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	errText, err := os.ReadFile(errPath)
	if err != nil {
		t.Fatal(err)
	}
	return string(out), string(errText)
}

// TestResumeCommandIsRegistered: resume is in the command table, registered
// from resume_cmd.go, not from the map literal.
func TestResumeCommandIsRegistered(t *testing.T) {
	if commands["resume"] == nil {
		t.Fatal(`commands["resume"] is not registered`)
	}
}

// TestCmdResumeUsageErrors: exactly one task id is required; none, two and an
// empty id are the usage line, before the repository is looked up.
func TestCmdResumeUsageErrors(t *testing.T) {
	for _, args := range [][]string{nil, {"T-1", "T-2"}, {""}, {"--no-notify"}, {"T-1", "--bogus"}, {"-h"}, {"T-1", "--no-notify=invalid"}} {
		err := cmdResume(context.Background(), args)
		if err == nil || err.Error() != usageResume {
			t.Errorf("cmdResume(%q) error = %v, want %q", args, err, usageResume)
		}
	}
}

// TestCmdResumeFlagErrorsAreTheUsageLine: the flag package's own diagnostics
// must not escape on a bad command line; the process prints exactly the usage
// line and exits 1.
func TestCmdResumeFlagErrorsAreTheUsageLine(t *testing.T) {
	t.Chdir(t.TempDir())
	withResumeApp(t, func(app.Opts) appResumer {
		t.Error("the App was built for a command line that must fail before the repository lookup")
		return &fakeResume{}
	})
	for _, args := range [][]string{{"resume", "T-1", "--bogus"}, {"resume", "T-1", "--no-notify=invalid"}} {
		var code int
		stdout, stderr := capture(t, func() { code = execute(args) })
		if code != 1 {
			t.Errorf("execute(%q) = %d, want 1", args, code)
		}
		if want := "anjir2: " + usageResume + "\n"; stderr != want {
			t.Errorf("execute(%q) stderr = %q, want %q", args, stderr, want)
		}
		if stdout != "" {
			t.Errorf("execute(%q) stdout = %q, want nothing", args, stdout)
		}
	}
}

// TestCmdResumeSuccessPrintsTheIDAndExitsZero: a resume that lands prints the
// task id on stdout and the process exits 0.
func TestCmdResumeSuccessPrintsTheIDAndExitsZero(t *testing.T) {
	isolateGitConfig(t)
	t.Chdir(initRepo(t))
	f := &fakeResume{}
	withResumeApp(t, func(opts app.Opts) appResumer { f.opts = opts; return f })

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"resume", "T-1"}) })
	if code != 0 {
		t.Fatalf("execute(resume T-1) = %d, want 0 (stderr %q)", code, stderr)
	}
	if stdout != "T-1\n" {
		t.Errorf("stdout = %q, want the task id on its own line", stdout)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want nothing", stderr)
	}
	if f.gotID != "T-1" {
		t.Errorf("Resume got id %q, want T-1", f.gotID)
	}
	if f.opts.NoNotify {
		t.Error("--no-notify was not given, but the App was built with it")
	}
}

// TestCmdResumeRefusalExitsOneAndNamesTheRefusal: a refusal of flow.Resume is
// printed on stderr as "anjir2: resume refused: <reason>" and the process
// exits 1, with nothing on stdout.
func TestCmdResumeRefusalExitsOneAndNamesTheRefusal(t *testing.T) {
	isolateGitConfig(t)
	t.Chdir(initRepo(t))
	refusal := errors.New("resume refused: client still running (pid 100)")
	withResumeApp(t, func(app.Opts) appResumer { return &fakeResume{err: refusal} })

	var code int
	stdout, stderr := capture(t, func() { code = execute([]string{"resume", "T-1"}) })
	if code != 1 {
		t.Fatalf("execute(resume T-1) = %d, want 1", code)
	}
	if want := "anjir2: resume refused: client still running (pid 100)\n"; stderr != want {
		t.Errorf("stderr = %q, want %q", stderr, want)
	}
	if stdout != "" {
		t.Errorf("stdout = %q, want nothing on a refusal", stdout)
	}
}

// TestCmdResumeHonoursNoNotify: --no-notify is passed to the App.
func TestCmdResumeHonoursNoNotify(t *testing.T) {
	isolateGitConfig(t)
	t.Chdir(initRepo(t))
	f := &fakeResume{}
	withResumeApp(t, func(opts app.Opts) appResumer { f.opts = opts; return f })

	if code := execute([]string{"resume", "T-1", "--no-notify"}); code != 0 {
		t.Fatalf("execute(resume T-1 --no-notify) = %d, want 0", code)
	}
	if !f.opts.NoNotify {
		t.Error("--no-notify did not reach the App")
	}
}

// TestCmdResumeCancelsOnSigterm: the command runs under the same signal context
// as a run, so SIGTERM cancels the resume's context and the command fails
// (the task is left as the flow leaves it).
func TestCmdResumeCancelsOnSigterm(t *testing.T) {
	isolateGitConfig(t)
	t.Chdir(initRepo(t))
	b := &blockingResume{cancelled: make(chan struct{})}
	withResumeApp(t, func(app.Opts) appResumer { return b })

	done := make(chan int, 1)
	var stderr string
	go func() {
		var code int
		var errText string
		_, errText = capture(t, func() { code = execute([]string{"resume", "T-1"}) })
		stderr = errText
		done <- code
	}()
	// Give the command time to install its signal handler and reach Resume's
	// wait before the signal is sent.
	time.Sleep(200 * time.Millisecond)
	if err := syscall.Kill(syscall.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	select {
	case code := <-done:
		if code != 1 {
			t.Errorf("execute(resume T-1) after SIGTERM = %d, want 1", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the resume did not stop after SIGTERM")
	}
	if !strings.Contains(stderr, "received") {
		t.Errorf("stderr = %q, want the named signal", stderr)
	}
	select {
	case <-b.cancelled:
	default:
		t.Error("Resume did not see its context cancelled")
	}
}
