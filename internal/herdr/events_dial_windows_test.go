//go:build windows

package herdr

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procCreateNamedPipeW    = kernel32.NewProc("CreateNamedPipeW")
	procConnectNamedPipe    = kernel32.NewProc("ConnectNamedPipe")
	procDisconnectNamedPipe = kernel32.NewProc("DisconnectNamedPipe")
)

const (
	pipeAccessDuplex   = 0x00000003
	pipeTypeByte       = 0x00000000
	pipeReadmodeByte   = 0x00000000
	pipeWait           = 0x00000000
	errorPipeConnected = syscall.Errno(535)
	pipeHandshakeOK    = `{"id":"events.subscribe","result":{"type":"subscription_started"}}` + "\n"
)

var pipeSeq atomic.Uint64

func uniquePipeName(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf(`\\.\pipe\anjir2-herdr-test-%d-%d`, os.Getpid(), pipeSeq.Add(1))
}

func createNamedPipe(t *testing.T, name string, maxInstances uint32) syscall.Handle {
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

func disconnectNamedPipe(h syscall.Handle) error {
	r1, _, e1 := procDisconnectNamedPipe.Call(uintptr(h))
	if r1 == 0 {
		return e1
	}
	return nil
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

func TestPipeEvents(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	name := uniquePipeName(t)

	h := createNamedPipe(t, name, 1)
	t.Cleanup(func() { syscall.CloseHandle(h) })

	serverDone := make(chan error, 1)
	go func() {
		if err := connectNamedPipe(h); err != nil {
			serverDone <- fmt.Errorf("connect: %w", err)
			return
		}
		req, err := readPipeLine(h)
		if err != nil {
			serverDone <- fmt.Errorf("read request: %w", err)
			return
		}
		if !strings.Contains(req, `"events.subscribe"`) {
			serverDone <- fmt.Errorf("request line = %q", req)
			return
		}
		if err := writePipeStr(h, pipeHandshakeOK); err != nil {
			serverDone <- fmt.Errorf("write handshake: %w", err)
			return
		}
		event := `{"event":"pane.agent_status_changed","data":{"pane_id":"pane-1","workspace_id":"ws-1","agent_status":"idle"}}` + "\n"
		if err := writePipeStr(h, event); err != nil {
			serverDone <- fmt.Errorf("write event: %w", err)
			return
		}
		var buf [64]byte
		var n uint32
		err = syscall.ReadFile(h, buf[:], &n, nil)
		if err != nil || n == 0 {
			serverDone <- nil
			return
		}
		serverDone <- fmt.Errorf("unexpected %d bytes from the client", n)
	}()

	c := New(&fakeRunner{})
	c.Socket = name
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.SubscribeAll(ctx, Subscription{Type: EventAgentStatusChanged, PaneID: "pane-1"})
	if err != nil {
		t.Fatalf("SubscribeAll: %v", err)
	}
	select {
	case ev, ok := <-ch:
		if !ok {
			t.Fatal("event channel closed before an event arrived")
		}
		if ev.Kind != EventAgentStatusChanged || ev.PaneID != "pane-1" || ev.WorkspaceID != "ws-1" || ev.Status != "idle" {
			t.Fatalf("event = %+v", ev)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no event through the pipe")
	}
	cancel()
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("server: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not see the client close")
	}
}

func TestPipeCancel(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	name := uniquePipeName(t)

	h := createNamedPipe(t, name, 1)
	t.Cleanup(func() { syscall.CloseHandle(h) })

	serverDone := make(chan error, 1)
	go func() {
		if err := connectNamedPipe(h); err != nil {
			serverDone <- fmt.Errorf("connect: %w", err)
			return
		}
		if _, err := readPipeLine(h); err != nil {
			serverDone <- fmt.Errorf("read request: %w", err)
			return
		}
		if err := writePipeStr(h, pipeHandshakeOK); err != nil {
			serverDone <- fmt.Errorf("write handshake: %w", err)
			return
		}
		var buf [64]byte
		var n uint32
		err := syscall.ReadFile(h, buf[:], &n, nil)
		if err != nil || n == 0 {
			serverDone <- nil
			return
		}
		serverDone <- fmt.Errorf("silent client sent %d bytes", n)
	}()

	c := New(&fakeRunner{})
	c.Socket = name
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := c.SubscribeAll(ctx, Subscription{Type: EventAgentStatusChanged, PaneID: "pane-1"})
	if err != nil {
		t.Fatalf("SubscribeAll: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("channel delivered an event after cancel")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("event channel did not close after cancel")
	}
	select {
	case err := <-serverDone:
		if err != nil {
			t.Fatalf("server: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("server did not see the client end closed")
	}
}

// occupiedPipe holds the only instance of a named pipe connected to a dummy
// client, so another client sees ERROR_PIPE_BUSY.
type occupiedPipe struct {
	server      syscall.Handle
	client      *os.File
	connectDone chan struct{}
}

func occupyPipe(t *testing.T, name string) *occupiedPipe {
	t.Helper()
	h := createNamedPipe(t, name, 1)
	connected := make(chan error, 1)
	go func() { connected <- connectNamedPipe(h) }()
	client, err := os.OpenFile(name, os.O_RDWR|syscall.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		syscall.CloseHandle(h)
		t.Fatalf("dummy client open %s: %v", name, err)
	}
	if err := <-connected; err != nil {
		client.Close()
		syscall.CloseHandle(h)
		t.Fatalf("server connect %s: %v", name, err)
	}
	return &occupiedPipe{server: h, client: client}
}

// release disconnects the instance, closes the dummy client and starts
// listening again, leaving the pipe free for a new client.
func (p *occupiedPipe) release() {
	_ = disconnectNamedPipe(p.server)
	_ = p.client.Close()
	p.connectDone = make(chan struct{})
	done := p.connectDone
	go func() {
		_ = connectNamedPipe(p.server)
		close(done)
	}()
}

func (p *occupiedPipe) close() {
	_ = p.client.Close()
	if p.connectDone != nil {
		select {
		case <-p.connectDone:
		case <-time.After(2 * time.Second):
		}
	}
	_ = syscall.CloseHandle(p.server)
}

func TestPipeBusy(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")

	t.Run("busy then free connects", func(t *testing.T) {
		name := uniquePipeName(t)
		p := occupyPipe(t, name)
		released := make(chan struct{})
		go func() {
			time.Sleep(150 * time.Millisecond)
			p.release()
			close(released)
		}()
		t.Cleanup(func() {
			<-released
			p.close()
		})

		c := New(&fakeRunner{})
		c.Socket = name
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, err := c.dial(ctx)
		if err != nil {
			t.Fatalf("dial busy pipe: %v", err)
		}
		conn.Close()
	})

	t.Run("busy for good fails after about 2 s", func(t *testing.T) {
		name := uniquePipeName(t)
		p := occupyPipe(t, name)
		t.Cleanup(p.close)

		c := New(&fakeRunner{})
		c.Socket = name
		start := time.Now()
		_, err := c.dial(context.Background())
		elapsed := time.Since(start)
		if err == nil {
			t.Fatal("dial succeeded while the pipe was busy")
		}
		if elapsed < 1500*time.Millisecond || elapsed > 5*time.Second {
			t.Fatalf("dial took %v, want about 2 s", elapsed)
		}
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("error %q does not name the pipe path", err)
		}
	})

	t.Run("cancel during retry returns at once", func(t *testing.T) {
		name := uniquePipeName(t)
		p := occupyPipe(t, name)
		t.Cleanup(p.close)

		c := New(&fakeRunner{})
		c.Socket = name
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		result := make(chan error, 1)
		start := time.Now()
		go func() {
			conn, err := c.dial(ctx)
			if conn != nil {
				conn.Close()
			}
			result <- err
		}()
		time.Sleep(150 * time.Millisecond)
		cancel()
		var err error
		select {
		case err = <-result:
		case <-time.After(2 * time.Second):
			t.Fatal("dial did not return after cancel")
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("dial error = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(start); elapsed > 1500*time.Millisecond {
			t.Fatalf("dial returned after %v, want at once after cancel", elapsed)
		}
		if !strings.Contains(err.Error(), name) {
			t.Fatalf("error %q does not name the pipe path", err)
		}
	})
}

func TestPipeMissing(t *testing.T) {
	withUnderTest(t, false)
	t.Setenv("ANJIR_UNDER_TEST", "")
	name := uniquePipeName(t)

	c := New(&fakeRunner{})
	c.Socket = name
	start := time.Now()
	_, err := c.dial(context.Background())
	elapsed := time.Since(start)
	if err == nil {
		t.Fatal("dial succeeded on a missing pipe")
	}
	if !strings.Contains(err.Error(), name) {
		t.Fatalf("error %q does not name the pipe path", err)
	}
	if elapsed > 1500*time.Millisecond {
		t.Fatalf("dial took %v, want an immediate error", elapsed)
	}
}
