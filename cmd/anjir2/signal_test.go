package main

import (
	"bytes"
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
