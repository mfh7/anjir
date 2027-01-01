//go:build windows

package winpipe

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	modKernel32          = syscall.NewLazyDLL("kernel32.dll")
	procCreateNamedPipeW = modKernel32.NewProc("CreateNamedPipeW")
	procConnectNamedPipe = modKernel32.NewProc("ConnectNamedPipe")
)

const (
	pipeAccessDuplex   = 0x00000003
	pipeTypeByte       = 0x00000000
	pipeReadmodeByte   = 0x00000000
	pipeWait           = 0x00000000
	errorPipeConnected = syscall.Errno(535)
)

var pipeSeq atomic.Uint64

func uniquePipeName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`\\.\pipe\anjir2-winpipe-test-%d-%d`, os.Getpid(), pipeSeq.Add(1))
}

func createNamedPipeW(t *testing.T, name string, maxInstances uint32) syscall.Handle {
	t.Helper()
	namep, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		t.Fatalf("pipe name %q: %v", name, err)
	}
	r1, _, e1 := procCreateNamedPipeW.Call(
		uintptr(unsafe.Pointer(namep)),
		uintptr(pipeAccessDuplex),
		uintptr(pipeTypeByte|pipeReadmodeByte|pipeWait),
		uintptr(maxInstances),
		4096, 4096, 0, 0,
	)
	if r1 == 0 || r1 == uintptr(syscall.InvalidHandle) {
		t.Fatalf("CreateNamedPipeW(%s): %v", name, e1)
	}
	return syscall.Handle(r1)
}

func connectNamedPipe(h syscall.Handle) error {
	r1, _, e1 := procConnectNamedPipe.Call(uintptr(h), 0)
	if r1 != 0 || e1 == errorPipeConnected {
		return nil
	}
	return e1
}

func readPipeLine(h syscall.Handle) (string, error) {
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

func writePipeStr(h syscall.Handle, s string) error {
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

func TestDialOwnRoundTrip(t *testing.T) {
	name := uniquePipeName(t)
	h := createNamedPipeW(t, name, 1)
	t.Cleanup(func() { syscall.CloseHandle(h) })

	serverDone := make(chan error, 1)
	go func() {
		if err := connectNamedPipe(h); err != nil {
			serverDone <- fmt.Errorf("connect: %w", err)
			return
		}
		line, err := readPipeLine(h)
		if err != nil {
			serverDone <- fmt.Errorf("read request: %w", err)
			return
		}
		if line != "ping\n" {
			serverDone <- fmt.Errorf("request line = %q", line)
			return
		}
		if err := writePipeStr(h, "pong\n"); err != nil {
			serverDone <- fmt.Errorf("write reply: %w", err)
			return
		}
		serverDone <- nil
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := DialOwn(ctx, name)
	if err != nil {
		t.Fatalf("DialOwn: %v", err)
	}
	defer conn.Close()
	if _, err := conn.Write([]byte("ping\n")); err != nil {
		t.Fatalf("write request: %v", err)
	}
	reply, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil {
		t.Fatalf("read reply: %v", err)
	}
	if reply != "pong\n" {
		t.Fatalf("reply = %q, want %q", reply, "pong\n")
	}
	conn.Close()
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("server: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not finish")
	}
}

func TestDialOwnDeadline(t *testing.T) {
	name := uniquePipeName(t)
	h := createNamedPipeW(t, name, 1)
	t.Cleanup(func() { syscall.CloseHandle(h) })

	connected := make(chan error, 1)
	go func() { connected <- connectNamedPipe(h) }()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := DialOwn(ctx, name)
	if err != nil {
		t.Fatalf("DialOwn: %v", err)
	}
	defer conn.Close()
	if err := <-connected; err != nil {
		t.Fatalf("connect: %v", err)
	}

	if err := conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}
	readDone := make(chan error, 1)
	go func() {
		var buf [16]byte
		_, err := conn.Read(buf[:])
		readDone <- err
	}()
	select {
	case err := <-readDone:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("Read error = %v, want os.ErrDeadlineExceeded", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Read did not return after the read deadline")
	}
}

func TestDialMissingPipe(t *testing.T) {
	name := uniquePipeName(t)
	start := time.Now()
	conn, err := DialOwn(context.Background(), name)
	elapsed := time.Since(start)
	if err == nil {
		conn.Close()
		t.Fatal("DialOwn succeeded on a missing pipe")
	}
	if conn != nil {
		conn.Close()
		t.Fatalf("DialOwn returned a connection with error %v", err)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("DialOwn error = %v, want fs.ErrNotExist", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("DialOwn took %v, want an immediate error", elapsed)
	}
	if !strings.Contains(err.Error(), name) {
		t.Fatalf("error %q does not name the pipe", err)
	}
}
