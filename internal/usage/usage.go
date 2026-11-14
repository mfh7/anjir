package usage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// Tokens is the token usage of the model calls in one window. Calls counts model calls, not lines.
type Tokens struct {
	Calls      int
	Input      int64
	Output     int64
	CacheRead  int64
	CacheWrite int64
}

// add sums u into t.
func (t *Tokens) add(u Tokens) {
	t.Calls += u.Calls
	t.Input += u.Input
	t.Output += u.Output
	t.CacheRead += u.CacheRead
	t.CacheWrite += u.CacheWrite
}

// Locator finds the session directories the harnesses write. Empty fields take their defaults: Home is the
// user's home directory, and ClaudeDir is $CLAUDE_CONFIG_DIR, or Home/.claude when that is unset. Tests set
// both fields to temporary directories. WriterHome is the optional Claude home of the writer pane (the ledger
// setting seat.code-writer.claude-home); when set, it is searched first for Claude sessions.
type Locator struct {
	Home       string
	ClaudeDir  string
	WriterHome string
}

// Measure sums the token usage of the model calls that harness harnessName recorded for the worktree cwd,
// with timestamps from from through to, both inclusive. A call that the harness writes on several lines
// (Claude Code writes one line per content block, each repeating the usage) counts once, by its message id
// or record id. A record without a usable timestamp counts when its file's modification time is inside the
// window; this is approximate when a file was appended to after the window ended.
//
// Harnesses without support return an error, never zeros. Measure counts every model; use MeasureSpans to
// attribute calls to one run's model.
func (l Locator) Measure(harnessName, cwd string, from, to time.Time) (Tokens, error) {
	tokens, errs := l.MeasureSpans(cwd, []Span{{Harness: harnessName, From: from, To: to}})
	return tokens[0], errs[0]
}

// resolve fills the default fields of l.
func (l Locator) resolve() (Locator, error) {
	if l.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return Locator{}, fmt.Errorf("usage: home directory: %w", err)
		}
		l.Home = home
	}
	if l.ClaudeDir == "" {
		l.ClaudeDir = os.Getenv("CLAUDE_CONFIG_DIR")
	}
	if l.ClaudeDir == "" {
		l.ClaudeDir = filepath.Join(l.Home, ".claude")
	}
	return l, nil
}

// errNoCwd is the error for a measurement without a worktree.
var errNoCwd = errors.New("usage: cwd is empty")

// record is one model call read from a session line.
type record struct {
	key    string    // identifies the call; a second record with the same key is not counted again
	model  string    // the model that made the call, as the harness file names it; may be empty
	at     time.Time // zero when the record has no usable timestamp
	tokens Tokens    // Calls is 1
}

// decoder reads one session line; ok is false for lines that are not assistant usage records.
type decoder func(line []byte) (rec record, ok bool)

// parseTime reads an RFC 3339 timestamp; it returns the zero time when s is empty or malformed.
func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}
