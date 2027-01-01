package engine

import (
	"bytes"
	"encoding/json"
	"errors"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// Parse turns a body into the windows p maps, in body order for list, key
// order for keys and table order for window. A JSON syntax error is returned
// as it is; every other mismatch wraps httpget.ErrShape. A shape error on a
// body whose top-level "code" is safe carries that code.
func Parse(p provtable.Provider, body []byte) ([]Window, error) {
	ws, err := parse(p, body)
	return ws, withShapeCode(body, err)
}

// shapeCodeError carries a provider's short code beside a shape error. Its
// text and the error it unwraps to are the shape error's own, so Reason,
// launch warnings, --seats and every errors.Is check stay as they are.
type shapeCodeError struct {
	err  error
	code string
}

func (e *shapeCodeError) Error() string { return e.err.Error() }
func (e *shapeCodeError) Unwrap() error { return e.err }

// ShapeCode returns the provider's short code carried by a shape error of
// Parse, "" when the error carries none.
func ShapeCode(err error) string {
	var ce *shapeCodeError
	if errors.As(err, &ce) {
		return ce.code
	}
	return ""
}

// withShapeCode wraps a shape error with the code of a JSON object body, so
// the caller can show it where a person looks up the cause. Any other error
// and any body without a safe code pass through unchanged.
func withShapeCode(body []byte, err error) error {
	if err == nil || !errors.Is(err, httpget.ErrShape) {
		return err
	}
	code := bodyCode(body)
	if code == "" {
		return err
	}
	return &shapeCodeError{err: err, code: code}
}

// bodyCode is the top-level "code" of a JSON object body when it is a number's
// raw text or a string of 1 to 32 ASCII letters, digits, '_', '-' or '.', else
// "". No other field of the body is read.
func bodyCode(body []byte) string {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		return ""
	}
	raw, ok := top["code"]
	if !ok {
		return ""
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	switch {
	case raw[0] == '"':
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return ""
		}
		if !validCode(s) {
			return ""
		}
		return s
	case raw[0] == '-' || (raw[0] >= '0' && raw[0] <= '9'):
		if !validCode(string(raw)) {
			return ""
		}
		return string(raw)
	default:
		return ""
	}
}

// validCode reports whether s is 1 to 32 ASCII letters, digits, '_', '-' or
// '.'.
func validCode(s string) bool {
	if len(s) < 1 || len(s) > 32 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case c == '_', c == '-', c == '.':
		default:
			return false
		}
	}
	return true
}
