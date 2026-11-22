// Package kenari reads the kenari quota endpoint the way v1 does.
package kenari

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
)

// URL is the kenari quota endpoint (v1 fetch_kenari).
const URL = "https://kenari.id/v1/account/quota"

// Window is one kenari quota window.
type Window struct {
	Name        string
	UsedPct     float64
	RemainingRp int64
	Resets      time.Time
}

// Read fetches and parses the kenari quota. The key goes in the header v1 uses,
// "authorization: Bearer <key>", and nowhere else.
func Read(ctx context.Context, c *http.Client, url, key string) ([]Window, error) {
	body, err := httpget.Get(ctx, c, url, "authorization", "Bearer "+key)
	if err != nil {
		return nil, err
	}
	return Parse(body)
}

// Parse turns a kenari quota body into its windows, sorted by JSON key so the
// order is fixed.
func Parse(body []byte) ([]Window, error) {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil {
		if isSyntaxError(err) {
			return nil, err
		}
		return nil, shapeError("kenari quota response is not an object")
	}
	if top == nil {
		return nil, shapeError("kenari quota response is not an object")
	}
	var plan map[string]json.RawMessage
	if err := objectAt(top, "plan", &plan); err != nil {
		return nil, err
	}
	var windows map[string]json.RawMessage
	if err := objectAt(plan, "windows", &windows); err != nil {
		return nil, err
	}
	if len(windows) == 0 {
		return nil, shapeError("no kenari quota windows in response")
	}
	keys := make([]string, 0, len(windows))
	for k := range windows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]Window, 0, len(keys))
	for _, k := range keys {
		w, err := parseWindow(k, windows[k])
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, nil
}

// parseWindow reads one window object under its JSON key.
func parseWindow(key string, raw json.RawMessage) (Window, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		if err != nil && isSyntaxError(err) {
			return Window{}, err
		}
		return Window{}, shapeError("kenari quota window is not an object")
	}
	used, err := measurement(fields["used_rp"], "kenari used_rp")
	if err != nil {
		return Window{}, err
	}
	rem, err := measurement(fields["remaining_rp"], "kenari remaining_rp")
	if err != nil {
		return Window{}, err
	}
	if used+rem == 0 {
		return Window{}, shapeError("kenari quota window has zero denominator")
	}
	resets, err := resetTime(fields["resets_at"])
	if err != nil {
		return Window{}, err
	}
	return Window{
		Name:        windowName(key),
		UsedPct:     float64(used) * 100 / float64(used+rem),
		RemainingRp: rem,
		Resets:      resets,
	}, nil
}

// objectAt decodes one dotted step into a JSON object, leaving the target nil
// when the step is absent or is not an object.
func objectAt(parent map[string]json.RawMessage, key string, dst *map[string]json.RawMessage) error {
	raw, ok := parent[key]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil && isSyntaxError(err) {
		return err
	}
	return nil
}

// measurement returns one required JSON number, truncated to int64 as v1's
// int() does.
func measurement(raw json.RawMessage, name string) (int64, error) {
	if len(raw) == 0 {
		return 0, shapeError(name + " is missing")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, shapeError(name + " is not a finite number")
	}
	switch x := v.(type) {
	case nil, bool:
		return 0, shapeError(name + " is missing")
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return 0, shapeError(name + " is not a finite number")
		}
		return int64(x), nil
	default:
		return 0, shapeError(name + " is not a finite number")
	}
}

// resetTime parses resets_at; absent, null or empty means no reset time.
func resetTime(raw json.RawMessage) (time.Time, error) {
	if len(raw) == 0 {
		return time.Time{}, nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return time.Time{}, shapeError("kenari resets_at is not a timestamp")
	}
	if v == nil {
		return time.Time{}, nil
	}
	s, ok := v.(string)
	if !ok {
		return time.Time{}, shapeError("kenari resets_at is not a timestamp")
	}
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, shapeError("kenari resets_at is not a timestamp")
	}
	return t, nil
}

// windowName maps a kenari window key to the machine vocabulary; an unknown key
// stays visible as itself.
func windowName(key string) string {
	switch key {
	case "month":
		return "1mo"
	case "week":
		return "1wk"
	}
	return key
}

func shapeError(msg string) error {
	return fmt.Errorf("%s: %w", msg, httpget.ErrShape)
}

func isSyntaxError(err error) bool {
	var se *json.SyntaxError
	return errors.As(err, &se)
}
