//go:build windows

package deliver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	piPipeKernel32                = syscall.NewLazyDLL("kernel32.dll")
	piPipeCreateNamedPipeWProc    = piPipeKernel32.NewProc("CreateNamedPipeW")
	piPipeConnectNamedPipeProc    = piPipeKernel32.NewProc("ConnectNamedPipe")
	piPipeDisconnectNamedPipeProc = piPipeKernel32.NewProc("DisconnectNamedPipe")
)

const (
	piPipeAccessDuplex   = 0x00000003
	piPipeTypeByte       = 0x00000000
	piPipeReadmodeByte   = 0x00000000
	piPipeWait           = 0x00000000
	piPipeErrorConnected = syscall.Errno(535)
)

var piPipeSeq atomic.Uint64

// piPipeTestName returns a valid address-file pipe name with 32 lower-case hex
// digits.
func piPipeTestName() string {
	n := uint64(os.Getpid())<<32 | piPipeSeq.Add(1)
	return fmt.Sprintf(`\\.\pipe\anjir2-pi-%032x`, n)
}

func piPipeCreate(t *testing.T, name string, maxInstances uint32) syscall.Handle {
	t.Helper()
	namep, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		t.Fatalf("pipe name %q: %v", name, err)
	}
	r1, _, e1 := piPipeCreateNamedPipeWProc.Call(
		uintptr(unsafe.Pointer(namep)),
		uintptr(piPipeAccessDuplex),
		uintptr(piPipeTypeByte|piPipeReadmodeByte|piPipeWait),
		uintptr(maxInstances),
		4096, 4096, 0, 0,
	)
	if r1 == 0 || r1 == uintptr(syscall.InvalidHandle) {
		t.Fatalf("CreateNamedPipeW(%s): %v", name, e1)
	}
	h := syscall.Handle(r1)
	t.Cleanup(func() { _ = syscall.CloseHandle(h) })
	return h
}

func piPipeConnect(h syscall.Handle) error {
	r1, _, e1 := piPipeConnectNamedPipeProc.Call(uintptr(h), 0)
	if r1 != 0 || e1 == piPipeErrorConnected {
		return nil
	}
	return e1
}

func piPipeDisconnect(h syscall.Handle) error {
	r1, _, e1 := piPipeDisconnectNamedPipeProc.Call(uintptr(h))
	if r1 == 0 {
		return e1
	}
	return nil
}

func piPipeReadLine(h syscall.Handle) (string, error) {
	var line []byte
	buf := make([]byte, 1)
	for {
		var n uint32
		err := syscall.ReadFile(h, buf, &n, nil)
		if n > 0 {
			line = append(line, buf[:n]...)
			if buf[n-1] == '\n' {
				return string(line), nil
			}
		}
		if err != nil {
			return string(line), err
		}
		if n == 0 {
			return string(line), errors.New("pipe closed before newline")
		}
	}
}

func piPipeWriteStr(h syscall.Handle, s string) error {
	b := []byte(s)
	for len(b) > 0 {
		var n uint32
		if err := syscall.WriteFile(h, b, &n, nil); err != nil {
			return err
		}
		if n == 0 {
			return errors.New("pipe write wrote nothing")
		}
		b = b[n:]
	}
	return nil
}

// piPipeOccupy connects a dummy client to the single instance of the pipe, so
// another client sees ERROR_PIPE_BUSY. The dummy client is closed by cleanup.
func piPipeOccupy(t *testing.T, h syscall.Handle, name string) *os.File {
	t.Helper()
	connected := make(chan error, 1)
	go func() { connected <- piPipeConnect(h) }()
	client, err := os.OpenFile(name, os.O_RDWR|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		t.Fatalf("dummy client open %s: %v", name, err)
	}
	t.Cleanup(func() { _ = client.Close() })
	if err := <-connected; err != nil {
		t.Fatalf("dummy client connect %s: %v", name, err)
	}
	return client
}

// piPipeTestSetup makes a private Pi socket folder below a temporary home and
// points the environment at it, returning the folder and the session file.
func piPipeTestSetup(t *testing.T) (dir, file string) {
	t.Helper()
	env(t)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("home: %v", err)
	}
	dir = filepath.Join(home, ".anjir2", "pi")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("make Pi folder: %v", err)
	}
	t.Setenv(PiDirEnv, dir)
	return dir, filepath.Join(home, "session.jsonl")
}

