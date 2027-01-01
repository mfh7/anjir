package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// apiTailBytes is how much of the end of a session file LastAPIError reads.
const apiTailBytes = 256 << 10

// apiTextRunes bounds APIError.Text.
const apiTextRunes = 120

// APIError is a provider error record of a harness session: for claude a line
// of type "assistant" with isApiErrorMessage true, for pi an assistant
// message record with stopReason "error".
type APIError struct {
	// ID is the record's id; empty when the line has none.
	ID string
	// At is the record's timestamp; zero when absent or unreadable.
	At time.Time
	// Status is the provider status (0 when absent or unknown).
	Status int
	// Code is the provider code, such as usage_limit_reached; empty when
	// absent or not a string.
	Code string
	// ErrorKind is the record's error field, such as rate_limit.
	ErrorKind string
	// Transient says whether one prompt can help the error; nil when the
	// record has no answer of its own.
	Transient *bool
	// Text is the human text of the record, cut to 120 runes.
	Text string
	// LoginRefused says whether the record is a refused login, decided from
	// the whole error message and the status by loginRefused.
	LoginRefused bool
}

// LastAPIError reports whether the newest message record of the newest session
// file of the worktree cwd is a provider error, and returns it. The harness
// decides the record shape. Only the tail of the file is read. A recovered
// retry writes a normal record after the error, so that is not an error.
// Malformed lines and lines of other types are skipped. A session directory
// that does not exist, a directory without a .jsonl session file, and a file
// without a message record all give ok false with a nil error: no session yet
// is not a failure. A real read error (a directory or file that exists but
// cannot be read) is an error. A harness without a reader is an error.
func (l Locator) LastAPIError(harnessName, cwd string) (APIError, bool, error) {
	switch harnessName {
	case "claude", "pi":
	default:
		return APIError{}, false, fmt.Errorf("usage: api errors of harness %q: not supported (supported: claude, pi)", harnessName)
	}
	if cwd == "" {
		return APIError{}, false, errNoCwd
	}
	loc, err := l.resolve()
	if err != nil {
		return APIError{}, false, err
	}
	dir, err := harnesses[harnessName].sessionDir(loc, filepath.Clean(cwd))
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil // no session directory yet
	}
	if err != nil {
		return APIError{}, false, err
	}
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil
	}
	if err != nil {
		return APIError{}, false, fmt.Errorf("usage: no readable %s session directory %s: %w", harnessName, dir, err)
	}
	var newest string
	var newestTime time.Time
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return APIError{}, false, fmt.Errorf("usage: %w", err)
		}
		if newest == "" || info.ModTime().After(newestTime) {
			newest, newestTime = e.Name(), info.ModTime()
		}
	}
	if newest == "" {
		return APIError{}, false, nil // no session file yet
	}
	if harnessName == "pi" {
		return lastPiAPIErrorInFile(filepath.Join(dir, newest))
	}
	return LastAPIErrorInFile(filepath.Join(dir, newest))
}

// LastAPIErrorInFile applies the rule of LastAPIError to one claude session
// file given by its path: the newest message record of its tail is a Claude API
// error. A missing file, and a file with no message record, give ok false with
// a nil error. Any other read error is an error. LastAPIError calls it for the
// newest claude session file, so the two cannot disagree.
func LastAPIErrorInFile(path string) (APIError, bool, error) {
	tail, err := readTail(path, apiTailBytes)
	if errors.Is(err, fs.ErrNotExist) {
		return APIError{}, false, nil
	}
	if err != nil {
		return APIError{}, false, err
	}
	e, ok := newestAPIError(tail)
	return e, ok, nil
}

// Label is the short name of the error for the board and the notice: its Code,
// else its status number, else its Text cut to 80 runes and quoted, else
// "unknown".
func (e APIError) Label() string {
	switch {
	case e.Code != "":
		return e.Code
	case e.Status > 0:
		return strconv.Itoa(e.Status)
	case e.Text != "":
		return apiTextLabel(e.Text)
	}
	return "unknown"
}

