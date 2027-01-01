//go:build windows

package main

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/stopreq"
)

const (
	stopHelperEnv   = "ANJIR2_STOP_TEST_HELPER"
	stopHelperReady = "stop helper ready"
)

func init() {
	if os.Getenv(stopHelperEnv) == "" {
		return
	}
	os.Exit(runStopHelper())
}

// runStopHelper runs under the real commandContext and waits for its stop
// request. The ready line tells the test where to send the request.
func runStopHelper() int {
	ctx, stop := commandContext(os.Stdout)
	defer stop()
	fmt.Fprintln(os.Stdout, stopHelperReady)
	select {
	case <-ctx.Done():
		return 0
	case <-time.After(30 * time.Second):
		return 3
	}
}

// TestStopRequestEndsAHelper: stopreq.Send ends the helper through the real
// commandContext; the context is cancelled and the stop request line is
// written.
func TestStopRequestEndsAHelper(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), stopHelperEnv+"=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper: %v", err)
	}
	finished := false
	defer func() {
		if !finished {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()

	reader := bufio.NewReader(stdout)
	ready, err := reader.ReadString('\n')
	if err != nil {
		t.Fatalf("read ready line: %v", err)
	}
	if strings.TrimSpace(ready) != stopHelperReady {
		t.Fatalf("helper first line = %q, want %q", ready, stopHelperReady)
	}
	if err := stopreq.Send(cmd.Process.Pid, syscall.SIGTERM); err != nil {
		t.Fatalf("Send: %v", err)
	}
	rest, err := io.ReadAll(reader)
	if err != nil {
		t.Fatalf("read helper output: %v", err)
	}
	waitErr := cmd.Wait()
	finished = true
	if waitErr != nil {
		t.Fatalf("helper wait: %v", waitErr)
	}
	output := ready + string(rest)
	if !strings.Contains(output, "anjir2: received stop request, stopping") {
		t.Errorf("helper output = %q, want the stop request line", output)
	}
}
