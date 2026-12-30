package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/ctxmeter"
	"github.com/mfh7/anjir/v2/internal/deliver"
	"github.com/mfh7/anjir/v2/internal/herdr"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/seathold"
	"github.com/mfh7/anjir/v2/internal/testenv"
)

// fakeSayPanes stands in for herdr in the Say tests. It records every Send and
// PaneAlive call. alive gives the PaneAlive answers in call order; after the
// list is used up the last answer repeats, and an empty list means alive.
// sendErr, when set, is the error of every Send. session is what PaneSession
// reports; ownsErr is what Owns reports.
type fakeSayPanes struct {
	notified   []sayNotify
	alivePanes []string
	alive      []bool
	sendErr    error
	session    herdr.PaneSession
	ownsErr    error
	result     herdr.Result
	procs      []herdr.ForegroundProc
	infoErr    error
}

type sayNotify struct {
	pane string
	text string
}

func (f *fakeSayPanes) Admit(context.Context, string) (herdr.Admission, error) {
	return herdr.Admission{}, f.ownsErr
}

func (f *fakeSayPanes) PaneSession(context.Context, string) (herdr.PaneSession, error) {
	return f.session, nil
}

func (f *fakeSayPanes) Send(ctx context.Context, pane, text string) (herdr.Result, error) {
	f.notified = append(f.notified, sayNotify{pane: pane, text: text})
	if f.sendErr != nil {
		return herdr.Sent, f.sendErr
	}
	return f.result, nil
}

func (f *fakeSayPanes) ProcessInfo(context.Context, string) (herdr.ProcessInfo, error) {
	return herdr.ProcessInfo{Foreground: f.procs}, f.infoErr
}

func (f *fakeSayPanes) PaneAlive(ctx context.Context, pane string) bool {
	f.alivePanes = append(f.alivePanes, pane)
	if len(f.alive) == 0 {
		return true
	}
	i := len(f.alivePanes) - 1
	if i >= len(f.alive) {
		i = len(f.alive) - 1
	}
	return f.alive[i]
}

// installSayFake puts fake in place of the herdr client Say uses, for the
// duration of the test, and gives the test its own HOME and CLAUDE_CONFIG_DIR.
func installSayFake(t *testing.T, fake *fakeSayPanes) {
	t.Helper()
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	saved := sayPaneClient
	sayPaneClient = func(*App, string) sayPanes { return fake }
	t.Cleanup(func() { sayPaneClient = saved })
}

// sayRepo returns a fresh temp repository. When settings is non-nil they are
// written into a new ledger, which is closed before Say runs.
func sayRepo(t *testing.T, settings map[string]string) string {
	t.Helper()
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	if settings != nil {
		turnSettings(t, repo, settings)
	}
	return repo
}

// bothSayPanes is the settings pair every case uses unless it says otherwise:
// the two panes are different, so a test can tell which one was used.
func bothSayPanes() map[string]string {
	return map[string]string{architectPaneKey: "arch-pane", managerPaneKey: "mgr-pane"}
}

// runeText returns n runes of 'a', a text that has no space to break at.
func runeText(n int) string {
	return strings.Repeat("a", n)
}

// shortSocketDir returns a short temp directory: a unix socket path is limited
// to about 100 bytes, which t.TempDir() can exceed.
func shortSocketDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "ad")
	if err != nil {
		t.Skipf("no short temp directory: %v", err)
	}
	return dir
}

// listenFake accepts connections on a unix socket and records every byte it
// receives. It returns the socket path and a function that returns the bytes
// received so far, after a short wait for in-flight connections.
func listenFake(t *testing.T) (string, func() string) {
	t.Helper()
	path := filepath.Join(shortSocketDir(t), "s")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan string, 16)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(c)
			c.Close()
			got <- string(data)
		}
	}()
	return path, func() string {
		select {
		case s := <-got:
			return s
		case <-time.After(500 * time.Millisecond):
			return ""
		}
	}
}

