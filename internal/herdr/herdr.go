package herdr

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mfh7/anjir/v2/internal/proc"
)

// Runner executes the herdr binary and returns its standard output. The real
// implementation is CLIRunner; tests use a fake.
type Runner interface {
	Run(ctx context.Context, args ...string) (stdout string, err error)
}

// Client talks to herdr through a Runner. It is safe for concurrent use.
type Client struct {
	r Runner
	// form chooses the shell line RunCommand types; New sets it from the
	// system, and tests set it to cover both forms on either system.
	form runForm
	// lister lists the machine's processes when the Windows form looks below a
	// pane's shell; New sets it to proc.List with proc.ExecRunner, and tests
	// give their own list so they run on every system.
	lister func(ctx context.Context) ([]proc.Proc, error)
	// agentPoll is how long Wait sleeps before asking again while herdr does
	// not know the agent yet.
	agentPoll time.Duration
	// WorkerColumn is the anchor pane id whose column receives the worker
	// panes: NewPane splits it right once to open the column, then always
	// splits the last pane of that column down. Empty means today's
	// behaviour: split the pane that has focus.
	WorkerColumn string
	// TopPane is an optional pane id at the top of the worker column (for
	// example a board) whose height TopPaneMinRows keeps.
	TopPane string
	// TopPaneMinRows is the least height of TopPane when it is the first pane
	// of its column; zero means no floor.
	TopPaneMinRows int
	// MinManagerCols is the minimum width of the manager (anchor) column
	// after a split; NewPane resizes the root vertical split until the
	// column is at least this wide.
	MinManagerCols int
	// StackPane is the seat pane that belongs under the anchor, the manager:
	// after the split that opens the worker column, NewPane and newBoardPane
	// stack it there, so the workers and the board keep the column to
	// themselves. Empty means no stacking.
	StackPane string
	// StackCheck reports whether a pane may be moved or anchor a move; a
	// column stack asks it of WorkerColumn and StackPane. A nil check, or one
	// that refuses either pane, leaves the pane where it is.
	StackCheck func(ctx context.Context, pane string) error
	// StackMoved is called after a column stack gave StackPane a new id, with
	// the id that was moved and the id it has now; the client has already set
	// StackPane to the new id. Nil means nobody stores the new id.
	StackMoved func(movedID, newID string)
	// StackTimeout bounds one stack; zero means DefaultStackBound.
	StackTimeout time.Duration
	// PaneEnv holds the NAME=value entries NewPane passes to herdr with
	// --env, in the order given.
	PaneEnv []string
	// Socket is the herdr socket path for the event stream: a unix socket on
	// macOS and Linux, a named pipe on Windows. Empty means $HERDR_SOCKET_PATH,
	// then ~/.config/herdr/herdr.sock on macOS and Linux, or
	// <config dir>\herdr.sock on Windows.
	Socket string
	// sleeper waits between reconnects; tests replace it to record the
	// backoff without waiting.
	sleeper func(ctx context.Context, d time.Duration) bool
	// dial replaces the real socket dial when a test sets it on its own
	// client; nil means the guarded real unix dial. It is a field, not a
	// package variable, so a subscription goroutine that outlives its test
	// reads its own client and never a value the test has restored.
	dialConn dialFunc
	// dropped counts events dropped for a slow consumer or a malformed line.
	dropped atomic.Int64
}

// DefaultMinManagerCols is the default minimum width of the manager column.
const DefaultMinManagerCols = 60

// New returns a Client that calls herdr through r.
func New(r Runner) *Client {
	return &Client{
		r:              r,
		form:           systemRunForm(),
		lister:         func(ctx context.Context) ([]proc.Proc, error) { return proc.List(ctx, proc.ExecRunner) },
		agentPoll:      time.Second,
		MinManagerCols: DefaultMinManagerCols,
	}
}

// noShellUpdate keeps oh-my-zsh from asking "Would you like to update? [Y/n]"
// in a new pane: the question takes the typed launch line, and the agent never
// starts. A shell without oh-my-zsh ignores the variable; a zsh that sets its
// ':omz:update' mode itself overrides it.
const noShellUpdate = "DISABLE_AUTO_UPDATE=true"

func (c *Client) appendPaneEnv(args []string) []string {
	for _, entry := range c.PaneEnv {
		args = append(args, "--env", entry)
	}
	return args
}

func (c *Client) paneEnvArgs() []string {
	return c.appendPaneEnv(nil)
}

