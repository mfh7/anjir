// Package ctxmeter measures how full a Claude Code session's context is, from
// the session's transcript file. It reads that file and nothing else: no herdr,
// no ledger, no process.
package ctxmeter

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Sentinel errors. Callers test them with errors.Is.
var (
	// ErrNoTranscript means the transcript file does not exist.
	ErrNoTranscript = errors.New("ctxmeter: no transcript")
	// ErrUnreadable means the transcript cannot be read, or holds a complete
	// line that is not valid JSON.
	ErrUnreadable = errors.New("ctxmeter: transcript unreadable")
	// ErrNoUsage means the transcript holds no record that carries usage.
	ErrNoUsage = errors.New("ctxmeter: no usage record")
	// ErrUnknownWindow means the model's context window is not known and no
	// override was given.
	ErrUnknownWindow = errors.New("ctxmeter: unknown context window")
)

// maxLine is the longest line LastUsage reads. A longer line is skipped, not an
// error: it is a record too large to parse here, and a later record still counts.
const maxLine = 16 << 20

var sessionIDRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// knownWindows holds the context window of each model whose window is known.
// The table holds only models whose window is known; an unknown model needs the
// override.
var knownWindows = map[string]int{
	"claude-opus-5-5": 1000000,
}

// EncodeCwd returns the name Claude Code gives the project folder of cwd: every
// character outside [A-Za-z0-9] becomes "-", so a non-ASCII rune becomes one "-".
func EncodeCwd(cwd string) string {
	var b strings.Builder
	for _, r := range cwd {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	return b.String()
}

// TranscriptPath returns the transcript file of a session: under claudeHome,
// in the project folder of cwd. cwd is resolved with filepath.EvalSymlinks when
// that works. sessionID must be 1 to 64 letters, digits or hyphens, so the path
// can never leave the project folder.
func TranscriptPath(claudeHome, cwd, sessionID string) (string, error) {
	if claudeHome == "" {
		return "", errors.New("transcript path: empty claude home")
	}
	if !filepath.IsAbs(cwd) {
		return "", fmt.Errorf("transcript path: cwd %q is not absolute", cwd)
	}
	if !sessionIDRe.MatchString(sessionID) {
		return "", fmt.Errorf("transcript path: bad session id %q", sessionID)
	}
	resolved, err := filepath.EvalSymlinks(cwd)
	if err != nil {
		resolved = filepath.Clean(cwd)
	}
	return filepath.Join(claudeHome, "projects", EncodeCwd(resolved), sessionID+".jsonl"), nil
}

// Usage is the token count of the last qualifying assistant record: Used is the
// input, cache-creation and cache-read tokens together; Model is its model
// ("" when the record names none).
type Usage struct {
	Used  int
	Model string
}

// LastUsage streams the transcript at path and returns the usage of its last
// qualifying record. A record qualifies when it is an assistant record that is
// not a sidechain and not an API error, whose message has a usage object, and
// whose model, if it is a string, does not start with "<". A record with a usage
// field that is not a non-negative whole number does not qualify.
//
// A line that is not valid JSON is ErrUnreadable. The last line without a
// trailing newline is the record Claude Code is still writing, and it is ignored.
func LastUsage(path string) (Usage, error) {
	var last Usage
	found := false
	err := eachRecord(path, func(data []byte) {
		if u, ok := usageOf(data); ok {
			last = u
			found = true
		}
	})
	if err != nil {
		return Usage{}, err
	}
	if !found {
		return Usage{}, fmt.Errorf("%w: %s", ErrNoUsage, path)
	}
	return last, nil
}

// eachRecord streams the transcript at path and calls visit with each complete
// line that is not blank and not too long, in file order. The data is valid
// JSON. A missing file is ErrNoTranscript; any other read failure, or a
// complete line that is not valid JSON, is ErrUnreadable. The last line without
// a trailing newline is the record Claude Code is still writing: it is skipped.
func eachRecord(path string, visit func(data []byte)) error {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("%w: %s", ErrNoTranscript, path)
		}
		return fmt.Errorf("%w: %v", ErrUnreadable, err)
	}
	defer f.Close()

	r := bufio.NewReaderSize(f, 64<<10)
	for lineNo := 1; ; lineNo++ {
		ln, err := nextLine(r)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: %s line %d: %v", ErrUnreadable, path, lineNo, err)
		}
		if !ln.complete {
			return nil // the record still being written; it is the last line
		}
		if ln.tooLong || len(bytes.TrimSpace(ln.data)) == 0 {
			continue
		}
		if !json.Valid(ln.data) {
			return fmt.Errorf("%w: %s line %d: not JSON", ErrUnreadable, path, lineNo)
		}
		visit(ln.data)
	}
}