// listenAt accepts connections on the unix socket at path and returns a
// function that reads the bytes of the next connection.
func listenAt(t *testing.T, path string) func() string {
	t.Helper()
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Skipf("unix sockets are not available: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	if err := os.Chmod(path, 0o600); err != nil {
		t.Fatal(err)
	}
	got := make(chan string, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			data, _ := io.ReadAll(c)
			c.Close()
			got <- string(data)
		}
	}()
	return func() string {
		select {
		case s := <-got:
			return s
		case <-time.After(500 * time.Millisecond):
			return ""
		}
	}
}

func inboxFiles(t *testing.T, repo, seat string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2", "inbox", seat))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		out = append(out, filepath.Join(repo, ".anjir2", "inbox", seat, e.Name()))
	}
	return out
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// onePointer checks that exactly one line went to pane and returns the path
// it names.
func onePointer(t *testing.T, fake *fakeSayPanes, pane, prefix string) string {
	t.Helper()
	if len(fake.notified) != 1 || fake.notified[0].pane != pane {
		t.Fatalf("sent %+v, want one line to %s", fake.notified, pane)
	}
	line := fake.notified[0].text
	if !strings.HasPrefix(line, prefix) {
		t.Fatalf("line = %q, want prefix %q", line, prefix)
	}
	return strings.TrimPrefix(line, prefix)
}

func TestSay_ShortMessageGoesToTheInboxWithOnePointer(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	res, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello there")
	if err != nil {
		t.Fatalf("Say: %v", err)
	}
	path := onePointer(t, fake, "mgr-pane", "anjir2: message, read ")
	if res.Native || res.Path != path {
		t.Errorf("result = %+v, want the inbox file %s", res, path)
	}
	if got := readFile(t, path); got != "hello there\n" {
		t.Errorf("file = %q", got)
	}
	if !strings.Contains(path, filepath.Join(".anjir2", "inbox", "manager")) {
		t.Errorf("path = %s, want it in the manager inbox", path)
	}
}

func TestSay_FromPrefixOnTheText(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "test-user", "hello"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	path := onePointer(t, fake, "arch-pane", "anjir2: message from test-user, read ")
	if got := readFile(t, path); got != "test-user: hello\n" {
		t.Errorf("file = %q, want the from prefix on the text", got)
	}
}

// A long text is ONE message: one file with the whole text, one pointer line,
// no part numbers.
func TestSay_LongMessageIsOneMessage(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())
	text := runeText(5000)

	if _, err := New(Opts{}).Say(context.Background(), repo, "manager", "", text); err != nil {
		t.Fatalf("Say: %v", err)
	}
	path := onePointer(t, fake, "mgr-pane", "anjir2: message, read ")
	if got := readFile(t, path); got != text+"\n" {
		t.Errorf("file holds %d bytes, want the whole %d-rune text", len(got), len(text))
	}
	if strings.Contains(fake.notified[0].text, "(1/") {
		t.Errorf("line = %q, want no numbered part", fake.notified[0].text)
	}
}

func TestSay_ToArchitectSendsToArchitectPane(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hi"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	if len(fake.notified) != 1 || fake.notified[0].pane != "arch-pane" {
		t.Errorf("notified = %+v, want one send to arch-pane", fake.notified)
	}
	if len(fake.alivePanes) == 0 || fake.alivePanes[0] != "arch-pane" {
		t.Errorf("liveness checked %v, want arch-pane", fake.alivePanes)
	}
	if len(inboxFiles(t, repo, "architect")) != 1 || len(inboxFiles(t, repo, "manager")) != 0 {
		t.Error("the message must be in the architect inbox only")
	}
}

func TestSay_ManagerPaneUnset(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, map[string]string{architectPaneKey: "arch-pane"})

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "no manager pane is known yet; it is set by anjir2 run"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
		t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
	}
}

func TestSay_ArchitectPaneUnset(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, map[string]string{managerPaneKey: "mgr-pane"})

	_, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello")
	want := "no architect pane is set (anjir2 set architect.pane <pane id>)"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
		t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
	}
}