// NewPane creates a pane with the given working directory and returns its ID.
// It splits the current pane; when there is nothing to split (for example in
// a headless run) it falls back to a new tab in the current workspace. The
// layout steps after the split are best effort.
func (c *Client) NewPane(ctx context.Context, cwd string) (string, error) {
	target, direction := c.splitTarget(ctx)
	args := []string{"pane", "split"}
	if target == "" {
		args = append(args, "--current")
	} else {
		args = append(args, "--pane", target)
	}
	args = append(args, "--direction", direction, "--ratio", "0.5",
		"--cwd", cwd, "--env", noShellUpdate)
	args = c.appendPaneEnv(args)
	args = append(args, "--no-focus")
	out, splitErr := c.r.Run(ctx, args...)
	if splitErr == nil {
		id, err := paneIDFromReply(out)
		if err != nil {
			return "", fmt.Errorf("pane split: %v", err)
		}
		// Layout is best effort; a race with another pane must not hide this one.
		_ = c.Rebalance(ctx, id)
		_ = c.widenManager(ctx)
		c.stackColumnIfColumnOpened(ctx, target, direction)
		return id, nil
	}
	tabArgs := append([]string{"tab", "create", "--cwd", cwd, "--env", noShellUpdate}, c.paneEnvArgs()...)
	tabArgs = append(tabArgs, "--no-focus")
	out, tabErr := c.r.Run(ctx, tabArgs...)
	if tabErr != nil {
		return "", fmt.Errorf("pane split and tab create both failed: %w", errors.Join(splitErr, tabErr))
	}
	id, err := paneIDFromReply(out)
	if err != nil {
		return "", fmt.Errorf("tab create: %v", err)
	}
	_ = c.Rebalance(ctx, id)
	return id, nil
}

// maxCommandLine is the longest line RunCommand sends to a pane. The terminal
// of a pane is in canonical mode, which holds 1024 bytes per line, and herdr
// refuses longer input ("pane_send_failed"); the limit leaves room for the
// quotes and the shell prompt.
const maxCommandLine = 900

// RunCommand starts argv as a shell command in the pane. On macOS and Linux
// each element is quoted as a single POSIX shell word, so prompts with quotes
// and dollar signs reach the command unchanged. An argument with a tab, a
// line break or a bang goes through a private file instead, and the command
// reads it back with $(cat file), which gives the shell the same bytes on a
// short line. A tab is dropped when the pane gets the command before its shell
// is ready (the shell takes it as its completion key). A bang is expanded by
// an interactive shell such as oh-my-zsh, which binds space to magic-space,
// even inside single quotes. A line break would let the rest of a prompt run as
// commands if quoting broke for another cause. A line of the command over
// maxCommandLine (a task description with a long paragraph) goes the same way.
// On Windows the command goes into a PowerShell script and the pane gets one
// launcher line; see winline.go.
func (c *Client) RunCommand(ctx context.Context, pane string, argv []string) error {
	if pane == "" {
		return fmt.Errorf("pane run: empty pane")
	}
	if len(argv) == 0 {
		return fmt.Errorf("pane run: empty command")
	}
	if c.form == runFormWindows {
		return c.runCommandWindows(ctx, pane, argv)
	}
	words := make([]string, len(argv))
	for i, a := range argv {
		words[i] = shellQuote(a)
	}
	cmd := strings.Join(words, " ")
	pending := append([]string(nil), argv...) // the caller keeps argv; this copy marks what moved
	for slices.ContainsFunc(pending, needsPromptFile) || longestLine(cmd) > maxCommandLine {
		i := slices.IndexFunc(pending, needsPromptFile)
		if i < 0 {
			i = longestArg(words, pending)
		}
		if i < 0 {
			return fmt.Errorf("pane run: the command has a line over %d bytes that cannot be moved to a file", maxCommandLine)
		}
		path, err := writePromptFile(pending[i])
		if err != nil {
			return fmt.Errorf("pane run: %w", err)
		}
		words[i] = `"$(cat ` + shellQuote(path) + `)"`
		if trimmed := strings.TrimRight(pending[i], "\n"); len(trimmed) < len(pending[i]) {
			words[i] += shellQuote(pending[i][len(trimmed):])
		}
		pending[i] = "" // handled: never picked again
		cmd = strings.Join(words, " ")
	}
	_, err := c.r.Run(ctx, "pane", "run", pane, cmd)
	if err != nil {
		return fmt.Errorf("pane run: %w", err)
	}
	return nil
}

// needsPromptFile reports whether an argument must travel through a prompt
// file: a tab, a line break or a bang cannot go into the typed line.
func needsPromptFile(s string) bool {
	return strings.ContainsAny(s, "\t\n\r!")
}

// longestLine is the byte length of the longest line of s.
func longestLine(s string) int {
	longest := 0
	for line := range strings.SplitSeq(s, "\n") {
		longest = max(longest, len(line))
	}
	return longest
}

