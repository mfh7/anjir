package main

import (
	"bytes"
	"strings"
	"syscall"
	"testing"
	"time"
)

// SIGTERM and SIGHUP cancel the command context like SIGINT, and the signal is
// named on the writer: a killed parallel run must leave a trace of the signal.
func TestCommandContextIsCancelledBySignals(t *testing.T) {
	for _, sig := range []syscall.Signal{syscall.SIGTERM, syscall.SIGHUP, syscall.SIGINT} {
		var out bytes.Buffer
		ctx, stop := commandContext(&out)
		if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(5 * time.Second):
			t.Fatalf("%v did not cancel the context", sig)
		}
		stop()
		if !strings.Contains(out.String(), "received") || !strings.Contains(out.String(), "stopping") {
			t.Errorf("%v: output %q does not name the signal", sig, out.String())
		}
	}
}

func TestCommandContextStopReleasesTheContext(t *testing.T) {
	ctx, stop := commandContext(&bytes.Buffer{})
	stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the context")
	}
}