func TestSay_DeadPaneBeforeSendingSendsNothing(t *testing.T) {
	fake := &fakeSayPanes{alive: []bool{false}}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "the manager pane mgr-pane is gone or holds no agent; nothing was sent"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if len(fake.notified) != 0 || len(inboxFiles(t, repo, "manager")) != 0 {
		t.Errorf("sent %+v to a dead pane; want nothing", fake.notified)
	}
}

func TestSay_PaneDiesAfterSendReportsAccepted(t *testing.T) {
	fake := &fakeSayPanes{alive: []bool{true, false}}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", runeText(1500))
	if err == nil {
		t.Fatal("Say: got nil error, want the pane-gone error")
	}
	for _, want := range []string{"the message was accepted", "do not resend"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to contain %q", err, want)
		}
	}
	if len(fake.notified) != 1 {
		t.Errorf("notified %d times, want 1", len(fake.notified))
	}
}

func TestSay_FailedSendSaysNothingWasSent(t *testing.T) {
	fake := &fakeSayPanes{sendErr: errors.New("herdr refused the line")}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	if err == nil || !strings.Contains(err.Error(), "herdr refused the line") || !strings.Contains(err.Error(), "nothing was sent") {
		t.Errorf("error = %v, want the cause and 'nothing was sent'", err)
	}
	if len(fake.alivePanes) != 1 {
		t.Errorf("liveness checked %d times, want 1: no check after a failed send", len(fake.alivePanes))
	}
}

func TestSay_TimedOutSendMayHaveArrived(t *testing.T) {
	fake := &fakeSayPanes{sendErr: fmt.Errorf("herdr: %w", context.DeadlineExceeded)}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "do not resend") {
		t.Errorf("error = %v, want a deadline error that says do not resend", err)
	}
}

func TestSay_BadInputIsRejectedBeforeSending(t *testing.T) {
	tests := []struct {
		name string
		to   string
		from string
		text string
	}{
		{"bad --to", "invalid", "", "hello"},
		{"--from of 21 characters", "manager", strings.Repeat("a", 21), "hello"},
		{"--from with a space", "manager", "a b", "hello"},
		{"blank text", "manager", "", "  \n\t"},
		{"empty text", "manager", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeSayPanes{}
			installSayFake(t, fake)
			repo := sayRepo(t, bothSayPanes())

			if _, err := New(Opts{}).Say(context.Background(), repo, tt.to, tt.from, tt.text); err == nil {
				t.Fatal("Say: got nil error, want a usage error")
			}
			if len(fake.notified) != 0 || len(fake.alivePanes) != 0 {
				t.Errorf("sent %+v, checked %v; want nothing", fake.notified, fake.alivePanes)
			}
		})
	}
}

// TestSay_NoLedgerCreatesNothing: Say reads the ledger and never creates one.
func TestSay_NoLedgerCreatesNothing(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, nil)

	_, err := New(Opts{}).Say(context.Background(), repo, "manager", "", "hello")
	want := "no manager pane is known yet; it is set by anjir2 run"
	if err == nil || err.Error() != want {
		t.Errorf("Say error = %v, want %q", err, want)
	}
	if _, statErr := os.Stat(filepath.Join(repo, ledgerPath)); !os.IsNotExist(statErr) {
		t.Errorf("ledger file exists after Say (stat error %v); Say must not create it", statErr)
	}
	entries, err := os.ReadDir(filepath.Join(repo, ".anjir2"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf(".anjir2 has %d entries after Say, want none", len(entries))
	}
	if len(fake.notified) != 0 {
		t.Errorf("sent %+v; want nothing", fake.notified)
	}
}

// fileDigests maps each of the ledger's files (the file, and -wal and -shm when
// they exist) to its SHA-256, and lists the directory's entry names.
func fileDigests(t *testing.T, repo string) (map[string]string, []string) {
	t.Helper()
	base := filepath.Join(repo, ledgerPath)
	digests := map[string]string{}
	for _, suffix := range []string{"", "-wal", "-shm"} {
		data, err := os.ReadFile(base + suffix)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256(data)
		digests[suffix] = hex.EncodeToString(sum[:])
	}
	entries, err := os.ReadDir(filepath.Dir(base))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return digests, names
}