// piPipeWriteAddress writes the address file of name at the golden endpoint
// path of the test session and returns that path.
func piPipeWriteAddress(t *testing.T, dir, file, name string) string {
	t.Helper()
	endpoint, err := piEndpointFor(piSystemWindows, dir, piTestTerminal, file)
	if err != nil {
		t.Fatalf("piEndpointFor: %v", err)
	}
	if err := os.WriteFile(endpoint, []byte(name+"\n"), 0o600); err != nil {
		t.Fatalf("write address file: %v", err)
	}
	return endpoint
}

func piPipePanes(file string) *piPanes {
	return &piPanes{fakePanes: &fakePanes{session: piSession(file)}}
}

// servePiPipeAck connects, reads one request, records it on got and answers
// with the matching ack.
func servePiPipeAck(h syscall.Handle, got chan<- string, done chan<- error) {
	go func() {
		if err := piPipeConnect(h); err != nil {
			done <- fmt.Errorf("connect: %w", err)
			return
		}
		line, err := piPipeReadLine(h)
		if err != nil {
			done <- fmt.Errorf("read request: %w", err)
			return
		}
		got <- line
		var req piRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			done <- fmt.Errorf("parse request %q: %w", line, err)
			return
		}
		if err := piPipeWriteStr(h, `{"ok":true,"id":`+piQuote(req.ID)+"}\n"); err != nil {
			done <- fmt.Errorf("write ack: %w", err)
			return
		}
		done <- nil
	}()
}

// TestPiPipeDeliversMessageWithAck: Deliver sends through the named pipe named
// by the address file, the server answers the ack, and nothing is typed or
// written to the inbox.
func TestPiPipeDeliversMessageWithAck(t *testing.T) {
	dir, file := piPipeTestSetup(t)
	name := piPipeTestName()
	piPipeWriteAddress(t, dir, file, name)
	h := piPipeCreate(t, name, 1)
	got := make(chan string, 1)
	done := make(chan error, 1)
	servePiPipeAck(h, got, done)

	fp := piPipePanes(file)
	res, err := Deliver(context.Background(), fp, target(t, ""), "pm", "hello")
	if err != nil || !res.Native || res.Path != "" || res.Why != "" {
		t.Fatalf("Deliver = %+v, %v; want native through the pipe", res, err)
	}
	select {
	case line := <-got:
		var req piRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			t.Fatalf("parse request %q: %v", line, err)
		}
		if req.Text != "hello" {
			t.Errorf("request text = %q, want hello", req.Text)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no request reached the named pipe")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("pipe server: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the pipe server did not finish")
	}
	if len(fp.sent) != 0 {
		t.Errorf("a native send typed %v into the pane", fp.sent)
	}
	if len(fp.queued) != 0 {
		t.Errorf("a native send queued %v", fp.queued)
	}
}

// TestPiPipeDeadNameQueuesWithCure: a valid address file whose pipe is not
// there is a refusal before a byte; Deliver offers the receiver cure and keeps
// the message queued, never typed.
func TestPiPipeDeadNameQueuesWithCure(t *testing.T) {
	dir, file := piPipeTestSetup(t)
	name := piPipeTestName() // no pipe is created for this name
	piPipeWriteAddress(t, dir, file, name)

	fp := piPipePanes(file)
	res, err := Deliver(context.Background(), fp, target(t, ""), "pm", "hello")
	if err != nil {
		t.Fatalf("Deliver: %v", err)
	}
	if res.Native || res.Path == "" || !res.Queued || !res.QueueOnly {
		t.Fatalf("result = %+v, want the queued inbox with QueueOnly", res)
	}
	if !strings.HasSuffix(res.Why, " "+piCure("manager")) {
		t.Errorf("Why = %q, want it to end with the receiver cure %q", res.Why, piCure("manager"))
	}
	if len(fp.sent) != 0 {
		t.Errorf("a dead pipe refusal typed %v into the pane", fp.sent)
	}
	if len(fp.queued) != 1 || fp.queued[0] != "anjir2: message from pm, read "+res.Path {
		t.Errorf("queued = %v, want the one pointer line", fp.queued)
	}
}