// apiTextLabel is the provider's own text as a label: newlines and tabs become
// spaces, and the result is cut to 80 runes and quoted.
func apiTextLabel(s string) string {
	s = strings.NewReplacer("\n", " ", "\t", " ").Replace(s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return strconv.Quote(s)
}

// Key identifies one error record: its ID, else its timestamp in UTC. Two reads
// of the same record give the same key.
func (e APIError) Key() string {
	if e.ID != "" {
		return "id:" + e.ID
	}
	return "at:" + e.At.UTC().Format(time.RFC3339Nano)
}

// IsTransient says whether one continue prompt can help the error. It is the
// rule of the flow's apiTransient (internal/flow/apierror.go:38) and the seat
// observer's apiErrorTransient (seat/apierror.go:335), kept with the record:
// an explicit false, a usage or credit limit code, and 401 or 403 are
// non-transient even when another field says otherwise; an explicit true is
// transient; without the key a 5xx status, 529 included, is transient.
// Everything else, unknown included, is non-transient. A record whose harness
// reader classified it itself (a pi record always carries Transient) answers
// with its own table.
func (e APIError) IsTransient() bool {
	if e.Transient != nil && !*e.Transient {
		return false
	}
	switch e.Code {
	case "usage_limit_reached", "model_requires_usage_credits":
		return false
	}
	if e.Status == 401 || e.Status == 403 {
		return false
	}
	if e.Transient != nil {
		return true
	}
	return e.Status >= 500 && e.Status <= 599
}

// readTail reads the last n bytes of the file; when the file is longer, the
// partial first line is dropped.
func readTail(path string, n int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("usage: %w", err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("usage: %s is a directory", path)
	}
	start := max(info.Size()-n, 0)
	buf := make([]byte, info.Size()-start)
	if _, err := f.ReadAt(buf, start); err != nil && err != io.EOF {
		return nil, fmt.Errorf("usage: %w", err)
	}
	if start > 0 {
		if i := bytes.IndexByte(buf, '\n'); i >= 0 {
			buf = buf[i+1:]
		} else {
			buf = nil
		}
	}
	return buf, nil
}

// apiLine is the part of a session line the reader looks at; the fields whose
// type has varied between versions stay raw and are decoded tolerantly.
type apiLine struct {
	Type      string          `json:"type"`
	IsAPIErr  bool            `json:"isApiErrorMessage"`
	Status    json.RawMessage `json:"apiErrorStatus"`
	Transient *bool           `json:"apiErrorIsTransient"`
	Code      json.RawMessage `json:"apiError"`
	Error     json.RawMessage `json:"error"`
	Timestamp string          `json:"timestamp"`
	UUID      string          `json:"uuid"`
	Message   struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

// newestAPIError scans lines from the end for the newest message record and
// reports it when it is an API error.
func newestAPIError(data []byte) (APIError, bool) {
	lines := bytes.Split(data, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		raw := bytes.TrimSpace(lines[i])
		if len(raw) == 0 {
			continue
		}
		var l apiLine
		if json.Unmarshal(raw, &l) != nil {
			continue
		}
		if l.Type != "assistant" && l.Type != "user" {
			continue
		}
		if l.Type != "assistant" || !l.IsAPIErr {
			return APIError{}, false
		}
		text := firstText(l.Message.Content)
		e := APIError{
			ID:           l.UUID,
			Status:       rawInt(l.Status),
			Code:         rawString(l.Code),
			ErrorKind:    rawString(l.Error),
			Transient:    l.Transient,
			Text:         cutRunes(text, apiTextRunes),
			LoginRefused: loginRefused("claude", rawInt(l.Status), text),
		}
		if t, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil {
			e.At = t
		}
		return e, true
	}
	return APIError{}, false
}

// rawString decodes a JSON string; anything else is "".
func rawString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return s
}

// rawInt decodes a JSON number as an int; anything else is 0.
func rawInt(raw json.RawMessage) int {
	var f float64
	if json.Unmarshal(raw, &f) != nil {
		return 0
	}
	return int(f)
}

// firstText is the text of the first content block, or the content itself when
// it is a plain string.
func firstText(raw json.RawMessage) string {
	if s := rawString(raw); s != "" {
		return s
	}
	var blocks []struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) != nil || len(blocks) == 0 {
		return ""
	}
	return blocks[0].Text
}

// cutRunes cuts s to at most n runes.
func cutRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
