// Package engine reads any usage endpoint that a provtable.Provider maps: one
// GET with the filled headers, then the windows found at the table's paths. It
// knows no provider by name.
package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// Window is one quota window read from a body. The measure sets HasUsedPct
// (used_pct, or used with remaining, which also sets HasRemaining) or HasUsed
// (used with limit).
type Window struct {
	Name string

	UsedPct    float64
	HasUsedPct bool
	Used       int64
	Limit      int64
	HasUsed    bool

	Remaining    int64
	HasRemaining bool

	Resets time.Time

	// Plan is the string at the table's plan path, the same in every window
	// of one body; "" when the table has none or the value is not a string.
	Plan string
}

// Read fetches the endpoint of p and parses the body. {token} and
// {account_id} in a header value are filled; a header whose value is empty
// after filling is left out. No header value appears in an error.
func Read(ctx context.Context, c *http.Client, p provtable.Provider, token, accountID string) ([]Window, error) {
	fill := strings.NewReplacer("{token}", token, "{account_id}", accountID)
	headers := map[string]string{}
	for name, tmpl := range p.Headers {
		if v := fill.Replace(tmpl); v != "" {
			headers[name] = v
		}
	}
	body, err := httpget.GetHeaders(ctx, c, p.URL, headers)
	if err != nil {
		return nil, err
	}
	return Parse(p, body)
}

// Parse turns a body into the windows p maps, in body order for list, key
// order for keys and table order for window. A JSON syntax error is returned
// as it is; every other mismatch wraps httpget.ErrShape.
func Parse(p provtable.Provider, body []byte) ([]Window, error) {
	var top any
	if err := json.Unmarshal(body, &top); err != nil {
		var se *json.SyntaxError
		if errors.As(err, &se) {
			return nil, err
		}
		return nil, shapeError("%s usage response is not readable: %v", p.Name, err)
	}
	if _, ok := top.(map[string]any); !ok {
		return nil, shapeError("%s usage response is not an object", p.Name)
	}
	type item struct {
		name   string
		fields any
	}
	var items []item
	switch {
	case p.List != nil:
		list, _ := at(top, *p.List).([]any)
		for _, v := range list {
			items = append(items, item{listName(p, v), v})
		}
	case p.Keys != nil:
		obj, _ := at(top, *p.Keys).(map[string]any)
		for _, k := range slices.Sorted(maps.Keys(obj)) {
			name, ok := p.Names[k]
			if !ok {
				name = k
			}
			items = append(items, item{name, obj[k]})
		}
	default:
		for _, w := range p.Window {
			v, ok := lookup(top, w.Path)
			if !ok || v == nil {
				continue
			}
			items = append(items, item{w.Name, v})
		}
	}
	if len(items) == 0 {
		return nil, shapeError("no %s usage windows in response", p.Name)
	}
	var plan string
	if p.Plan != "" {
		plan, _ = at(top, p.Plan).(string)
	}
	names := make([]string, len(items))
	for i, it := range items {
		names[i] = it.name
	}
	if p.WindowSeconds != nil && p.List == nil && p.Keys == nil {
		for i, it := range items {
			if name, ok := windowLengthName(it.fields, *p.WindowSeconds); ok {
				names[i] = name
			}
		}
		counts := map[string]int{}
		for _, name := range names {
			counts[name]++
		}
		for _, n := range counts {
			if n > 1 {
				for i, it := range items {
					names[i] = it.name
				}
				break
			}
		}
	}
	out := make([]Window, 0, len(items))
	for i, it := range items {
		w, err := window(p, names[i], it.fields)
		if err != nil {
			return nil, err
		}
		w.Plan = plan
		out = append(out, w)
	}
	return out, nil
}

// windowLengthName returns the name of a window whose length is the JSON
// number at path, and false when the window should keep its table name.
func windowLengthName(v any, path string) (string, bool) {
	raw, ok := lookup(v, path)
	if !ok {
		return "", false
	}
	secs, ok := raw.(float64)
	if !ok || secs <= 0 || secs >= 1<<53 || secs != math.Trunc(secs) || math.Mod(secs, 60) != 0 {
		return "", false
	}
	return windowMinutesName(int64(secs) / 60), true
}

// windowMinutesName is rolloutName's vocabulary for a length in minutes: the
// three named lengths, then whole mo, wk, d and hr, else Nmin.
func windowMinutesName(minutes int64) string {
	switch minutes {
	case 300:
		return "5h"
	case 10080:
		return "1wk"
	case 43200:
		return "1mo"
	}
	for _, u := range []struct {
		size int64
		unit string
	}{
		{43200, "mo"},
		{10080, "wk"},
		{1440, "d"},
		{60, "hr"},
	} {
		if minutes != 0 && minutes%u.size == 0 {
			return fmt.Sprintf("%d%s", minutes/u.size, u.unit)
		}
	}
	if minutes == 0 {
		return "?"
	}
	return fmt.Sprintf("%dmin", minutes)
}