// longestArg returns the index of the argument whose quoted word has the
// longest line, among those not moved to a file yet, or -1 when none is left
// with a line longer than a few bytes.
func longestArg(words, argv []string) int {
	best, bestLen := -1, 40
	for i, w := range words {
		if argv[i] == "" {
			continue
		}
		if l := longestLine(w); l > bestLen {
			best, bestLen = i, l
		}
	}
	return best
}

// writePromptFile stores text in a private file under the temp directory and
// returns its path. Files older than a day are removed on the way.
func writePromptFile(text string) (string, error) {
	return writePrivateFile("prompt-*.txt", text, "prompt")
}

// writePrivateFile stores text in a private file named by pattern under the
// temp directory and returns its path. Files older than a day are removed on
// the way.
func writePrivateFile(pattern, text, kind string) (string, error) {
	dir := filepath.Join(os.TempDir(), "anjir2-prompts")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s directory: %w", kind, err)
	}
	if entries, err := os.ReadDir(dir); err == nil {
		for _, e := range entries {
			if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 24*time.Hour {
				_ = os.Remove(filepath.Join(dir, e.Name()))
			}
		}
	}
	f, err := os.CreateTemp(dir, pattern)
	if err != nil {
		return "", fmt.Errorf("create %s file: %w", kind, err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		return "", fmt.Errorf("write %s file: %w", kind, err)
	}
	return f.Name(), nil
}

// Prompt submits text as a follow-up prompt to the agent in the pane.
func (c *Client) Prompt(ctx context.Context, pane, text string) error {
	if pane == "" {
		return fmt.Errorf("agent prompt: empty pane")
	}
	_, err := c.r.Run(ctx, "agent", "prompt", pane, text)
	if err != nil {
		return fmt.Errorf("agent prompt: %w", markBlocked(err))
	}
	return nil
}

// ShowNotification shows a desktop notification using herdr CLI.
// An empty title returns an error without running anything.
func (c *Client) ShowNotification(ctx context.Context, title, body string) error {
	if title == "" {
		return fmt.Errorf("notification: empty title")
	}
	_, err := c.r.Run(ctx, "notification", "show", title, "--body", body, "--sound", "request")
	if err != nil {
		return fmt.Errorf("notification show: %w", err)
	}
	return nil
}

// Interrupt sends Escape to the agent in the pane. Both pi and Claude Code
// stop the running tool call on Escape and wait for the next prompt.
func (c *Client) Interrupt(ctx context.Context, pane string) error {
	if pane == "" {
		return fmt.Errorf("agent interrupt: empty pane")
	}
	if _, err := c.r.Run(ctx, "agent", "send-keys", pane, "esc"); err != nil {
		return fmt.Errorf("agent interrupt: %w", err)
	}
	return nil
}

// SendKeys sends keys to the pane. Each key is one of: a printable character,
// or a special key name such as "enter", "esc", "tab", "up", "down", "left",
// "right", "backspace", "delete", "home", "end", "pageup", "pagedown".
func (c *Client) SendKeys(ctx context.Context, pane string, keys ...string) error {
	if pane == "" {
		return fmt.Errorf("pane send-keys: empty pane")
	}
	if len(keys) == 0 {
		return fmt.Errorf("pane send-keys: empty keys")
	}
	args := []string{"agent", "send-keys", pane}
	args = append(args, keys...)
	if _, err := c.r.Run(ctx, args...); err != nil {
		return fmt.Errorf("pane send-keys: %w", err)
	}
	return nil
}

// Wait blocks until the agent in the pane reaches one of states (idle,
// working, blocked, done, unknown) and returns the reached state. When states
// is empty, herdr waits for idle, done or blocked. When timeout is positive,
// Wait gives up after that long and returns an error; ctx still cancels the
// call at any time.
//
// herdr answers agent_not_found at once, without waiting, while it has not
// detected an agent in the pane yet (a freshly launched agent takes about a
// second). Wait treats that as "not yet" and asks again until the timeout.
func (c *Client) Wait(ctx context.Context, pane string, states []string, timeout time.Duration) (string, error) {
	if pane == "" {
		return "", fmt.Errorf("agent wait: empty pane")
	}
	start := time.Now()
	left := timeout
	for {
		args := []string{"agent", "wait", pane}
		for _, s := range states {
			args = append(args, "--until", s)
		}
		if left > 0 {
			args = append(args, "--timeout", strconv.FormatInt(left.Milliseconds(), 10))
		}
		out, err := c.r.Run(ctx, args...)
		if err == nil {
			state, perr := agentStatusFromReply(out)
			if perr != nil {
				return "", fmt.Errorf("agent wait: %v", perr)
			}
			return state, nil
		}
		if !strings.Contains(err.Error(), "agent_not_found") {
			return "", fmt.Errorf("agent wait: %w", err)
		}
		if timeout > 0 {
			if left = timeout - time.Since(start); left <= 0 {
				return "", fmt.Errorf("agent wait: no agent detected in %s within %s: %w", pane, timeout, err)
			}
		}
		select {
		case <-ctx.Done():
			return "", fmt.Errorf("agent wait: %w", ctx.Err())
		case <-time.After(c.agentPoll):
		}
	}
}