// TestSay_LedgerIsNotWritten: Say reads the pane settings and writes nothing.
// The ledger file keeps its SHA-256, and so does every file that existed before
// (-wal and -shm included, when they existed). SQLite may add its own -wal and
// -shm next to a WAL ledger for a reader; no other file may appear.
func TestSay_LedgerIsNotWritten(t *testing.T) {
	fake := &fakeSayPanes{}
	installSayFake(t, fake)
	repo := sayRepo(t, bothSayPanes())
	beforeDigests, beforeNames := fileDigests(t, repo)

	if _, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello"); err != nil {
		t.Fatalf("Say: %v", err)
	}
	afterDigests, afterNames := fileDigests(t, repo)

	for suffix, sum := range beforeDigests {
		if afterDigests[suffix] != sum {
			t.Errorf("ledger file%s changed: SHA-256 %s before, %s after", suffix, sum, afterDigests[suffix])
		}
	}
	if _, ok := afterDigests[""]; !ok {
		t.Error("the ledger file is gone after Say")
	}
	before := map[string]bool{}
	for _, name := range beforeNames {
		before[name] = true
	}
	for _, name := range afterNames {
		if before[name] {
			continue
		}
		if name != "ledger.db-wal" && name != "ledger.db-shm" && name != "inbox" {
			t.Errorf("Say created %q; only SQLite's own -wal and -shm and the inbox of the fallback may appear", name)
		}
	}
	if len(fake.notified) != 1 {
		t.Errorf("notified %d times, want 1", len(fake.notified))
	}
}

// TestSayFromStdin: a pipe may return short reads, so the input goes through
// iotest.OneByteReader, one byte per Read.
func TestSayFromStdin(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr string
	}{
		{"simple", "hello", "hello", ""},
		{"trailing newlines trimmed", "hello\n\n", "hello", ""},
		{"inner newlines kept", "a\nb\n", "a\nb", ""},
		{"exactly 8 KiB accepted", runeText(8192), runeText(8192), ""},
		{"8193 bytes rejected", runeText(8193), "", "stdin exceeds 8 KiB limit"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := SayFromStdin(iotest.OneByteReader(strings.NewReader(tt.input)))
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("SayFromStdin error = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("SayFromStdin: %v", err)
			}
			if got != tt.want {
				t.Errorf("SayFromStdin = %d bytes, want %d", len(got), len(tt.want))
			}
		})
	}
}

// TestSayFromStdinReadError: a reader that fails is an error, not an empty text.
func TestSayFromStdinReadError(t *testing.T) {
	boom := errors.New("pipe broke")
	_, err := SayFromStdin(io.MultiReader(strings.NewReader("hi"), errReader{boom}))
	if !errors.Is(err, boom) {
		t.Errorf("SayFromStdin error = %v, want it to wrap %v", err, boom)
	}
}

type errReader struct{ err error }

func (r errReader) Read([]byte) (int, error) { return 0, r.err }

func TestValidFromName(t *testing.T) {
	tests := []struct {
		name string
		s    string
		want bool
	}{
		{"empty", "", false},
		{"too long", strings.Repeat("a", 21), false},
		{"exactly 20", strings.Repeat("a", 20), true},
		{"with dash", "test-user", true},
		{"with underscore", "test_user", true},
		{"with numbers", "user123", true},
		{"with at sign", "user@domain", false},
		{"with space", "user name", false},
		{"mixed valid", "test-user_123", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := validFromName(tt.s); got != tt.want {
				t.Errorf("validFromName(%q) = %v, want %v", tt.s, got, tt.want)
			}
		})
	}
}

// m2Clock is the refresher's clock in the M2 window test.
type m2Clock struct{ now time.Time }

func (c *m2Clock) Now() time.Time { return c.now }

// m2Runner is the herdr fake of the M2 window: both seat panes are idle claude
// sessions in repo, the input line is empty, and every prompt is kept.
type m2Runner struct {
	repo    string
	mu      sync.Mutex
	prompts []string
}

