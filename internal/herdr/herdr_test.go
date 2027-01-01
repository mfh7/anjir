package herdr

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/testenv"
)

// reply is one canned result the fake runner hands back.
type reply struct {
	out string
	err error
}

// fakeRunner records every call and returns canned replies in order; the last
// reply repeats once the list runs out.
type fakeRunner struct {
	calls   [][]string
	replies []reply
}

func (f *fakeRunner) Run(ctx context.Context, args ...string) (string, error) {
	f.calls = append(f.calls, args)
	if err := checkSplitDirection(args); err != nil {
		return "", err
	}
	if err := checkPaneMove(args); err != nil {
		return "", err
	}
	if len(f.replies) == 0 {
		return "", fmt.Errorf("fake runner has no reply for %v", args)
	}
	r := f.replies[0]
	if len(f.replies) > 1 {
		f.replies = f.replies[1:]
	}
	return r.out, r.err
}

func newFake(t *testing.T, replies ...reply) (*Client, *fakeRunner) {
	t.Helper()
	f := &fakeRunner{replies: replies}
	c := New(f)
	c.form = runFormPOSIX
	return c, f
}

// checkSplitDirection rejects a pane split direction herdr does not accept,
// with herdr's own error text. herdr only splits right or down, so a split
// with "up" must fail the fake as it fails the real CLI.
func checkSplitDirection(args []string) error {
	if len(args) < 2 || args[0] != "pane" || args[1] != "split" {
		return nil
	}
	for i := 0; i+1 < len(args); i++ {
		if args[i] != "--direction" {
			continue
		}
		switch args[i+1] {
		case "right", "down":
			return nil
		default:
			return fmt.Errorf("invalid split direction: %s", args[i+1])
		}
	}
	return nil
}

// paneMoveUsage is herdr's usage line for pane move, which the fake returns
// when a call lacks --tab or names a split direction herdr does not accept.
const paneMoveUsage = "herdr: usage: herdr pane move <pane_id> --tab <tab_id> --split right|down [--target-pane ID] [--ratio FLOAT] [--focus|--no-focus]"

// checkPaneMove enforces herdr's pane move usage: --tab is required and
// --split must be right or down. A call that breaks either fails the fake with
// herdr's own usage error, so a wrong move in the client cannot pass.
func checkPaneMove(args []string) error {
	if len(args) < 2 || args[0] != "pane" || args[1] != "move" {
		return nil
	}
	var tab, split string
	for i := 0; i+1 < len(args); i++ {
		switch args[i] {
		case "--tab":
			tab = args[i+1]
		case "--split":
			split = args[i+1]
		}
	}
	if tab == "" {
		return errors.New(paneMoveUsage)
	}
	if split != "right" && split != "down" {
		return errors.New(paneMoveUsage)
	}
	return nil
}

const splitReply = `{"id":"cli:pane:split","result":{"pane":{"pane_id":"w8:pG","cwd":"/tmp/x"},"type":"pane_info"}}`
const tabReply = `{"id":"cli:tab:create","result":{"root_pane":{"pane_id":"w8:pT"}},"type":"pane_info"}`
const waitReply = `{"id":"cli:agent:wait","result":{"agent":{"agent_status":"idle","pane_id":"w8:pG"},"type":"agent_info"}}`
const singlePaneLayout = `{"result":{"layout":{"panes":[{"pane_id":"w8:pG","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`

