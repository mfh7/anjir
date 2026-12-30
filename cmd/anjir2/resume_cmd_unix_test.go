//go:build unix

package main

import (
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app"
)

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