// window reads the measure and the reset time of one window.
func window(p provtable.Provider, name string, v any) (Window, error) {
	if _, ok := v.(map[string]any); !ok {
		return Window{}, shapeError("%s usage window is not an object", p.Name)
	}
	w := Window{Name: name}
	var err error
	switch {
	case p.UsedPct != "":
		w.UsedPct, err = number(p, v, p.UsedPct)
		w.HasUsedPct = true
	case p.Limit != "":
		var used, limit float64
		if used, err = number(p, v, p.Used); err == nil {
			limit, err = number(p, v, p.Limit)
		}
		w.Used, w.Limit, w.HasUsed = int64(used), int64(limit), true
	default:
		var used, rem float64
		if used, err = number(p, v, p.Used); err == nil {
			rem, err = number(p, v, p.Remaining)
		}
		w.Remaining, w.HasRemaining, w.HasUsedPct = int64(rem), true, true
		if err == nil && int64(used)+int64(rem) == 0 {
			err = shapeError("%s usage window has zero denominator", p.Name)
		}
		if err == nil {
			w.UsedPct = float64(int64(used)) * 100 / float64(int64(used)+int64(rem))
		}
	}
	if err != nil {
		return Window{}, err
	}
	if p.Resets != "" {
		raw, _ := lookup(v, p.Resets)
		w.Resets, err = resetTime(p, raw)
	}
	return w, err
}

// number reads one required finite JSON number at path inside v.
func number(p provtable.Provider, v any, path string) (float64, error) {
	raw, _ := lookup(v, path)
	switch x := raw.(type) {
	case nil, bool:
		return 0, shapeError("%s %s is missing", p.Name, path)
	case float64:
		return x, nil
	}
	return 0, shapeError("%s %s is not a finite number", p.Name, path)
}

// Unix seconds outside these bounds have no RFC 3339 form.
const (
	minEpoch = -62135596800
	maxEpoch = 253402300799
)

// resetTime reads a reset time in p's format. A missing or null value, an
// empty string, and for rfc3339 a zero number or false, mean no reset time. A
// non-number for unix_s and unix_ms means no reset time too; a string that is
// not RFC 3339, or another kind for rfc3339, is an error.
func resetTime(p provtable.Provider, raw any) (time.Time, error) {
	switch p.ResetsFormat {
	case "unix_ms":
		if ms, ok := raw.(float64); ok {
			return time.UnixMilli(int64(ms)).UTC(), nil
		}
		return time.Time{}, nil
	case "unix_s":
		secs, ok := raw.(float64)
		if !ok {
			return time.Time{}, nil
		}
		if secs < minEpoch || secs > maxEpoch {
			return time.Time{}, shapeError("%s %s is not representable", p.Name, p.Resets)
		}
		return time.Unix(int64(secs), 0).UTC(), nil
	}
	switch x := raw.(type) {
	case nil:
		return time.Time{}, nil
	case string:
		if x == "" {
			return time.Time{}, nil
		}
		if t, err := time.Parse(time.RFC3339Nano, x); err == nil {
			if u := t.UTC(); u.Year() < 1 || u.Year() > 9999 {
				return time.Time{}, shapeError("%s %s is not representable", p.Name, p.Resets)
			}
			return time.Unix(t.Unix(), 0).UTC(), nil
		}
	case float64:
		if x == 0 {
			return time.Time{}, nil
		}
	case bool:
		if !x {
			return time.Time{}, nil
		}
	}
	return time.Time{}, shapeError("%s %s is not a timestamp", p.Name, p.Resets)
}

// listName names a list item: its raw name mapped through names, else
// name_other filled from the item, else the raw name itself.
func listName(p provtable.Provider, item any) string {
	raw := text(lookup(item, p.NameAt))
	if name, ok := p.Names[raw]; ok {
		return name
	}
	if p.NameOther == "" {
		return raw
	}
	var b strings.Builder
	rest := p.NameOther
	for {
		i := strings.Index(rest, "{")
		j := strings.Index(rest, "}")
		if i < 0 || j < i {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:i] + text(lookup(item, rest[i+1:j])))
		rest = rest[j+1:]
	}
}

// text is a value as a name: "" when absent, an integral number in integer
// form, anything else as its JSON text.
func text(v any, found bool) string {
	if !found {
		return ""
	}
	if f, ok := v.(float64); ok && f == math.Trunc(f) && math.Abs(f) < 1<<53 {
		return strconv.FormatInt(int64(f), 10)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// lookup follows a dotted path through objects; "" is v itself.
func lookup(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	for _, step := range strings.Split(path, ".") {
		obj, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		if v, ok = obj[step]; !ok {
			return nil, false
		}
	}
	return v, true
}

// at is lookup without the found flag.
func at(v any, path string) any {
	v, _ = lookup(v, path)
	return v
}

func shapeError(format string, args ...any) error {
	return fmt.Errorf(format+": %w", append(args, httpget.ErrShape)...)
}