// TestPiPipeBusyThenFreeDelivers: a busy pipe is retried inside the budget;
// once an instance is free the message is delivered with its ack.
func TestPiPipeBusyThenFreeDelivers(t *testing.T) {
	dir, file := piPipeTestSetup(t)
	name := piPipeTestName()
	piPipeWriteAddress(t, dir, file, name)
	h := piPipeCreate(t, name, 1)
	dummy := piPipeOccupy(t, h, name)

	got := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		time.Sleep(150 * time.Millisecond)
		if err := piPipeDisconnect(h); err != nil {
			done <- fmt.Errorf("disconnect: %w", err)
			return
		}
		_ = dummy.Close()
		if err := piPipeConnect(h); err != nil {
			done <- fmt.Errorf("connect: %w", err)
			return
		}
		line, err := piPipeReadLine(h)
		if err != nil {
			done <- fmt.Errorf("read request: %w", err)
			return
		}
		got <- line
		var req piRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			done <- fmt.Errorf("parse request %q: %w", line, err)
			return
		}
		if err := piPipeWriteStr(h, `{"ok":true,"id":`+piQuote(req.ID)+"}\n"); err != nil {
			done <- fmt.Errorf("write ack: %w", err)
			return
		}
		done <- nil
	}()

	fp := piPipePanes(file)
	res, err := Deliver(context.Background(), fp, target(t, ""), "pm", "hello")
	if err != nil || !res.Native {
		t.Fatalf("Deliver = %+v, %v; want native after the busy retry", res, err)
	}
	select {
	case line := <-got:
		if line == "" {
			t.Fatal("the pipe received an empty request")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no request reached the pipe after it became free")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("pipe server: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the pipe server did not finish")
	}
}

// TestPiPipeBusyForGoodIsPlainError: all instances taken retries for about the
// dialer's 2 s limit, then returns a plain error, not a may-have-arrived one.
func TestPiPipeBusyForGoodIsPlainError(t *testing.T) {
	dir, file := piPipeTestSetup(t)
	name := piPipeTestName()
	endpoint := piPipeWriteAddress(t, dir, file, name)
	h := piPipeCreate(t, name, 1)
	_ = piPipeOccupy(t, h, name)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	start := time.Now()
	err := sendPiSocket(ctx, endpoint, "t-1", "hello")
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("sendPiSocket succeeded on a busy pipe")
	}
	if PiMayHaveArrived(err) {
		t.Fatalf("error = %v, want a plain error before any byte was written", err)
	}
	if elapsed < 1500*time.Millisecond || elapsed > 5*time.Second {
		t.Fatalf("busy dial took %v, want about the 2 s retry limit", elapsed)
	}
}

// TestPiPipeCancelWhileWaitingForAck: after the request reached the pipe, a
// cancel during the wait for the ack says the message may have arrived and
// returns at once.
func TestPiPipeCancelWhileWaitingForAck(t *testing.T) {
	dir, file := piPipeTestSetup(t)
	name := piPipeTestName()
	endpoint := piPipeWriteAddress(t, dir, file, name)
	h := piPipeCreate(t, name, 1)
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold) })
	got := make(chan string, 1)
	go func() {
		if err := piPipeConnect(h); err != nil {
			return
		}
		line, err := piPipeReadLine(h)
		if err != nil {
			return
		}
		got <- line
		<-hold // hold the connection open and silent until the test ends
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- sendPiSocket(ctx, endpoint, "t-1", "hello") }()
	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("the pipe never received the request")
	}
	start := time.Now()
	cancel()
	var err error
	select {
	case err = <-errCh:
	case <-time.After(5 * time.Second):
		t.Fatal("sendPiSocket did not return after the cancel")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("sendPiSocket returned %v after the cancel, want at once", elapsed)
	}
	if err == nil {
		t.Fatal("sendPiSocket succeeded without an ack")
	}
	if !PiMayHaveArrived(err) {
		t.Fatalf("error = %v, want may-have-arrived", err)
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want it to wrap context.Canceled", err)
	}
}
