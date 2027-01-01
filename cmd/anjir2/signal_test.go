package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestCommandContextStopReleasesTheContext(t *testing.T) {
	ctx, stop := commandContext(&bytes.Buffer{})
	stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the context")
	}
}

// TestCommandContextIsCancelledByAStopRequest: a stop request closes the
// requested channel, which cancels the context and writes one line; the cancel
// function calls the listener's close.
func TestCommandContextIsCancelledByAStopRequest(t *testing.T) {
	requested := make(chan struct{})
	closed := false
	var out bytes.Buffer
	ctx, stop := commandContextWith(&out, func() (<-chan struct{}, func(), error) {
		return requested, func() { closed = true }, nil
	})
	close(requested)
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stop request did not cancel the context")
	}
	if got, want := out.String(), "anjir2: received stop request, stopping\n"; got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	stop()
	if !closed {
		t.Error("cancel function did not call the listener's close")
	}
}

// TestCommandContextRunsWithoutAStopRequest: a listener error writes one line
// and leaves the context live until the command ends.
func TestCommandContextRunsWithoutAStopRequest(t *testing.T) {
	var out bytes.Buffer
	ctx, stop := commandContextWith(&out, func() (<-chan struct{}, func(), error) {
		return nil, nil, errors.New("event already exists")
	})
	want := "anjir2: cannot be stopped from outside: event already exists\n"
	if got := out.String(); got != want {
		t.Errorf("out = %q, want %q", got, want)
	}
	if strings.Count(out.String(), "\n") != 1 {
		t.Errorf("out = %q, want one line", out.String())
	}
	select {
	case <-ctx.Done():
		t.Fatal("context cancelled without a stop request or stop")
	case <-time.After(20 * time.Millisecond):
	}
	stop()
	select {
	case <-ctx.Done():
	case <-time.After(time.Second):
		t.Fatal("stop did not cancel the context")
	}
}

// TestUsageTextSaysStopRequestOnWindows: Windows help names a stop request and
// no signal; macOS and Linux help is the usage constant unchanged.
func TestUsageTextSaysStopRequestOnWindows(t *testing.T) {
	win := usageText("windows")
	for _, name := range []string{"SIGTERM", "SIGINT"} {
		if strings.Contains(win, name) {
			t.Errorf("usageText(\"windows\") names %s:\n%s", name, win)
		}
	}
	if !strings.Contains(win, "stop request") {
		t.Error("usageText(\"windows\") lacks a stop request")
	}
	for _, goos := range []string{"darwin", "linux"} {
		if got := usageText(goos); got != usage {
			t.Errorf("usageText(%q) differs from usage", goos)
		}
	}
}
