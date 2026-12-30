package app

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/loop"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/watchdog"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/seathold"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// piTestTerminal is the opaque terminal id the fixture binds to. The live value
// from the preparation is evidence only, never a product constant.
const piTestTerminal = "term_66011ee2cf8391f4"

// piEndpointName is the receiver's endpointFor, written out here so the
// production derivation is checked against the reference formula, not itself.
// The terminal and the session enter it; the public pane string does not.
func piEndpointName(dir, terminal, session string) string {
	sum := sha256.Sum256([]byte("anjir2-pi-native-v2\n" + terminal + "\n" + session))
	return filepath.Join(dir, "p-"+hex.EncodeToString(sum[:])[:16]+".sock")
}

// piFrame is one request frame a fake receiver read.
type piFrame struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// piReceiver is a fake Pi receiver on the derived endpoint. ack false closes
// the connection after the frame, leaving the delivery unconfirmed.
type piReceiver struct {
	path     string
	ack      bool
	requests chan piFrame
	ln       *net.UnixListener
}

// newPiReceiver listens on the endpoint of terminal and session, owner-only
// like the real receiver.
func newPiReceiver(t *testing.T, dir, terminal, session string, ack bool) *piReceiver {
	t.Helper()
	path := piEndpointName(dir, terminal, session)
	ln, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatalf("chmod the fake endpoint: %v", err)
	}
	r := &piReceiver{path: path, ack: ack, requests: make(chan piFrame, 8), ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				line, err := bufio.NewReaderSize(c, 1<<20).ReadString('\n')
				if line == "" || err != nil {
					return
				}
				var f piFrame
				if json.Unmarshal([]byte(line), &f) != nil {
					return
				}
				r.requests <- f
				if !r.ack {
					return
				}
				_, _ = c.Write([]byte(`{"ok":true,"id":` + piQuote(f.ID) + "}\n"))
			}()
		}
	}()
	return r
}

// next returns the next frame, or a zero frame when none arrives in good time.
func (r *piReceiver) next(t *testing.T) piFrame {
	t.Helper()
	select {
	case f := <-r.requests:
		return f
	case <-time.After(2 * time.Second):
		return piFrame{}
	}
}

// none reports whether no further frame arrives soon.
func (r *piReceiver) none(t *testing.T) bool {
	t.Helper()
	select {
	case f := <-r.requests:
		t.Errorf("an unexpected frame arrived: %+v", f)
		return false
	case <-time.After(200 * time.Millisecond):
		return true
	}
}

// piQuote marshals one JSON string, `""` when it cannot.
func piQuote(v string) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `""`
	}
	return string(b)
}

// piSocketDir returns a short private directory: a unix socket path is limited
// to about 100 bytes.
func piSocketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "pi")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// piRunner is a herdr fake of one Pi seat pane; every agent prompt is recorded
// as typing. The pane get reply carries the canonical pane and the terminal the
// native proof needs, and pane process-info names the foreground pi process.
type piRunner struct {
	repo      string
	pane      string
	canonical string
	terminal  string
	session   string
	agent     string
	kind      string
	source    string
	screen    string
	procs     []herdr.ForegroundProc
	procPane  string
	procErr   error
	mu        sync.Mutex
	prompts   [][2]string
	reads     int
}