func (r *m2Runner) Run(_ context.Context, args ...string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch {
	case len(args) >= 3 && args[0] == "pane" && args[1] == "get":
		return fmt.Sprintf(`{"result":{"pane":{"pane_id":%q,"cwd":%q,"agent":"claude","agent_status":"idle","agent_session":{"kind":"id","value":%q}}}}`, args[2], r.repo, "sess-"+args[2]), nil
	case len(args) >= 2 && args[0] == "pane" && args[1] == "read":
		return "❯ ", nil
	case len(args) >= 4 && args[0] == "agent" && args[1] == "prompt":
		r.prompts = append(r.prompts, args[3])
	}
	return `{"result":{"type":"ok"}}`, nil
}

func (r *m2Runner) typed() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.prompts...)
}

// TestM2Window runs the reported defect end to end: the real say, refresher,
// SessionStart confirmation and queue drain over one ledger and a fake herdr.
func TestM2Window(t *testing.T) {
	home := t.TempDir()
	testenv.Home(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "claude"))
	repo := literalRepo(t)
	if err := os.MkdirAll(filepath.Join(repo, ".anjir2"), 0o755); err != nil {
		t.Fatal(err)
	}
	l, err := ledger.Open(filepath.Join(repo, ledgerPath))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	for k, v := range map[string]string{managerPaneKey: "mgr-pane", architectPaneKey: "arch-pane"} {
		if err := l.SetSetting(k, v); err != nil {
			t.Fatal(err)
		}
	}
	runner := &m2Runner{repo: repo}
	a := New(Opts{Herdr: runner, Stderr: &bytes.Buffer{}})
	client := a.herdrClient(repo)

	// The clock starts ten minutes back, so the hold stays inside HoldMax while
	// the real clock of say and the SessionStart hook stays after it.
	clock := &m2Clock{now: time.Now().UTC().Add(-10 * time.Minute)}
	measure := func(path string, _ int) (ctxmeter.Result, error) {
		pct := 10.0
		if strings.Contains(path, "sess-mgr-pane") {
			pct = 30
		}
		return ctxmeter.Result{Percent: pct, Window: 1000000, Model: "claude-opus-5-5", Source: "table"}, nil
	}
	lastPrompt := func(string) (time.Time, error) { return time.Time{}, nil }
	hook := func(string) (bool, error) { return true, nil }
	ref := refresher.New(l, client, clock, measure, lastPrompt, hook, home, refresher.Seats{
		Manager: managerPaneKey, Architect: architectPaneKey, Language: "English",
	})
	ctx := context.Background()

	// The manager reaches the gate: the wrap-requested state is written and
	// nothing is typed yet.
	if err := ref.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(30 * time.Second) // refreshIdleFor
	if err := ref.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if got := runner.typed(); len(got) != 0 {
		t.Fatalf("typed at the state write = %q, want none", got)
	}

	// A say to the held manager: the whole message goes to the inbox and the
	// pointer line waits in the queue; nothing is typed into the pane.
	res, err := a.Say(ctx, repo, "manager", "", "message M2")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Held || !res.Queued || res.Path == "" {
		t.Fatalf("Say = %+v, want held and queued with the inbox file", res)
	}
	if got := runner.typed(); len(got) != 0 {
		t.Fatalf("say typed %q into the held pane", got)
	}
	if pending := pendingTexts(t, repo, "mgr-pane"); len(pending) != 1 {
		t.Fatalf("queue = %v, want the pointer line", pending)
	}

	// The grace passes: the wrap text goes out directly, past the queue.
	clock.now = clock.now.Add(seathold.WrapGrace)
	if err := ref.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	typed := runner.typed()
	if len(typed) != 1 || !strings.HasPrefix(typed[0], "anjir2: your context is at 30%") {
		t.Fatalf("typed = %q, want the wrap text", typed)
	}

	// The seat writes its handoff at the fake clock's time.
	if _, err := a.HandoffWrite(repo, "manager", "goal: M2"); err != nil {
		t.Fatal(err)
	}
	clock.now = clock.now.Add(time.Second)
	if err := l.SetSetting(refresher.HandoffAtKey("manager"), clock.now.UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}

	// The /clear goes out directly, with the pointer line still queued.
	clock.now = clock.now.Add(2 * time.Minute) // clearIdleFor
	if err := ref.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	typed = runner.typed()
	if len(typed) != 2 || typed[1] != "/clear" {
		t.Fatalf("typed = %q, want /clear after the wrap text", typed)
	}
	if pending := pendingTexts(t, repo, "mgr-pane"); len(pending) != 1 {
		t.Fatalf("queue = %v, want the pointer line still waiting", pending)
	}

	// The SessionStart hook confirms the /clear; the continue line goes out
	// directly, still with the pointer line queued.
	if _, err := runSessionStart(t, repo, "mgr-pane", `{"source":"clear"}`); err != nil {
		t.Fatal(err)
	}
	if err := ref.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	typed = runner.typed()
	if len(typed) != 3 || !strings.HasPrefix(typed[2], "anjir2: this session was cleared") {
		t.Fatalf("typed = %q, want the continue line", typed)
	}
	if pending := pendingTexts(t, repo, "mgr-pane"); len(pending) != 1 {
		t.Fatalf("queue = %v, want the pointer line still waiting", pending)
	}

	// The pointer line stays queued: the drain is pinned by loop
	// TestLoopTickDeliversOneQueuedMessage and seat
	// TestQueueFreePaneDeliversOnePerTickInOrder.
	if pending := pendingTexts(t, repo, "mgr-pane"); len(pending) != 1 || !strings.HasPrefix(pending[0], "anjir2: message, read ") {
		t.Fatalf("queue = %v, want the pointer line still waiting", pending)
	}
}