// rawLine is one line of a transcript without its newline.
type rawLine struct {
	data     []byte
	complete bool // false for a last line with no trailing newline
	tooLong  bool // the line is longer than maxLine; data is dropped
}

// nextLine reads the next line of r. It returns io.EOF when r has no bytes left.
func nextLine(r *bufio.Reader) (rawLine, error) {
	var out rawLine
	n := 0
	for {
		chunk, err := r.ReadSlice('\n')
		n += len(chunk)
		if !out.tooLong {
			if len(out.data)+len(chunk) > maxLine {
				out.tooLong = true
				out.data = nil
			} else {
				out.data = append(out.data, chunk...)
			}
		}
		switch {
		case err == nil:
			out.complete = true
			out.data = bytes.TrimSuffix(out.data, []byte("\n"))
			out.data = bytes.TrimSuffix(out.data, []byte("\r"))
			return out, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if n == 0 {
				return rawLine{}, io.EOF
			}
			return out, nil
		default:
			return rawLine{}, err
		}
	}
}

// usageOf reads one valid JSON line and returns its usage when it qualifies.
func usageOf(data []byte) (Usage, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(data, &top) != nil {
		return Usage{}, false // valid JSON, but not an object: not a record
	}
	if t, _ := rawString(top["type"]); t != "assistant" {
		return Usage{}, false
	}
	if rawTrue(top["isSidechain"]) || rawTrue(top["isApiErrorMessage"]) {
		return Usage{}, false
	}
	msg, ok := rawObject(top["message"])
	if !ok {
		return Usage{}, false
	}
	usage, ok := rawObject(msg["usage"])
	if !ok {
		return Usage{}, false
	}
	model := ""
	if m, isString := rawString(msg["model"]); isString {
		if strings.HasPrefix(m, "<") {
			return Usage{}, false
		}
		model = m
	}
	total := 0
	for _, key := range []string{"input_tokens", "cache_creation_input_tokens", "cache_read_input_tokens"} {
		n, ok := rawTokens(usage[key])
		if !ok || n > math.MaxInt-total {
			return Usage{}, false
		}
		total += n
	}
	return Usage{Used: total, Model: model}, true
}

// rawString returns the string a raw JSON value holds, if it holds one.
func rawString(raw json.RawMessage) (string, bool) {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return "", false
	}
	return s, true
}

// rawTrue reports whether a raw JSON value is exactly true.
func rawTrue(raw json.RawMessage) bool {
	var b bool
	return json.Unmarshal(raw, &b) == nil && b
}

// rawObject returns the object a raw JSON value holds, if it holds one.
func rawObject(raw json.RawMessage) (map[string]json.RawMessage, bool) {
	var m map[string]json.RawMessage
	if json.Unmarshal(raw, &m) != nil || m == nil {
		return nil, false
	}
	return m, true
}

// rawTokens reads a token count: a missing field (nil) counts 0; anything that
// is not a non-negative whole number that fits an int is not usable.
func rawTokens(raw json.RawMessage) (int, bool) {
	if raw == nil {
		return 0, true
	}
	s := string(bytes.TrimSpace(raw))
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.ParseInt(s, 10, 0)
	if err != nil {
		return 0, false
	}
	return int(n), true
}

// Window returns the context window of model in tokens. A positive override
// wins; otherwise the package table answers; otherwise the window is unknown
// and ok is false.
func Window(model string, override int) (int, bool) {
	if override > 0 {
		return override, true
	}
	if w, ok := knownWindows[model]; ok {
		return w, true
	}
	return 0, false
}

// Percent returns used as a percentage of window. A window of 0 or less gives 0.
func Percent(used, window int) float64 {
	if window <= 0 {
		return 0
	}
	return float64(used) * 100 / float64(window)
}

// Result is one measurement of a session's context.
type Result struct {
	Used    int
	Window  int
	Model   string
	Percent float64
}

// Measure reads the transcript at path and returns how full its context is.
// When the model's window is unknown and overrideWindow is 0, it returns the
// Used and Model it read with ErrUnknownWindow.
func Measure(path string, overrideWindow int) (Result, error) {
	u, err := LastUsage(path)
	if err != nil {
		return Result{}, err
	}
	res := Result{Used: u.Used, Model: u.Model}
	w, ok := Window(u.Model, overrideWindow)
	if !ok {
		return res, fmt.Errorf("%w: model %q", ErrUnknownWindow, u.Model)
	}
	res.Window = w
	res.Percent = Percent(u.Used, w)
	return res, nil
}
