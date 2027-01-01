package assets

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

const (
	piPairPane       = "w8:pPAIR"
	piPairTerminal   = "term_pair_0001"
	piPairFirstText  = "first line\nsecond line with \"quotes\" and café"
	piPairSecondText = "second message"
	piPairSecondID   = "anjir2-pi-pair-fixed-0001"
	piPairAfterID    = "anjir2-pi-pair-fixed-0002"
)

type piPairFixture struct {
	Pane        string        `json:"pane"`
	TerminalID  string        `json:"terminalId"`
	SessionFile string        `json:"sessionFile"`
	Process     piPairProcess `json:"process"`
}

type piPairProcess struct {
	PID     int    `json:"pid,omitempty"`
	Name    string `json:"name"`
	Argv0   string `json:"argv0"`
	Cmdline string `json:"cmdline,omitempty"`
}

// piPairPanes is the herdr stand-in of the test: one Pi session and one
// foreground process. A typed line or any queued message fails the test.
type piPairPanes struct {
	t       *testing.T
	session herdr.PaneSession
	info    herdr.ProcessInfo
}

func (p *piPairPanes) Admit(context.Context, string) (herdr.Admission, error) {
	return herdr.Admission{}, nil
}

func (p *piPairPanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return p.session, nil
}

func (p *piPairPanes) Send(context.Context, string, string) (herdr.Result, error) {
	p.t.Error("the Pi path typed into the pane instead of sending natively")
	return herdr.Sent, errors.New("unexpected typed send")
}

func (p *piPairPanes) QueueMessage(context.Context, string, string) error {
	p.t.Error("the Pi path queued a message instead of sending natively")
	return errors.New("unexpected queued message")
}

func (p *piPairPanes) ProcessInfo(context.Context, string) (herdr.ProcessInfo, error) {
	return p.info, nil
}

// piPairBuffer is a writer safe to read after the process ends, even if the
// copy of a pipe is still finishing.
type piPairBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (w *piPairBuffer) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.Write(p)
}

func (w *piPairBuffer) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.b.String()
}