func TestNewPaneSplits(t *testing.T) {
	c, f := newFake(t, reply{out: splitReply}, reply{out: singlePaneLayout})
	id, err := c.NewPane(context.Background(), "/tmp/x")
	if err != nil {
		t.Fatalf("NewPane: %v", err)
	}
	if id != "w8:pG" {
		t.Fatalf("pane id = %q, want w8:pG", id)
	}
	want := []string{"pane", "split", "--current", "--direction", "right", "--ratio", "0.5", "--cwd", "/tmp/x", "--env", "DISABLE_AUTO_UPDATE=true", "--no-focus"}
	if len(f.calls) != 2 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestNewPaneFallsBackToTab(t *testing.T) {
	c, f := newFake(t,
		reply{err: errors.New("split boom")},
		reply{out: tabReply}, reply{out: `{"result":{"layout":{"panes":[{"pane_id":"w8:pT","rect":{"x":0,"y":0,"width":100,"height":100}}]}}}`})
	id, err := c.NewPane(context.Background(), "/tmp/x")
	if err != nil {
		t.Fatalf("NewPane: %v", err)
	}
	if id != "w8:pT" {
		t.Fatalf("pane id = %q, want w8:pT", id)
	}
	want := []string{"tab", "create", "--cwd", "/tmp/x", "--env", "DISABLE_AUTO_UPDATE=true", "--no-focus"}
	if len(f.calls) != 3 || !equalArgs(f.calls[1], want) {
		t.Fatalf("args = %v, want second call %v", f.calls, want)
	}
}

func TestNewPaneBothFail(t *testing.T) {
	c, _ := newFake(t,
		reply{err: errors.New("split boom")},
		reply{err: errors.New("tab boom")})
	_, err := c.NewPane(context.Background(), "/tmp/x")
	if err == nil || !strings.Contains(err.Error(), "split boom") || !strings.Contains(err.Error(), "tab boom") {
		t.Fatalf("err = %v, want both failures reported", err)
	}
}

func TestRunCommandQuotesHostileStrings(t *testing.T) {
	testenv.TempDir(t)
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	argv := []string{"pi", "--model", "m", `say "hi"`, "it's", "line1\nline2", "$HOME & `rm`"}
	if err := c.RunCommand(context.Background(), "w8:p1", argv); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	// Every element is a single-quoted shell word; the quote in it's is the
	// close-escape-reopen sequence '\'', and $, backticks and & are never
	// expanded. The argument with a line break goes through a prompt file.
	if len(f.calls) != 1 || len(f.calls[0]) != 4 {
		t.Fatalf("typed command = %q, want one pane run call", f.calls)
	}
	got := f.calls[0][3]
	const head = `'pi' '--model' 'm' 'say "hi"' 'it'\''s' "$(cat '`
	const tail = `')" '$HOME & ` + "`rm`'"
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, tail) {
		t.Fatalf("typed command = %q, want %q + path + %q", got, head, tail)
	}
	path := strings.TrimSuffix(strings.TrimPrefix(got, head), tail)
	if data, err := os.ReadFile(path); err != nil || string(data) != "line1\nline2" {
		t.Fatalf("prompt file %q = %q, %v; want the argument unchanged", path, data, err)
	}
	if !equalArgs(f.calls[0][:3], []string{"pane", "run", "w8:p1"}) {
		t.Fatalf("args prefix = %v, want [pane run w8:p1]", f.calls[0][:3])
	}
}

func TestRunCommandRejectsEmpty(t *testing.T) {
	c, f := newFake(t)
	if err := c.RunCommand(context.Background(), "w8:p1", nil); err == nil {
		t.Fatal("RunCommand with empty argv = nil, want error")
	}
	if err := c.RunCommand(context.Background(), "", []string{"echo"}); err == nil {
		t.Fatal("RunCommand with empty pane = nil, want error")
	}
	if len(f.calls) != 0 {
		t.Fatalf("runner called %d times, want 0", len(f.calls))
	}
}