// TestSayNativeWhateverRegistrationOrder: the seat is reached natively whether
// the Claude session started before the pane was registered (no hook ran, no
// socket row) or after (the hook recorded the binding).
func TestSayNativeWhateverRegistrationOrder(t *testing.T) {
	const pid = 4646

	t.Run("session first, no socket row", func(t *testing.T) {
		root, err := os.MkdirTemp("/tmp", "say1")
		if err != nil {
			t.Skipf("no short temp directory: %v", err)
		}
		t.Cleanup(func() { os.RemoveAll(root) })
		old := deliver.ClaudeSocketDir
		deliver.ClaudeSocketDir = root
		t.Cleanup(func() { deliver.ClaudeSocketDir = old })
		next := listenAt(t, filepath.Join(root, fmt.Sprintf("%d.sock", pid)))
		fake := &fakeSayPanes{
			session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "sess-1"},
			procs:   []herdr.ForegroundProc{{PID: pid, Name: "claude"}},
		}
		installSayFake(t, fake)
		repo := sayRepo(t, map[string]string{architectPaneKey: "arch-pane"})

		res, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Say = %+v, %v; want native through the derived socket", res, err)
		}
		if line := next(); !strings.Contains(line, `"content":"hello"`) {
			t.Errorf("the derived socket received %q, want the JSON line", line)
		}
		if len(fake.notified) != 0 {
			t.Errorf("a native send also typed %v", fake.notified)
		}
		if got := socketSettings(t, repo, "architect"); got != [3]string{} {
			t.Errorf("socket settings = %v, want none: the derive must not write the ledger", got)
		}
		if files := inboxFiles(t, repo, "architect"); len(files) != 0 {
			t.Errorf("inbox files = %v, want none", files)
		}
	})

	t.Run("hook binding present", func(t *testing.T) {
		path, next := listenFake(t)
		fake := &fakeSayPanes{session: herdr.PaneSession{Exists: true, Agent: "claude", SessionID: "sess-1"}}
		installSayFake(t, fake)
		repo := sayRepo(t, map[string]string{
			architectPaneKey:   "arch-pane",
			"architect.socket": path, "architect.socket-pane": "arch-pane", "architect.socket-session": "sess-1",
		})

		res, err := New(Opts{}).Say(context.Background(), repo, "architect", "", "hello")
		if err != nil || !res.Native {
			t.Fatalf("Say = %+v, %v; want native through the recorded socket", res, err)
		}
		if line := next(); !strings.Contains(line, `"content":"hello"`) {
			t.Errorf("the recorded socket received %q, want the JSON line", line)
		}
	})
}