func (r *piRunner) Run(_ context.Context, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case hasPrefix(args, "pane", "get"):
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"terminal_id":%q,"cwd":%q,"agent":%q,"agent_status":"idle","agent_session":{"agent":%q,"kind":%q,"source":%q,"value":%q}}}}`,
			r.canonicalPane(), r.terminal, r.repo, r.agent, r.agent, r.kind, r.source, r.session), nil
	case hasPrefix(args, "pane", "process-info"):
		if r.procErr != nil {
			return "", r.procErr
		}
		pane := r.procPane
		if pane == "" {
			pane = r.canonicalPane()
		}
		procs := r.procs
		if procs == nil {
			procs = []herdr.ForegroundProc{{PID: 4242, Name: "node", Argv0: "pi", Cmdline: "pi", Cwd: r.repo}}
		}
		b, err := json.Marshal(map[string]any{
			"result": map[string]any{"process_info": map[string]any{
				"pane_id": pane, "shell_pid": 4241, "foreground_processes": procs,
			}},
		})
		if err != nil {
			return "", err
		}
		return string(b), nil
	case hasPrefix(args, "pane", "read"):
		r.reads++
		return r.screen, nil
	case hasPrefix(args, "agent", "prompt"):
		r.prompts = append(r.prompts, [2]string{args[2], args[3]})
		return "", nil
	}
	return "", nil
}

func (r *piRunner) canonicalPane() string {
	if r.canonical != "" {
		return r.canonical
	}
	return r.pane
}

func (r *piRunner) typed() [][2]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][2]string(nil), r.prompts...)
}

func (r *piRunner) screenReads() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.reads
}

// piRepo returns a git repository whose ledger names pane as the manager pane.
func piRepo(t *testing.T, pane string) (string, *ledger.Ledger) {
	t.Helper()
	repo := t.TempDir()
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatalf("open ledger: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	if err := l.SetSetting(managerPaneKey, pane); err != nil {
		t.Fatal(err)
	}
	return repo, l
}

// piFixture is one Pi seat pane with a live fake receiver.
type piFixture struct {
	repo     string
	ledger   *ledger.Ledger
	runner   *piRunner
	receiver *piReceiver
	stderr   *strings.Builder
	dir      string
	session  string
	pane     string
}

func newPiFixture(t *testing.T) *piFixture {
	t.Helper()
	return newPiFixtureAck(t, true)
}

// newPiFixtureAck is newPiFixture with a receiver that acks or not.
func newPiFixtureAck(t *testing.T, ack bool) *piFixture {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	dir := piSocketDir(t)
	session := filepath.Join(dir, "session.jsonl")
	pane := "w8:pM"
	repo, l := piRepo(t, pane)
	t.Setenv(deliver.PiDirEnv, dir)
	t.Setenv("HERDR_PANE_ID", pane)
	return &piFixture{
		repo: repo, ledger: l, dir: dir, session: session, pane: pane, stderr: &strings.Builder{},
		runner:   &piRunner{repo: repo, pane: pane, canonical: pane, terminal: piTestTerminal, session: session, agent: "pi", kind: "path", source: "herdr:pi", screen: "pi session\n> "},
		receiver: newPiReceiver(t, dir, piTestTerminal, session, ack),
	}
}

// dropReceiver closes the fixture's receiver and removes its endpoint.
func (f *piFixture) dropReceiver(t *testing.T) {
	t.Helper()
	_ = f.receiver.ln.Close()
	_ = os.Remove(f.receiver.path)
}

func (f *piFixture) app() *App {
	return New(Opts{Herdr: f.runner, Stderr: f.stderr})
}

// TestPiNativeEndpointBinding: the endpoint comes from the pane's own Pi
// session file, and every wrong binding falls back to the inbox.
func TestPiNativeEndpointBinding(t *testing.T) {
	t.Run("same repo Pi pane reaches its listener", func(t *testing.T) {
		f := newPiFixture(t)
		a := f.app()
		ps, err := a.herdrClient(f.repo).PaneSession(context.Background(), f.pane)
		if err != nil {
			t.Fatalf("PaneSession: %v", err)
		}
		if ps.Agent != "pi" || ps.SessionPath != f.session || ps.SessionID != "" {
			t.Fatalf("PaneSession = %+v, want the Pi session file and no session id", ps)
		}
		res, err := a.Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Say = %+v, %v; want native", res, err)
		}
		frame := f.receiver.next(t)
		if frame.Text != "hello" || frame.ID == "" {
			t.Fatalf("frame = %+v, want the text and an id", frame)
		}
		if got := f.runner.typed(); len(got) != 0 {
			t.Errorf("typed %v into the pane, want nothing", got)
		}
		if n := f.runner.screenReads(); n != 0 {
			t.Errorf("the screen was read %d times, want none: a native send needs no input-line check", n)
		}
	})

	t.Run("wrong terminal", func(t *testing.T) {
		f := newPiFixture(t)
		// The receiver serves another terminal's endpoint, so the manager
		// pane's own terminal derives an endpoint that does not exist.
		f.dropReceiver(t)
		f.receiver = newPiReceiver(t, f.dir, "term_other", f.session, true)
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil {
			t.Fatalf("Say: %v", err)
		}
		if res.Native || res.Path == "" {
			t.Fatalf("result = %+v, want the inbox fallback", res)
		}
		if !f.receiver.none(t) {
			t.Error("the wrong terminal's receiver got a frame")
		}
		if got := f.runner.typed(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
		if pending := pendingTexts(t, f.repo, f.pane); len(pending) != 1 || !strings.HasPrefix(pending[0], "anjir2: message, read ") {
			t.Errorf("queue = %v, want the one pointer line", pending)
		}
	})

	t.Run("alias and canonical reach one endpoint", func(t *testing.T) {
		f := newPiFixture(t)
		// The selected pane is an alias; herdr reports the canonical pane. The
		// endpoint binds the terminal and the session, so both spellings reach
		// the one listener.
		f.runner.canonical = "w8:pEX"
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Say = %+v, %v; want native through the alias", res, err)
		}
		if frame := f.receiver.next(t); frame.Text != "hello" {
			t.Fatalf("frame = %+v, want the text", frame)
		}
		if got := f.runner.typed(); len(got) != 0 {
			t.Errorf("typed %v, want nothing", got)
		}
		if n := f.runner.screenReads(); n != 0 {
			t.Errorf("the screen was read %d times, want none", n)
		}
	})

	t.Run("wrong session", func(t *testing.T) {
		f := newPiFixture(t)
		f.dropReceiver(t)
		f.receiver = newPiReceiver(t, f.dir, piTestTerminal, filepath.Join(f.dir, "other.jsonl"), true)
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil {
			t.Fatalf("Say: %v", err)
		}
		if res.Native || res.Path == "" {
			t.Fatalf("result = %+v, want the inbox fallback", res)
		}
		if !f.receiver.none(t) {
			t.Error("the other session's receiver got a frame")
		}
	})

	t.Run("wrong harness", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.agent, f.runner.kind, f.runner.source = "claude", "id", "herdr:claude"
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil {
			t.Fatalf("Say: %v", err)
		}
		if res.Native || res.Path == "" {
			t.Fatalf("result = %+v, want the inbox fallback", res)
		}
		if !f.receiver.none(t) {
			t.Error("a Claude pane reached the Pi receiver")
		}
	})

	t.Run("invalid directory", func(t *testing.T) {
		f := newPiFixture(t)
		open := filepath.Join(piSocketDir(t), "open")
		if err := os.Mkdir(open, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv(deliver.PiDirEnv, open)
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil {
			t.Fatalf("Say: %v", err)
		}
		if res.Native || res.Path == "" || !strings.Contains(res.Why, "owner-only") {
			t.Fatalf("result = %+v, want the inbox fallback with the directory reason", res)
		}
		if !f.receiver.none(t) {
			t.Error("a frame reached the receiver through an unsafe directory")
		}
	})

	t.Run("foreign endpoint", func(t *testing.T) {
		f := newPiFixture(t)
		path := f.receiver.path
		f.dropReceiver(t)
		if err := os.WriteFile(path, []byte("not a socket"), 0o600); err != nil {
			t.Fatal(err)
		}
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil {
			t.Fatalf("Say: %v", err)
		}
		if res.Native || res.Path == "" || !strings.Contains(res.Why, "not a socket") {
			t.Fatalf("result = %+v, want the inbox fallback with the endpoint reason", res)
		}
	})
}

// TestPiNativeSayRouting: say sends the whole message as one frame, no typing.
func TestPiNativeSayRouting(t *testing.T) {
	f := newPiFixture(t)
	text := "line one\nline two \"quoted\" héllo 日本語 ✓"
	res, err := f.app().Say(context.Background(), f.repo, "manager", "pm", text)
	if err != nil || !res.Native || res.Path != "" {
		t.Fatalf("Say = %+v, %v; want native", res, err)
	}
	frame := f.receiver.next(t)
	if frame.Text != "pm: "+text {
		t.Errorf("frame text = %q, want the from prefix and the whole message", frame.Text)
	}
	if !strings.HasPrefix(frame.ID, "anjir2-") {
		t.Errorf("frame id = %q, want one opaque delivery id", frame.ID)
	}
	if got := f.runner.typed(); len(got) != 0 {
		t.Errorf("typed %v into the pane, want nothing", got)
	}
	if files := inboxFiles(t, f.repo, "manager"); len(files) != 0 {
		t.Errorf("inbox files = %v, want none", files)
	}
	if !f.receiver.none(t) {
		t.Error("say sent more than one frame")
	}
}

// TestPiNativeResultAndNudgeRouting: the result line and an eligible manager
// nudge reach the Pi session through the owned client's seat route.
func TestPiNativeResultAndNudgeRouting(t *testing.T) {
	f := newPiFixture(t)
	a := f.app()
	client := a.herdrClient(f.repo)

	id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := f.ledger.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	a.notifyResultIn(context.Background(), client, f.ledger, f.repo, id)

	done := f.receiver.next(t)
	if !strings.HasPrefix(done.Text, "anjir2: "+id+" done (reviewed, ") {
		t.Errorf("result frame = %q, want the done line", done.Text)
	}

	stopped, err := f.ledger.NewTask("A stalled task", "one-shot", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := f.ledger.SetStatus(stopped, "stopped"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	if err := f.ledger.AddEvent(stopped, "escalate", "the test command still fails after one fix"); err != nil {
		t.Fatalf("AddEvent: %v", err)
	}
	a.notifyResultIn(context.Background(), client, f.ledger, f.repo, stopped)
	stopFrame := f.receiver.next(t)
	if !strings.HasPrefix(stopFrame.Text, "anjir2: "+stopped+" stopped: the test command still fails") {
		t.Errorf("stopped frame = %q, want the stopped line", stopFrame.Text)
	}

	exec := &loop.Executor{
		Prompter: client,
		Sender:   client,
		Notify:   client,
		Recorder: f.ledger,
		Settings: f.ledger,
		Manager:  f.pane,
		Seats:    f.ledger,
	}
	action := watchdog.Action{Kind: "nudge", Text: "what next?", FinishedID: id}
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	nudge := f.receiver.next(t)
	if nudge.Text != "what next?" {
		t.Errorf("nudge frame = %q, want the nudge text", nudge.Text)
	}
	if got := f.runner.typed(); len(got) != 0 {
		t.Errorf("typed %v into the pane, want nothing", got)
	}
	if got, _, _ := f.ledger.Setting("manager.nudged-after"); got != id {
		t.Errorf("manager.nudged-after = %q, want %q", got, id)
	}
}

// TestPiNativeUnconfirmedDoesNotType: a receiver that never acks leaves the
// delivery unconfirmed. Say reports it; the watchdog keeps its row and mark.
func TestPiNativeUnconfirmedDoesNotType(t *testing.T) {
	f := newPiFixtureAck(t, false)
	a := f.app()

	_, err := a.Say(context.Background(), f.repo, "manager", "", "hello")
	if err == nil || !strings.Contains(err.Error(), "may have arrived, do not resend") {
		t.Fatalf("Say error = %v, want the unconfirmed warning", err)
	}
	f.assertNoEditor(t)
	if files := inboxFiles(t, f.repo, "manager"); len(files) != 0 {
		t.Errorf("inbox files = %v, want no fallback", files)
	}
	if frame := f.receiver.next(t); frame.Text != "hello" {
		t.Fatalf("frame = %+v, want the message", frame)
	}

	id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	exec := &loop.Executor{
		Prompter: a.herdrClient(f.repo),
		Sender:   a.herdrClient(f.repo),
		Notify:   a.herdrClient(f.repo),
		Recorder: f.ledger,
		Settings: f.ledger,
		Manager:  f.pane,
		Seats:    f.ledger,
	}
	action := watchdog.Action{Kind: "nudge", Text: "what next?", FinishedID: id}
	if err := exec.Execute(context.Background(), action); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if frame := f.receiver.next(t); frame.Text != "what next?" {
		t.Fatalf("nudge frame = %+v, want the nudge text", frame)
	}
	if got := f.runner.typed(); len(got) != 0 {
		t.Errorf("typed %v after an unconfirmed nudge, want nothing", got)
	}
	if !strings.Contains(f.stderr.String(), "unconfirmed") {
		t.Errorf("stderr = %q, want the unconfirmed delivery named", f.stderr.String())
	}
	if got, _, _ := f.ledger.Setting("manager.nudged-after"); got != id {
		t.Errorf("manager.nudged-after = %q, want %q: the nudge must not be reissued", got, id)
	}
	rows, err := f.ledger.Events("")
	if err != nil {
		t.Fatalf("Events: %v", err)
	}
	found := false
	for _, row := range rows {
		if strings.Contains(row.Line, "manager-nudge") {
			found = true
		}
	}
	if !found {
		t.Error("the nudge row is missing: the watcher outcome was lost")
	}
	if !f.receiver.none(t) {
		t.Error("the nudge was sent a second time")
	}
}

// TestPiNativeHeldSeatQueues: a held seat keeps its inbox file and queue.
func TestPiNativeHeldSeatQueues(t *testing.T) {
	f := newPiFixture(t)
	now := time.Now().UTC()
	if err := f.ledger.SetSetting(seathold.StateKey("manager"), seathold.StateWrapRequested); err != nil {
		t.Fatal(err)
	}
	if err := f.ledger.SetSetting(seathold.SinceKey("manager"), now.Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if res.Native || res.Path == "" || !res.Held {
		t.Fatalf("result = %+v, want the inbox file with Held", res)
	}
	if !f.receiver.none(t) {
		t.Error("a held seat received a native frame")
	}
	f.assertNoEditor(t)
}

// TestPiNativeResultIgnoresResultOut checks that a Pi seat pane is an agent
// pane: with ResultOut set the result line still goes to the Pi session and
// nothing is printed. It takes the environment skip of newPiFixture (unix
// sockets), as the other Pi tests do.
func TestPiNativeResultIgnoresResultOut(t *testing.T) {
	f := newPiFixture(t)
	var out bytes.Buffer
	a := New(Opts{Herdr: f.runner, Stderr: f.stderr, ResultOut: &out})
	id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := f.ledger.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	a.notifyResultIn(context.Background(), a.herdrClient(f.repo), f.ledger, f.repo, id)

	done := f.receiver.next(t)
	if !strings.HasPrefix(done.Text, "anjir2: "+id+" done (reviewed, ") {
		t.Errorf("result frame = %q, want the done line", done.Text)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q, want nothing for a Pi pane", out.String())
	}
}

// TestPiNativeRoutingWithoutClaudePrompt: a Pi screen has no Claude prompt
// marker, so the guard cannot read it; the result and nudge still go native.
func TestPiNativeRoutingWithoutClaudePrompt(t *testing.T) {
	f := newPiFixture(t)
	f.runner.screen = "pi session\n> half typed by the user"
	a := f.app()
	client := a.herdrClient(f.repo)

	id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := f.ledger.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	a.notifyResultIn(context.Background(), client, f.ledger, f.repo, id)
	if frame := f.receiver.next(t); !strings.HasPrefix(frame.Text, "anjir2: "+id+" done") {
		t.Fatalf("result frame = %q, want the done line", frame.Text)
	}

	exec := &loop.Executor{
		Prompter: client, Sender: client, Notify: client,
		Recorder: f.ledger, Settings: f.ledger, Manager: f.pane, Seats: f.ledger,
	}
	if err := exec.Execute(context.Background(), watchdog.Action{Kind: "nudge", Text: "what next?", FinishedID: id}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if frame := f.receiver.next(t); frame.Text != "what next?" {
		t.Fatalf("nudge frame = %q, want the nudge text", frame.Text)
	}
	if got := f.runner.typed(); len(got) != 0 {
		t.Errorf("typed %v, want nothing", got)
	}
	if n := f.runner.screenReads(); n != 0 {
		t.Errorf("the screen was read %d times, want none", n)
	}
}

// TestPiNativeSayRespectsPendingFIFO: a waiting message keeps its place, so say
// goes to the inbox and the queue behind it.
func TestPiNativeSayRespectsPendingFIFO(t *testing.T) {
	f := newPiFixture(t)
	q := ledgerPaneQueue{repo: f.repo}
	if err := q.Enqueue(f.pane, "manager", "anjir2: message, read /older"); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	res, err := f.app().Say(context.Background(), f.repo, "manager", "", "the newer message")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	if res.Native || res.Path == "" || !res.Queued {
		t.Fatalf("result = %+v, want the inbox file queued behind the older message", res)
	}
	if !f.receiver.none(t) {
		t.Error("the newer message jumped the queue natively")
	}
	f.assertNoEditor(t)
	pending := pendingTexts(t, f.repo, f.pane)
	if len(pending) != 2 || pending[0] != "anjir2: message, read /older" || !strings.HasPrefix(pending[1], "anjir2: message, read ") {
		t.Fatalf("queue = %v, want the older line first and the new pointer line behind it", pending)
	}
}

// piTick runs one watchdog observer tick over the fixture's ledger and repo and
// returns its warnings. A fresh App and observer per call is the restart case
// too: the queue and its native records are the only state that carries over.
func (f *piFixture) piTick(t *testing.T) []string {
	t.Helper()
	lp := f.app().watchdogLoop(f.ledger, f.repo, config.Project{}, WatchdogOpts{})
	res, err := lp.Observer.Tick(context.Background())
	if err != nil {
		t.Fatalf("observer Tick: %v", err)
	}
	return res.Warnings
}

// piQueueRow is one queued message of the fixture's pane.
type piQueueRow struct {
	ID   int64
	Text string
}

// piQueueRows returns the pending rows of the fixture's pane, oldest first.
func (f *piFixture) piQueueRows(t *testing.T) []piQueueRow {
	t.Helper()
	msgs, err := f.ledger.PendingPaneMessages(f.pane)
	if err != nil {
		t.Fatalf("PendingPaneMessages: %v", err)
	}
	out := make([]piQueueRow, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, piQueueRow{ID: m.ID, Text: m.Text})
	}
	return out
}

// piEnqueuePointer queues the inbox pointer line the sender writes for a blocked
// seat pane: the exact text the drain must deliver literally.
func (f *piFixture) piEnqueuePointer(t *testing.T) string {
	t.Helper()
	text := "anjir2: message, read " + filepath.Join(f.repo, ".anjir2", "inbox", "manager", "old.md")
	if err := (ledgerPaneQueue{repo: f.repo}).Enqueue(f.pane, "manager", text); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	return text
}

// piQueueResult queues a real task result behind whatever waits already, the way
// the sender does when the pane has a backlog.
func (f *piFixture) piQueueResult(t *testing.T) string {
	t.Helper()
	a := f.app()
	id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
	if err != nil {
		t.Fatalf("NewTask: %v", err)
	}
	if err := f.ledger.SetStatus(id, "done"); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}
	a.notifyResultIn(context.Background(), a.herdrClient(f.repo), f.ledger, f.repo, id)
	return id
}

// TestPiQueueNativeFIFO: an old Pi backlog with no Claude prompt drains through
// the session socket, one row per tick, in order, with nothing typed.
func TestPiQueueNativeFIFO(t *testing.T) {
	f := newPiFixture(t)
	pointer := f.piEnqueuePointer(t)
	id := f.piQueueResult(t)

	// The result queued behind the pointer instead of jumping it natively.
	if !f.receiver.none(t) {
		t.Fatal("the result jumped the queue")
	}
	rows := f.piQueueRows(t)
	if len(rows) != 2 || rows[0].Text != pointer || !strings.HasPrefix(rows[1].Text, "anjir2: "+id+" done") {
		t.Fatalf("queue = %+v, want the pointer and the result behind it", rows)
	}

	// Tick 1: the oldest row goes native and is marked once.
	f.piTick(t)
	frame := f.receiver.next(t)
	if frame.Text != pointer {
		t.Fatalf("frame 1 = %q, want the old inbox pointer line", frame.Text)
	}
	if !strings.HasPrefix(frame.ID, "anjir2-q-") {
		t.Errorf("frame id = %q, want the stable queue delivery id", frame.ID)
	}
	f.assertNoEditor(t)
	rows = f.piQueueRows(t)
	if len(rows) != 1 || !strings.HasPrefix(rows[0].Text, "anjir2: "+id+" done") {
		t.Fatalf("queue after tick 1 = %+v, want only the result", rows)
	}
	if !f.receiver.none(t) {
		t.Error("tick 1 sent more than one frame")
	}

	// Tick 2: the next row goes native, and the queue is empty.
	f.piTick(t)
	frame = f.receiver.next(t)
	if !strings.HasPrefix(frame.Text, "anjir2: "+id+" done") {
		t.Fatalf("frame 2 = %q, want the task result", frame.Text)
	}
	f.assertNoEditor(t)
	if rows := f.piQueueRows(t); len(rows) != 0 {
		t.Fatalf("queue after tick 2 = %+v, want empty", rows)
	}
	if !f.receiver.none(t) {
		t.Error("tick 2 sent more than one frame")
	}
}

// TestPiQueueNativeUnconfirmed: a receiver that never acks leaves the head row
// in place with a durable record of the unknown outcome. No tick and no restart
// sends it again, and nothing is typed.
func TestPiQueueNativeUnconfirmed(t *testing.T) {
	f := newPiFixtureAck(t, false)
	pointer := f.piEnqueuePointer(t)
	f.piQueueResult(t)
	rows := f.piQueueRows(t)
	if len(rows) != 2 {
		t.Fatalf("queue = %+v, want two rows", rows)
	}
	head := rows[0]

	warnings := f.piTick(t)
	if frame := f.receiver.next(t); frame.Text != pointer {
		t.Fatalf("frame = %q, want the head row", frame.Text)
	}
	f.assertNoEditor(t)
	if !strings.Contains(strings.Join(warnings, "\n"), "unconfirmed") {
		t.Errorf("warnings = %q, want the unconfirmed delivery named", warnings)
	}
	rec, ok, err := f.ledger.PaneMessageNativeClaim(head.ID)
	if err != nil || !ok {
		t.Fatalf("native record = %+v, %v; want the reserved attempt", rec, err)
	}
	if rec.Sent || rec.Session != f.session {
		t.Errorf("native record = %+v, want an unconfirmed attempt on %s", rec, f.session)
	}

	// Two more ticks, each a fresh observer over the same ledger: no resend.
	for i := 0; i < 2; i++ {
		f.piTick(t)
		if !f.receiver.none(t) {
			t.Fatalf("tick %d resent the unconfirmed row", i+2)
		}
		f.assertNoEditor(t)
	}
	rows = f.piQueueRows(t)
	if len(rows) != 2 || rows[0].ID != head.ID {
		t.Fatalf("queue = %+v, want the head row preserved", rows)
	}
	if rec, ok, _ := f.ledger.PaneMessageNativeClaim(head.ID); !ok || rec.Sent {
		t.Errorf("native record = %+v, %v; want the unconfirmed attempt kept", rec, ok)
	}
}

// TestPiQueueNativeNotSent: every case where the native send does not happen
// keeps the guarded path and the row, and a lost mark recovers without a second
// send.
func TestPiQueueNativeNotSent(t *testing.T) {
	t.Run("missing endpoint falls back to the guarded path", func(t *testing.T) {
		f := newPiFixture(t)
		f.dropReceiver(t)
		f.piEnqueuePointer(t)
		f.piTick(t)
		f.assertNoEditor(t)
		rows := f.piQueueRows(t)
		if len(rows) != 1 {
			t.Fatalf("queue = %+v, want the row kept", rows)
		}
		if _, ok, err := f.ledger.PaneMessageNativeClaim(rows[0].ID); err != nil || ok {
			t.Errorf("native record = %v, %v; want the reservation released", ok, err)
		}
	})

	t.Run("held seat keeps its row", func(t *testing.T) {
		f := newPiFixture(t)
		now := time.Now().UTC()
		if err := f.ledger.SetSetting(seathold.StateKey("manager"), seathold.StateWrapRequested); err != nil {
			t.Fatal(err)
		}
		if err := f.ledger.SetSetting(seathold.SinceKey("manager"), now.Format(time.RFC3339Nano)); err != nil {
			t.Fatal(err)
		}
		f.piEnqueuePointer(t)
		f.piTick(t)
		if !f.receiver.none(t) {
			t.Error("a held seat received a native frame")
		}
		f.assertNoEditor(t)
		if rows := f.piQueueRows(t); len(rows) != 1 {
			t.Fatalf("queue = %+v, want the row kept", rows)
		}
	})

	t.Run("foreign pane is not sent", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.repo = t.TempDir() // not a git repository, so not this repo
		f.piEnqueuePointer(t)
		f.piTick(t)
		if !f.receiver.none(t) {
			t.Error("a pane of another repository received a native frame")
		}
		f.assertNoEditor(t)
		if rows := f.piQueueRows(t); len(rows) != 1 {
			t.Fatalf("queue = %+v, want the row kept", rows)
		}
	})

	t.Run("a new session does not inherit an unconfirmed attempt", func(t *testing.T) {
		f := newPiFixtureAck(t, false)
		f.piEnqueuePointer(t)
		f.piTick(t)
		if frame := f.receiver.next(t); frame.Text == "" {
			t.Fatal("the first attempt did not reach the old session")
		}
		rows := f.piQueueRows(t)
		if len(rows) != 1 {
			t.Fatalf("queue = %+v, want the row kept", rows)
		}
		rec, ok, err := f.ledger.PaneMessageNativeClaim(rows[0].ID)
		if err != nil || !ok || rec.Sent {
			t.Fatalf("native record = %+v, %v; want the unconfirmed attempt", rec, err)
		}

		// The pane now runs a new Pi session with its own receiver.
		next := filepath.Join(f.dir, "next.jsonl")
		f.runner.session = next
		f.receiver = newPiReceiver(t, f.dir, piTestTerminal, next, true)
		f.piTick(t)
		if !f.receiver.none(t) {
			t.Error("the unconfirmed attempt moved to the new session")
		}
		f.assertNoEditor(t)
		if rows := f.piQueueRows(t); len(rows) != 1 {
			t.Fatalf("queue = %+v, want the row kept", rows)
		}
		if rec, ok, _ := f.ledger.PaneMessageNativeClaim(rows[0].ID); !ok || rec.Session != f.session || rec.Sent {
			t.Errorf("native record = %+v, %v; want the old session kept and not sent", rec, ok)
		}
	})

	t.Run("a lost mark recovers without a second send", func(t *testing.T) {
		f := newPiFixture(t)
		f.piEnqueuePointer(t)
		rows := f.piQueueRows(t)
		if len(rows) != 1 {
			t.Fatalf("queue = %+v, want one row", rows)
		}
		// The crash window after an ack: the record says sent, the row is still
		// pending, and the mark never landed.
		deliveryID := deliver.PiQueueDeliveryID(f.repo, rows[0].ID, f.session)
		now := time.Now().UTC()
		if ok, err := f.ledger.ClaimPaneMessageNative(rows[0].ID, f.session, deliveryID, now); err != nil || !ok {
			t.Fatalf("ClaimPaneMessageNative = %v, %v", ok, err)
		}
		if err := f.ledger.MarkPaneMessageNativeSent(rows[0].ID, f.session, deliveryID, now); err != nil {
			t.Fatalf("MarkPaneMessageNativeSent: %v", err)
		}

		f.piTick(t)
		if !f.receiver.none(t) {
			t.Error("the acked row was sent a second time")
		}
		f.assertNoEditor(t)
		if rows := f.piQueueRows(t); len(rows) != 0 {
			t.Fatalf("queue = %+v, want the row marked from the record", rows)
		}
		if _, ok, err := f.ledger.PaneMessageNativeClaim(rows[0].ID); err != nil || ok {
			t.Errorf("native record = %v, %v; want it dropped with the mark", ok, err)
		}
	})
}

// assertNoEditor fails when the fake Pi pane was read or prompted: a Pi refusal
// never reaches the input line.
func (f *piFixture) assertNoEditor(t *testing.T) {
	t.Helper()
	if got := f.runner.typed(); len(got) != 0 {
		t.Errorf("prompted the pane with %v, want nothing", got)
	}
	if n := f.runner.screenReads(); n != 0 {
		t.Errorf("the screen was read %d times, want none", n)
	}
}

// TestPiNativeOnlyRefusalEffects pins the actual effects at every entry that
// decides a Pi refusal: say, the result and nudge route, and the queue drain.
// Each keeps the message, queues it, and never reads the editor or types.
func TestPiNativeOnlyRefusalEffects(t *testing.T) {
	sayCases := []struct {
		name    string
		setup   func(t *testing.T, f *piFixture)
		wantWhy string
	}{
		{
			name:    "missing endpoint",
			setup:   func(t *testing.T, f *piFixture) { f.dropReceiver(t) },
			wantWhy: "not there",
		},
		{
			name:    "missing terminal id",
			setup:   func(t *testing.T, f *piFixture) { f.runner.terminal = "" },
			wantWhy: "no terminal id",
		},
		{
			name: "unsafe directory",
			setup: func(t *testing.T, f *piFixture) {
				open := filepath.Join(piSocketDir(t), "open")
				if err := os.Mkdir(open, 0o755); err != nil {
					t.Fatal(err)
				}
				t.Setenv(deliver.PiDirEnv, open)
			},
			wantWhy: "owner-only",
		},
		{
			name: "existing foreign endpoint",
			setup: func(t *testing.T, f *piFixture) {
				path := f.receiver.path
				f.dropReceiver(t)
				if err := os.WriteFile(path, []byte("not a socket"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantWhy: "not a socket",
		},
	}
	for _, tc := range sayCases {
		t.Run("say "+tc.name, func(t *testing.T) {
			f := newPiFixture(t)
			// A clear-looking Claude screen with a draft: neither may decide
			// anything for a Pi seat.
			f.runner.screen = "claude prompt\n> a draft the user typed"
			tc.setup(t, f)
			res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
			if err != nil {
				t.Fatalf("Say: %v", err)
			}
			if res.Native || res.Path == "" || !res.Queued {
				t.Fatalf("result = %+v, want the queued inbox fallback", res)
			}
			if !strings.Contains(res.Why, tc.wantWhy) {
				t.Errorf("Why = %q, want it to name %q", res.Why, tc.wantWhy)
			}
			f.assertNoEditor(t)
			if !f.receiver.none(t) {
				t.Error("a refused send reached the receiver")
			}
			pending := pendingTexts(t, f.repo, f.pane)
			if len(pending) != 1 || !strings.HasPrefix(pending[0], "anjir2: message, read ") {
				t.Fatalf("queue = %v, want exactly one pointer line", pending)
			}
			if body := readFile(t, res.Path); body != "hello\n" {
				t.Errorf("inbox file = %q, want the whole message", body)
			}
		})
	}

	t.Run("result route refusal queues without typing", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.terminal = ""
		f.runner.screen = "claude prompt\n> a draft"
		a := f.app()
		id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		if err := f.ledger.SetStatus(id, "done"); err != nil {
			t.Fatalf("SetStatus: %v", err)
		}
		a.notifyResultIn(context.Background(), a.herdrClient(f.repo), f.ledger, f.repo, id)
		f.assertNoEditor(t)
		if !f.receiver.none(t) {
			t.Error("a refused result reached the receiver")
		}
		pending := pendingTexts(t, f.repo, f.pane)
		if len(pending) != 1 || !strings.HasPrefix(pending[0], "anjir2: "+id+" done") {
			t.Fatalf("queue = %v, want exactly one result line", pending)
		}
		if files := inboxFiles(t, f.repo, "manager"); len(files) != 0 {
			t.Errorf("inbox files = %v, want none for a queued result line", files)
		}
	})

	t.Run("nudge route refusal queues without typing", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.terminal = ""
		f.runner.screen = "claude prompt\n> a draft"
		a := f.app()
		id, err := f.ledger.NewTask("Fix the parse bug", "reviewed", "b")
		if err != nil {
			t.Fatalf("NewTask: %v", err)
		}
		exec := &loop.Executor{
			Prompter: a.herdrClient(f.repo), Sender: a.herdrClient(f.repo), Notify: a.herdrClient(f.repo),
			Recorder: f.ledger, Settings: f.ledger, Manager: f.pane, Seats: f.ledger,
		}
		if err := exec.Execute(context.Background(), watchdog.Action{Kind: "nudge", Text: "what next?", FinishedID: id}); err != nil {
			t.Fatalf("Execute: %v", err)
		}
		f.assertNoEditor(t)
		if !f.receiver.none(t) {
			t.Error("a refused nudge reached the receiver")
		}
		pending := pendingTexts(t, f.repo, f.pane)
		if len(pending) != 1 || pending[0] != "what next?" {
			t.Fatalf("queue = %v, want exactly the nudge line", pending)
		}
	})

	t.Run("drain refusal keeps the head and reads nothing", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.terminal = ""
		f.runner.screen = "claude prompt\n> a draft"
		pointer := f.piEnqueuePointer(t)
		f.piTick(t)
		f.assertNoEditor(t)
		if !f.receiver.none(t) {
			t.Error("a refused drain reached the receiver")
		}
		rows := f.piQueueRows(t)
		if len(rows) != 1 || rows[0].Text != pointer {
			t.Fatalf("queue = %+v, want the head kept", rows)
		}
		if _, ok, err := f.ledger.PaneMessageNativeClaim(rows[0].ID); err != nil || ok {
			t.Errorf("native record = %v, %v; want no reservation", ok, err)
		}
	})

	t.Run("native success acks once without the editor", func(t *testing.T) {
		f := newPiFixture(t)
		f.runner.screen = "claude prompt\n> a draft"
		res, err := f.app().Say(context.Background(), f.repo, "manager", "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Say = %+v, %v; want native", res, err)
		}
		if frame := f.receiver.next(t); frame.Text != "hello" {
			t.Fatalf("frame = %+v, want the message", frame)
		}
		if !f.receiver.none(t) {
			t.Error("say sent more than one frame")
		}
		f.assertNoEditor(t)
	})

	t.Run("unknown ack is never resent, typed or migrated", func(t *testing.T) {
		f := newPiFixtureAck(t, false)
		f.runner.screen = "claude prompt\n> a draft"
		pointer := f.piEnqueuePointer(t)
		f.piTick(t)
		if frame := f.receiver.next(t); frame.Text != pointer {
			t.Fatalf("frame = %q, want the head row once", frame.Text)
		}
		f.assertNoEditor(t)
		for i := 0; i < 2; i++ {
			f.piTick(t)
			if !f.receiver.none(t) {
				t.Fatalf("tick %d resent the unconfirmed row", i+2)
			}
			f.assertNoEditor(t)
		}
		rows := f.piQueueRows(t)
		if len(rows) != 1 || rows[0].Text != pointer {
			t.Fatalf("queue = %+v, want the head kept", rows)
		}
		// A new session must not inherit the old attempt.
		next := filepath.Join(f.dir, "next.jsonl")
		f.runner.session = next
		f.receiver = newPiReceiver(t, f.dir, piTestTerminal, next, true)
		f.piTick(t)
		if !f.receiver.none(t) {
			t.Error("the unconfirmed attempt moved to the new session")
		}
		f.assertNoEditor(t)
		if rec, ok, _ := f.ledger.PaneMessageNativeClaim(rows[0].ID); !ok || rec.Sent || rec.Session != f.session {
			t.Errorf("native record = %+v, %v; want the old session kept and not sent", rec, ok)
		}
	})
}