// Read returns the last lines of what is on the pane's screen now.
func (c *Client) Read(ctx context.Context, pane string, lines int) (string, error) {
	if pane == "" {
		return "", fmt.Errorf("pane read: empty pane")
	}
	args := []string{"pane", "read", "--source", "visible"}
	if lines > 0 {
		args = append(args, "--lines", strconv.Itoa(lines))
	}
	args = append(args, pane)
	out, err := c.r.Run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("pane read: %w", err)
	}
	return strings.TrimRight(out, "\n"), nil
}

// ReadANSI returns the visible screen of the pane with its escape sequences
// kept (herdr pane read --format ansi). lines <= 0 omits --lines. Only the
// trailing newlines are trimmed; the text is returned unchanged otherwise.
func (c *Client) ReadANSI(ctx context.Context, pane string, lines int) (string, error) {
	if pane == "" {
		return "", fmt.Errorf("pane read ansi: empty pane")
	}
	args := []string{"pane", "read", "--format", "ansi", "--source", "visible"}
	if lines > 0 {
		args = append(args, "--lines", strconv.Itoa(lines))
	}
	args = append(args, pane)
	out, err := c.r.Run(ctx, args...)
	if err != nil {
		return "", fmt.Errorf("pane read ansi: %w", err)
	}
	return strings.TrimRight(out, "\n"), nil
}

// ClosePane closes the pane. Closing the last pane of a tab closes the tab.
// The rebalance after the close is best effort: its error is dropped.
func (c *Client) ClosePane(ctx context.Context, pane string) error {
	if pane == "" {
		return fmt.Errorf("pane close: empty pane")
	}
	l, layoutErr := c.readLayout(ctx, pane)
	var neighbor string
	if layoutErr == nil {
		for _, p := range l.Panes {
			if p.ID != pane && p.Rect.X == l.Pane(pane).Rect.X && p.Rect.Width == l.Pane(pane).Rect.Width {
				neighbor = p.ID
				break
			}
		}
	}
	_, err := c.r.Run(ctx, "pane", "close", pane)
	if err != nil {
		return fmt.Errorf("pane close: %w", err)
	}
	if neighbor != "" {
		_ = c.Rebalance(ctx, neighbor)
	}
	return nil
}

// Rename sets the label of the pane through herdr pane rename. The label goes
// as one argument, so herdr stores it as the exact text given. An empty pane
// or label is an error and runs nothing.
func (c *Client) Rename(ctx context.Context, pane, label string) error {
	if pane == "" {
		return fmt.Errorf("pane rename: empty pane")
	}
	if label == "" {
		return fmt.Errorf("pane rename: empty label")
	}
	if _, err := c.r.Run(ctx, "pane", "rename", pane, label); err != nil {
		return fmt.Errorf("pane rename: %w", err)
	}
	return nil
}

// paneReply is the subset of herdr's pane JSON that the client reads. Both
// pane split (result.pane) and tab create (result.root_pane) are accepted.
type paneReply struct {
	Result struct {
		Pane     paneRef `json:"pane"`
		RootPane paneRef `json:"root_pane"`
	} `json:"result"`
}

type paneRef struct {
	PaneID string `json:"pane_id"`
	TabID  string `json:"tab_id"`
}

// paneIDFromReply extracts the new pane ID from a split or tab create reply.
func paneIDFromReply(out string) (string, error) {
	var r paneReply
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return "", fmt.Errorf("cannot parse herdr reply: %v", err)
	}
	if id := r.Result.Pane.PaneID; id != "" {
		return id, nil
	}
	if id := r.Result.RootPane.PaneID; id != "" {
		return id, nil
	}
	return "", fmt.Errorf("herdr reply has no pane_id")
}

// agentReply is the subset of herdr's agent JSON that the client reads.
type agentReply struct {
	Result struct {
		Agent struct {
			Status string `json:"agent_status"`
		} `json:"agent"`
	} `json:"result"`
}

// agentStatusFromReply extracts the agent state from an agent wait reply.
func agentStatusFromReply(out string) (string, error) {
	var r agentReply
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		return "", fmt.Errorf("cannot parse herdr reply: %v", err)
	}
	if r.Result.Agent.Status == "" {
		return "", fmt.Errorf("herdr reply has no agent_status")
	}
	return r.Result.Agent.Status, nil
}

// shellQuote quotes s as one POSIX shell word. Inside single quotes every
// character is literal; a single quote is written as: close the quote, a
// backslash, a quote, then reopen the quote.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