func TestPrompt(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	const text = "-hi\n'single' $X"
	if err := c.Prompt(context.Background(), "w8:p1", text); err != nil {
		t.Fatalf("Prompt: %v", err)
	}
	want := []string{"agent", "prompt", "w8:p1", text}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestSendKeys(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.SendKeys(context.Background(), "w8:p1", "1"); err != nil {
		t.Fatalf("SendKeys: %v", err)
	}
	want := []string{"agent", "send-keys", "w8:p1", "1"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestSendKeysEnter(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.SendKeys(context.Background(), "w8:p1", "enter"); err != nil {
		t.Fatalf("SendKeys enter: %v", err)
	}
	want := []string{"agent", "send-keys", "w8:p1", "enter"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestSendKeysMultiple(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.SendKeys(context.Background(), "w8:p1", "c", "o", "n", "f", "i", "r", "m"); err != nil {
		t.Fatalf("SendKeys multiple: %v", err)
	}
	want := []string{"agent", "send-keys", "w8:p1", "c", "o", "n", "f", "i", "r", "m"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestSendKeysEmptyPane(t *testing.T) {
	c, _ := newFake(t, reply{})
	if err := c.SendKeys(context.Background(), "", "1"); err == nil || !strings.Contains(err.Error(), "empty pane") {
		t.Fatalf("err = %v, want empty pane error", err)
	}
}

func TestSendKeysEmptyKeys(t *testing.T) {
	c, _ := newFake(t, reply{})
	if err := c.SendKeys(context.Background(), "w8:p1"); err == nil || !strings.Contains(err.Error(), "empty keys") {
		t.Fatalf("err = %v, want empty keys error", err)
	}
}

func TestShowNotification(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	const title = "test notification"
	const body = "this is the body"
	if err := c.ShowNotification(context.Background(), title, body); err != nil {
		t.Fatalf("ShowNotification: %v", err)
	}
	want := []string{"notification", "show", title, "--body", body, "--sound", "request"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestShowNotificationEmptyTitle(t *testing.T) {
	c, f := newFake(t, reply{})
	err := c.ShowNotification(context.Background(), "", "body")
	if err == nil || !strings.Contains(err.Error(), "empty title") {
		t.Fatalf("err = %v, want empty title error", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("runner called %d times, want 0", len(f.calls))
	}
}

func TestShowNotificationRunnerError(t *testing.T) {
	boom := errors.New("runner boom")
	c, _ := newFake(t, reply{err: boom})
	err := c.ShowNotification(context.Background(), "title", "body")
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want runner boom", err)
	}
}

func TestWait(t *testing.T) {
	c, f := newFake(t, reply{out: waitReply})
	state, err := c.Wait(context.Background(), "w8:p1", []string{"idle", "done"}, 5*time.Second)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if state != "idle" {
		t.Fatalf("state = %q, want idle", state)
	}
	want := []string{"agent", "wait", "w8:p1", "--until", "idle", "--until", "done", "--timeout", "5000"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestWaitDefaults(t *testing.T) {
	c, f := newFake(t, reply{out: waitReply})
	state, err := c.Wait(context.Background(), "w8:p1", nil, 0)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if state != "idle" {
		t.Fatalf("state = %q, want idle", state)
	}
	want := []string{"agent", "wait", "w8:p1"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestWaitUnparsableReply(t *testing.T) {
	c, _ := newFake(t, reply{out: "junk"})
	if _, err := c.Wait(context.Background(), "w8:p1", nil, time.Second); err == nil || !strings.Contains(err.Error(), "cannot parse") {
		t.Fatalf("err = %v, want parse error", err)
	}
}

func TestRead(t *testing.T) {
	c, f := newFake(t, reply{out: "done: tests green\n\n"})
	out, err := c.Read(context.Background(), "w8:p1", 12)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if out != "done: tests green" {
		t.Fatalf("out = %q, want trailing newlines trimmed", out)
	}
	want := []string{"pane", "read", "--source", "visible", "--lines", "12", "w8:p1"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestReadANSI(t *testing.T) {
	c, f := newFake(t, reply{out: "\x1b[2mtry\x1b[0m\n\n"})
	out, err := c.ReadANSI(context.Background(), "w8:p1", 20)
	if err != nil {
		t.Fatalf("ReadANSI: %v", err)
	}
	if out != "\x1b[2mtry\x1b[0m" {
		t.Fatalf("out = %q, want escapes kept and trailing newlines trimmed", out)
	}
	want := []string{"pane", "read", "--format", "ansi", "--source", "visible", "--lines", "20", "w8:p1"}
	if len(f.calls) != 1 || !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls, want)
	}
}

func TestReadANSIWithoutLines(t *testing.T) {
	c, f := newFake(t, reply{out: "x\n"})
	if _, err := c.ReadANSI(context.Background(), "w8:p1", -1); err != nil {
		t.Fatalf("ReadANSI: %v", err)
	}
	want := []string{"pane", "read", "--format", "ansi", "--source", "visible", "w8:p1"}
	if !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls[0], want)
	}
}

func TestReadANSIEmptyPane(t *testing.T) {
	c, f := newFake(t)
	if _, err := c.ReadANSI(context.Background(), "", 5); err == nil {
		t.Fatal("ReadANSI with empty pane: want error")
	}
	if len(f.calls) != 0 {
		t.Fatalf("calls = %v, want none", f.calls)
	}
}

func TestReadANSIRunnerError(t *testing.T) {
	c, _ := newFake(t, reply{err: fmt.Errorf("pane_not_found")})
	if _, err := c.ReadANSI(context.Background(), "w8:p1", 5); err == nil || !strings.Contains(err.Error(), "pane_not_found") {
		t.Fatalf("err = %v, want the runner error", err)
	}
}

func TestReadWithoutLines(t *testing.T) {
	c, f := newFake(t, reply{out: "x\n"})
	if _, err := c.Read(context.Background(), "w8:p1", 0); err != nil {
		t.Fatalf("Read: %v", err)
	}
	want := []string{"pane", "read", "--source", "visible", "w8:p1"}
	if !equalArgs(f.calls[0], want) {
		t.Fatalf("args = %v, want %v", f.calls[0], want)
	}
}

func TestClosePane(t *testing.T) {
	c, f := newFake(t, reply{out: singlePaneLayout}, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.ClosePane(context.Background(), "w8:p1"); err != nil {
		t.Fatalf("ClosePane: %v", err)
	}
	want := []string{"pane", "close", "w8:p1"}
	if len(f.calls) != 2 || !equalArgs(f.calls[1], want) {
		t.Fatalf("args = %v, want close call %v", f.calls, want)
	}
}

// TestErrorsPropagate checks that a Runner failure surfaces from every method
// with the operation named.
func TestErrorsPropagate(t *testing.T) {
	boom := errors.New("kaboom")
	tests := []struct {
		name string
		call func(c *Client) error
	}{
		{"NewPane", func(c *Client) error { _, err := c.NewPane(context.Background(), "/x"); return err }},
		{"RunCommand", func(c *Client) error { return c.RunCommand(context.Background(), "w8:p1", []string{"echo"}) }},
		{"Prompt", func(c *Client) error { return c.Prompt(context.Background(), "w8:p1", "hi") }},
		{"Wait", func(c *Client) error { _, err := c.Wait(context.Background(), "w8:p1", nil, time.Second); return err }},
		{"Read", func(c *Client) error { _, err := c.Read(context.Background(), "w8:p1", 5); return err }},
		{"ClosePane", func(c *Client) error { return c.ClosePane(context.Background(), "w8:p1") }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, _ := newFake(t, reply{err: boom})
			if err := tt.call(c); !errors.Is(err, boom) {
				t.Fatalf("err = %v, want kaboom", err)
			}
		})
	}
}

func TestShellQuote(t *testing.T) {
	tests := []struct{ in, want string }{
		{"", "''"},
		{"plain", "'plain'"},
		{"it's", `'it'\''s'`},
		{"a b", "'a b'"},
		{"a\nb", "'a\nb'"},
		{"$x `y` \"z\"", "'$x `y` \"z\"'"},
	}
	for _, tt := range tests {
		if got := shellQuote(tt.in); got != tt.want {
			t.Errorf("shellQuote(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// TestShellQuoteIsShellCorrect proves the quoting round-trips through a real
// POSIX shell: each hostile string comes back unchanged.
func TestShellQuoteIsShellCorrect(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	hostile := []string{
		"",
		"it's",
		`say "hi"`,
		"line1\nline2",
		"$HOME & `rm -rf /` ; echo pwned",
		"tab\there",
		"\\*?[a-z]{2}|&1>2",
	}
	for _, in := range hostile {
		out, err := exec.Command("sh", "-c", "printf %s "+shellQuote(in)).Output()
		if err != nil {
			t.Fatalf("sh rejected quoted %q: %v", in, err)
		}
		if string(out) != in {
			t.Errorf("quoted %q reached the shell as %q", in, out)
		}
	}
}

func equalArgs(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

const notFoundErr = `herdr: {"error":{"code":"agent_not_found","message":"agent target w8:p1 not found"}}`

func TestWaitRetriesWhileAgentNotFound(t *testing.T) {
	c, f := newFake(t, reply{err: errors.New(notFoundErr)}, reply{err: errors.New(notFoundErr)}, reply{out: waitReply})
	c.agentPoll = time.Millisecond
	state, err := c.Wait(context.Background(), "w8:p1", []string{"idle"}, 5*time.Second)
	if err != nil {
		t.Fatalf("Wait: %v", err)
	}
	if state != "idle" || len(f.calls) != 3 {
		t.Fatalf("state = %q after %d calls, want idle after 3", state, len(f.calls))
	}
	if !equalArgs(f.calls[0], []string{"agent", "wait", "w8:p1", "--until", "idle", "--timeout", "5000"}) {
		t.Fatalf("first call = %v, want the full timeout", f.calls[0])
	}
}

func TestWaitGivesUpWhenAgentNeverAppears(t *testing.T) {
	replies := make([]reply, 200)
	for i := range replies {
		replies[i] = reply{err: errors.New(notFoundErr)}
	}
	c, _ := newFake(t, replies...)
	c.agentPoll = 2 * time.Millisecond
	_, err := c.Wait(context.Background(), "w8:p1", nil, 30*time.Millisecond)
	if err == nil || !strings.Contains(err.Error(), "no agent detected") {
		t.Fatalf("err = %v, want no agent detected", err)
	}
}

func TestWaitDoesNotRetryOtherErrors(t *testing.T) {
	c, f := newFake(t, reply{err: errors.New("herdr: server gone")})
	c.agentPoll = time.Millisecond
	if _, err := c.Wait(context.Background(), "w8:p1", nil, time.Second); err == nil || len(f.calls) != 1 {
		t.Fatalf("err = %v after %d calls, want one failed call", err, len(f.calls))
	}
}

func TestWaitCancelledWhileAgentNotFound(t *testing.T) {
	replies := make([]reply, 50)
	for i := range replies {
		replies[i] = reply{err: errors.New(notFoundErr)}
	}
	c, _ := newFake(t, replies...)
	c.agentPoll = time.Hour
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := c.Wait(ctx, "w8:p1", nil, time.Hour); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
}

// herdr refuses a line over 1024 bytes in a pane: a long paragraph in a task
// description made the launch fail (the actor ticket of the self-build). Such an
// argument goes through a private file and reaches the command unchanged.
func TestRunCommandMovesOverLongLinesToAFile(t *testing.T) {
	testenv.TempDir(t)
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	long := strings.Repeat("word `x` $(y) \"q\" it's ", 200) // one line of about 4600 bytes
	prompt := "first line\n" + long + "\nlast line with 'quotes' and $HOME"
	argv := []string{"printf", "%s", prompt}
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", argv); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	sent := f.calls[0][3]
	if got := longestLine(sent); got > maxCommandLine {
		t.Fatalf("a line of %d bytes was sent, limit %d", got, maxCommandLine)
	}
	if strings.Contains(sent, "word `x`") {
		t.Fatalf("the long text travelled in the command line")
	}
	out, err := exec.Command("sh", "-c", sent).Output()
	if err != nil {
		t.Fatalf("running the sent command: %v", err)
	}
	if string(out) != prompt {
		t.Fatalf("the command printed %d bytes, want the %d bytes of the prompt unchanged", len(out), len(prompt))
	}
	if argv[2] != prompt {
		t.Fatalf("RunCommand changed the caller's argv")
	}
	files, _ := filepath.Glob(filepath.Join(os.TempDir(), "anjir2-prompts", "prompt-*.txt"))
	if len(files) == 0 {
		t.Fatalf("no prompt file was written")
	}
	info, err := os.Stat(files[len(files)-1])
	if err != nil || !testenv.HasPerm(info, 0o600) {
		t.Fatalf("prompt file mode = %v, %v; want 0600", info.Mode().Perm(), err)
	}
}

// Short one-line arguments without a tab or a bang still travel inline.
func TestRunCommandKeepsFittingArgumentsInline(t *testing.T) {
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", []string{"pi", "line one", "line two"}); err != nil {
		t.Fatal(err)
	}
	if got := f.calls[0][3]; got != "'pi' 'line one' 'line two'" || strings.Contains(got, "$(cat") {
		t.Fatalf("command = %q, want the plain quoted form", got)
	}
}

// Two long arguments are both moved, and a long argument next to short ones leaves them inline.
func TestRunCommandMovesEveryOverLongArgument(t *testing.T) {
	testenv.TempDir(t)
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	a, b := strings.Repeat("a", 1500), strings.Repeat("b", 1500)
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", []string{"printf", "%s|%s|%s", a, "short", b}); err != nil {
		t.Fatal(err)
	}
	sent := f.calls[0][3]
	if longestLine(sent) > maxCommandLine || !strings.Contains(sent, "'short'") {
		t.Fatalf("command = %q", sent)
	}
	out, err := exec.Command("sh", "-c", sent).Output()
	if err != nil || string(out) != a+"|short|"+b {
		t.Fatalf("printed %d bytes, %v", len(out), err)
	}
}

// A tab reaches a new pane before its shell is ready and is dropped as a
// completion key, so any argument with a tab travels through a file, and its
// trailing newlines are added back to the word.
func TestRunCommandMovesTabsToAFile(t *testing.T) {
	testenv.TempDir(t)
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	tabbed := "a\tb"
	diff := "diff --git\n\tline one\n\tline two\n\n"
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", []string{"printf", "%s|%s", tabbed, diff}); err != nil {
		t.Fatal(err)
	}
	sent := f.calls[0][3]
	if strings.Contains(sent, "\t") {
		t.Fatalf("the sent command holds a tab: %q", sent)
	}
	if !strings.Contains(sent, "'%s|%s'") {
		t.Fatalf("the format argument left the command line: %q", sent)
	}
	out, err := exec.Command("sh", "-c", sent).Output()
	if err != nil || string(out) != tabbed+"|"+diff {
		t.Fatalf("printed %q, %v; want %q", out, err, tabbed+"|"+diff)
	}
}

// A bang is expanded by an interactive shell with magic-space even inside
// single quotes, so an argument with a bang travels through a file.
func TestRunCommandMovesBangsToAFile(t *testing.T) {
	testenv.TempDir(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX form is never used on Windows")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	prompt := "first! second! done"
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", []string{"printf", "%s", prompt}); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	sent := f.calls[0][3]
	if strings.Contains(sent, "!") {
		t.Fatalf("the sent command holds a bang: %q", sent)
	}
	out, err := exec.Command("sh", "-c", sent).Output()
	if err != nil || string(out) != prompt {
		t.Fatalf("printed %q, %v; want %q", out, err, prompt)
	}
}

// Line breaks in an argument travel through a file, and their trailing ones
// are added back to the word because $(cat file) drops them.
func TestRunCommandMovesLineBreaksToAFile(t *testing.T) {
	testenv.TempDir(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX form is never used on Windows")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh not on PATH")
	}
	args := []string{"alpha\nbeta", "gamma\rdelta", "trailing\n", "crlf\r\n", "\n", "\r"}
	argv := append([]string{"printf", "%s|%s|%s|%s|%s|%s"}, args...)
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", argv); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	sent := f.calls[0][3]
	for _, word := range []string{"alpha", "beta", "gamma", "delta", "trailing", "crlf"} {
		if strings.Contains(sent, word) {
			t.Fatalf("argument text %q travelled in the command line: %q", word, sent)
		}
	}
	out, err := exec.Command("sh", "-c", sent).Output()
	if err != nil {
		t.Fatalf("running the sent command: %v", err)
	}
	if string(out) != strings.Join(args, "|") {
		t.Fatalf("printed %q, want %q", out, strings.Join(args, "|"))
	}
}

// A real interactive zsh with space bound to magic-space must receive the
// typed command unchanged; the prompt's bangs and spaces would otherwise pull
// the previous command into the line.
func TestRunCommandZshMagicSpace(t *testing.T) {
	testenv.TempDir(t)
	if runtime.GOOS == "windows" {
		t.Skip("the POSIX form is never used on Windows")
	}
	if _, err := exec.LookPath("zsh"); err != nil {
		t.Skip("zsh not on PATH")
	}
	out := filepath.Join(t.TempDir(), "out.txt")
	prompt := "first line\nsecond line!! with two bangs!! here\nthird line"
	script := `printf %s "$1" > "$0.tmp" && mv "$0.tmp" "$0"`
	c, f := newFake(t, reply{out: `{"result":{"type":"ok"}}`})
	if err := c.RunCommand(context.Background(), "w8:p1", []string{"sh", "-c", script, out, prompt}); err != nil {
		t.Fatalf("RunCommand: %v", err)
	}
	sent := f.calls[0][3]
	if strings.Contains(sent, "!") {
		t.Fatalf("the sent command holds a bang: %q", sent)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "zsh", "-f", "-c", zshDriver)
	cmd.Env = append(testenv.Env(t), "TERM=vt100", "ANJIR_SENT="+sent, "ANJIR_OUT="+out)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "zpty-unavailable") {
			t.Skip("zsh has no zsh/zpty module")
		}
		t.Fatalf("zsh driver: %v; stderr: %s", err, stderr.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("reading output: %v", err)
	}
	if string(data) != prompt {
		t.Fatalf("prompt reached zsh as %q, want %q", data, prompt)
	}
}

// zshDriver runs inside a real zsh: it starts an interactive zsh on a pty,
// binds space to magic-space, types a history entry and then the sent command.
const zshDriver = `zmodload zsh/zpty 2>/dev/null
rc=$?
if (( rc )); then print -u2 zpty-unavailable; exit $rc; fi
zpty -b p zsh -f -i || exit 3
drain() { local b; while zpty -r -t p b 2>/dev/null; do :; done }
zpty -w p 'bindkey -e; bindkey " " magic-space'
zpty -w p 'true previouscommand; : > "$ANJIR_OUT.ready"'
i=0
while (( i < 200 )) && [[ ! -e "$ANJIR_OUT.ready" ]]; do drain; sleep 0.05; (( i++ )); done
drain
zpty -w p "$ANJIR_SENT"
i=0
while (( i < 400 )); do
  drain
  [[ -e "$ANJIR_OUT" ]] && break
  sleep 0.05
  (( i++ ))
done
zpty -d p
[[ -e "$ANJIR_OUT" ]] || exit 4
`