// TestPiSenderReachesReceiver sends from Go to the real receiver in Node, with
// no copy of the address, hash or frame rules: both sides work them out.
func TestPiSenderReachesReceiver(t *testing.T) {
	// Reading the receiver and the driver records them with the go test cache,
	// so a changed file runs again instead of reusing a cached pass.
	for _, name := range []string{"pi/anjir2-delivery.ts", "testdata/pi_pair_driver.mjs"} {
		if _, err := os.ReadFile(name); err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
	}
	node, baseEnv := piNodeForTypeScript(t)

	var root string
	var err error
	if runtime.GOOS == "windows" {
		root, err = os.MkdirTemp("", "pi-pair-")
	} else {
		root, err = os.MkdirTemp("/tmp", "pi-pair-")
	}
	if err != nil {
		t.Fatalf("create a short temp home: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	home := filepath.Join(root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatalf("create the temp home: %v", err)
	}
	sessionFile := filepath.Join(home, "session.jsonl")
	if err := os.WriteFile(sessionFile, nil, 0o600); err != nil {
		t.Fatalf("write the session file: %v", err)
	}

	fixture := piPairFixture{
		Pane:        piPairPane,
		TerminalID:  piPairTerminal,
		SessionFile: sessionFile,
		Process:     piPairProcess{Name: "pi", Argv0: "pi"},
	}
	if runtime.GOOS == "windows" {
		fixture.Process = piPairProcess{
			PID:     os.Getpid(),
			Name:    "cmd.exe",
			Argv0:   `C:\WINDOWS\system32\cmd.exe`,
			Cmdline: `C:\WINDOWS\system32\cmd.exe /c ""C:\n\pi.cmd""`,
		}
	}
	fixtureJSON, err := json.Marshal(fixture)
	if err != nil {
		t.Fatalf("encode the fixture: %v", err)
	}

	nodeEnv := make([]string, 0, len(baseEnv)+4)
	for _, kv := range baseEnv {
		name, _, _ := strings.Cut(kv, "=")
		if name == "HOME" || name == "USERPROFILE" || name == "HERDR_PANE_ID" || name == "ANJIR2_PI_SOCKET_DIR" {
			continue
		}
		nodeEnv = append(nodeEnv, kv)
	}
	nodeEnv = append(nodeEnv,
		"HOME="+home,
		"USERPROFILE="+home,
		"HERDR_PANE_ID="+fixture.Pane,
		"ANJIR2_PI_SOCKET_DIR=",
	)
	testenv.Home(t, home)
	t.Setenv("ANJIR2_PI_SOCKET_DIR", "")
	t.Setenv("HERDR_PANE_ID", fixture.Pane)

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, node, "testdata/pi_pair_driver.mjs", string(fixtureJSON))
	cmd.Env = nodeEnv
	cmd.WaitDelay = 10 * time.Second
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("node stdin: %v", err)
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("node stdout: %v", err)
	}
	var stdoutBuf, stderrBuf piPairBuffer
	cmd.Stderr = &stderrBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the node driver: %v", err)
	}

	lines := make(chan string, 64)
	scanDone := make(chan struct{})
	go func() {
		defer close(scanDone)
		defer close(lines)
		sc := bufio.NewScanner(io.TeeReader(stdoutPipe, &stdoutBuf))
		sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
		for sc.Scan() {
			select {
			case lines <- sc.Text():
			case <-ctx.Done():
				return
			}
		}
	}()

	var (
		stopped bool
		waitErr error
	)
	stopNode := func() error {
		if stopped {
			return waitErr
		}
		stopped = true
		_ = stdin.Close()
		cancel()
		<-scanDone
		waitErr = cmd.Wait()
		return waitErr
	}
	defer func() { _ = stopNode() }()
	fail := func(format string, args ...any) {
		_ = stopNode()
		t.Fatalf(format+"\nnode stdout:\n%s\nnode stderr:\n%s",
			append(args, stdoutBuf.String(), stderrBuf.String())...)
	}
	readLine := func(what string) string {
		select {
		case line, ok := <-lines:
			if !ok {
				fail("node closed stdout without %s", what)
				return ""
			}
			return line
		case <-ctx.Done():
			fail("waiting for %s from node: %v", what, ctx.Err())
			return ""
		}
	}

	ready := readLine("a ready line")
	rest, ok := strings.CutPrefix(ready, "ready ")
	if !ok {
		fail("node ready line = %q, want one starting with \"ready \"", ready)
	}
	pidText, readyPath, ok := strings.Cut(rest, " ")
	if !ok {
		fail("node ready line = %q, want a pid and a path", ready)
	}
	readyPID, err := strconv.Atoi(pidText)
	if err != nil {
		fail("node ready pid %q: %v", pidText, err)
	}

	pairPID := fixture.Process.PID
	if pairPID == 0 {
		pairPID = readyPID
	}
	session := herdr.PaneSession{
		Exists:        true,
		Agent:         "pi",
		SessionPath:   fixture.SessionFile,
		CanonicalPane: fixture.Pane,
		TerminalID:    fixture.TerminalID,
	}
	panes := &piPairPanes{
		t:       t,
		session: session,
		info: herdr.ProcessInfo{
			PaneID: fixture.Pane,
			Foreground: []herdr.ForegroundProc{{
				PID:     pairPID,
				Name:    fixture.Process.Name,
				Argv0:   fixture.Process.Argv0,
				Cmdline: fixture.Process.Cmdline,
			}},
		},
	}

	sent, err := deliver.PiNative(ctx, panes, fixture.Pane, piPairFirstText)
	if !sent || err != nil {
		fail("first send PiNative = %v, %v; want true, nil", sent, err)
	}
	target, why := deliver.ResolvePiTarget(ctx, panes, session, fixture.Pane)
	if why != "" {
		fail("ResolvePiTarget: %s", why)
	}
	if err := target.Send(ctx, piPairSecondText, piPairSecondID); err != nil {
		fail("second send target.Send: %v", err)
	}

	_ = stdin.Close()
	select {
	case <-scanDone:
	case <-ctx.Done():
		<-scanDone
	}
	stopped = true
	waitErr = cmd.Wait()
	if waitErr != nil {
		fail("node driver exited: %v (context: %v)", waitErr, ctx.Err())
	}

	var messages []string
	for line := range lines {
		var text string
		if err := json.Unmarshal([]byte(line), &text); err != nil {
			fail("node message line %q: %v", line, err)
		}
		messages = append(messages, text)
	}
	if len(messages) != 2 || messages[0] != piPairFirstText || messages[1] != piPairSecondText {
		fail("node messages = %q, want [%q, %q]", messages, piPairFirstText, piPairSecondText)
	}

	if _, err := os.Lstat(readyPath); err == nil {
		fail("the receiver endpoint %s is still there after stop", readyPath)
	} else if !errors.Is(err, os.ErrNotExist) {
		fail("stat the receiver endpoint %s after stop: %v", readyPath, err)
	}
	if err := target.Send(ctx, "after stop", piPairAfterID); err == nil {
		fail("target.Send after stop returned nil, want an error")
	} else if deliver.PiMayHaveArrived(err) {
		fail("target.Send after stop error %v is marked may-have-arrived, want a plain refusal", err)
	}
	if sent, err := deliver.PiNative(ctx, panes, fixture.Pane, "after stop native"); sent || err != nil {
		fail("PiNative after stop = %v, %v; want false, nil", sent, err)
	}
}
