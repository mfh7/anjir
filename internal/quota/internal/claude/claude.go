// Package claude reads the Anthropic plan quota the way v1 does: one GET of the
// Claude Code usage endpoint with the login token, then the rows of v1's
// claude_rows. The endpoint is undocumented (v1 CLAUDE_USAGE_URL: "from the CLI
// binary; undocumented"), so a changed shape is a parse failure, not a crash.
package claude

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// URL is the Anthropic usage endpoint (v1 CLAUDE_USAGE_URL).
const URL = "https://api.anthropic.com/api/oauth/usage"

// Window is one Claude quota window.
type Window struct {
	Name    string
	UsedPct float64
	Resets  time.Time
}

// machineWindows is the window key order and naming of v1's
// CLAUDE_MACHINE_WINDOWS: the 5h window comes first whatever the JSON order.
var machineWindows = []struct{ key, name string }{
	{"five_hour", "5h"},
	{"seven_day", "1wk"},
}

// Read fetches and parses the Claude usage. It sends the token as the one
// Bearer header v1 sends (claude_usage_data) and never refreshes it: a 401 is
// the *httpget.StatusError it is.
func Read(ctx context.Context, c *http.Client, url, token string) ([]Window, error) {
	body, err := httpget.Get(ctx, c, url, "Authorization", "Bearer "+token)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

// Parse turns a usage body into its windows in the v1 machine order.
func Parse(body []byte) ([]Window, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		if isSyntaxError(err) {
			return nil, err
		}
		return nil, shapeError("claude usage returned no object")
	}
	if top == nil {
		return nil, shapeError("claude usage returned no object")
	}
	out := make([]Window, 0, len(machineWindows))
	for _, mw := range machineWindows {
		raw, ok := top[mw.key]
		if !ok {
			continue
		}
		w, err := parseWindow(raw, mw.name)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return nil, shapeError("no claude usage windows")
	}
	return out, nil
}

// parseWindow reads one window. A present value that is not an object fails the
// read, as v1 does.
func parseWindow(raw json.RawMessage, name string) (Window, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		if err != nil && isSyntaxError(err) {
			return Window{}, err
		}
		return Window{}, shapeError("claude usage window is not an object")
	}
	pct, err := usedPercent(fields["utilization"])
	if err != nil {
		return Window{}, err
	}
	resets, err := resetAt(fields["resets_at"])
	if err != nil {
		return Window{}, err
	}
	return Window{Name: name, UsedPct: pct, Resets: resets}, nil
}

// usedPercent returns the one required measurement, never a fabricated zero: a
// JSON number only, as v1's required_measurement.
func usedPercent(raw json.RawMessage) (float64, error) {
	if len(raw) == 0 {
		return 0, shapeError("claude utilization is missing")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, shapeError("claude utilization is not a finite number")
	}
	switch x := v.(type) {
	case nil, bool:
		return 0, shapeError("claude utilization is missing")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, shapeError("claude utilization is not a finite number")
		}
		return x, nil
	default:
		return 0, shapeError("claude utilization is not a finite number")
	}
}

// resetAt turns resets_at into a time. v1 skips a falsy value, so absent, null,
// "", false and 0 mean no reset time; a string is cut to whole seconds, as
// v1's checked_epoch does; anything else is a parse failure.
func resetAt(raw json.RawMessage) (time.Time, error) {
	if len(raw) == 0 {
		return time.Time{}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return time.Time{}, shapeError("claude resets_at is not a timestamp")
	}
	switch x := v.(type) {
	case nil:
		return time.Time{}, nil
	case string:
		if x == "" {
			return time.Time{}, nil
		}
		t, err := time.Parse(time.RFC3339Nano, x)
		if err != nil {
			return time.Time{}, shapeError("claude resets_at is not a timestamp")
		}
		// The year check runs on UTC, so an offset that moves the time past a
		// year end is caught too.
		if u := t.UTC(); u.Year() < 1 || u.Year() > 9999 {
			return time.Time{}, shapeError("timestamp is not representable")
		}
		return time.Unix(t.Unix(), 0).UTC(), nil
	case json.Number:
		// The literal is kept, so a nonzero number that underflows a float
		// (1e-999) is not read as zero.
		if isZeroNumber(string(x)) {
			return time.Time{}, nil
		}
		return time.Time{}, shapeError("claude resets_at is not a timestamp")
	case bool:
		if !x {
			return time.Time{}, nil
		}
		return time.Time{}, shapeError("claude resets_at is not a timestamp")
	default:
		return time.Time{}, shapeError("claude resets_at is not a timestamp")
	}
}

// isZeroNumber reports a JSON number literal with a zero mantissa (0, 0.0,
// -0, 0e5), the only numbers v1's falsy check skips.
func isZeroNumber(lit string) bool {
	mantissa := lit
	if i := strings.IndexAny(mantissa, "eE"); i >= 0 {
		mantissa = mantissa[:i]
	}
	for _, r := range mantissa {
		if r >= '1' && r <= '9' {
			return false
		}
	}
	return true
}

func shapeError(msg string) error {
	return fmt.Errorf("%s: %w", msg, httpget.ErrShape)
}

func isSyntaxError(err error) bool {
	var se *json.SyntaxError
	return errors.As(err, &se)
}
