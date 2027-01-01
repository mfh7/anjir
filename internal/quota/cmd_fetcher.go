package quota

import (
	"context"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/provtable"
)

// cmdWindowRe keeps a command's window name safe inside a machine line.
var cmdWindowRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// cmdFetcher is the Fetcher of a command provider (D-1341). It runs p.Cmd
// without a shell, with ANJIR_QUOTA_PROVIDER and ANJIR_QUOTA_LANE set, and
// reads one window per output line; run nil means os/exec with the quota
// command's timeout.
func cmdFetcher(p provtable.Provider, run func(ctx context.Context, argv, env []string) (string, error)) Fetcher {
	if run == nil {
		run = runExec
	}
	return func(ctx context.Context, c Credential) ([]Line, error) {
		argv, err := SplitArgv(p.Cmd)
		if err == nil && len(argv) == 0 {
			err = errors.New("no command")
		}
		if err != nil {
			return nil, fmt.Errorf("%s: cmd %q: %w", p.Name, p.Cmd, err)
		}
		out, err := run(ctx, argv, []string{"ANJIR_QUOTA_PROVIDER=" + p.Name, "ANJIR_QUOTA_LANE=" + p.Lane})
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", p.Name, argv[0], err)
		}
		lines, err := parseCmdLines(out)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", p.Name, argv[0], err)
		}
		readAt := time.Now()
		for i := range lines {
			lines[i].Lane, lines[i].Account, lines[i].ReadAt, lines[i].Source = p.Lane, c.Account, readAt, "cmd"
		}
		return lines, nil
	}
}

// ErrNotSubscribed is the sentinel of a command provider whose single
// "error=not-subscribed" line says the subscription has ended.
var ErrNotSubscribed = errors.New("subscription not active")

// parseCmdLines reads a command's output: one window per non-blank line, or a
// single "error=login-expired", "error=no-key" or "error=not-subscribed" line,
// which wraps ErrLoginExpired, ErrNoKey or ErrNotSubscribed. Any other
// "error=" value names the three allowed values without wrapping a sentinel.
func parseCmdLines(out string) ([]Line, error) {
	type rawLine struct {
		num    int
		fields []string
	}
	var raw []rawLine
	errorAt, errorCount := -1, 0
	for i, text := range strings.Split(out, "\n") {
		fields := strings.Fields(text)
		if len(fields) == 0 {
			continue
		}
		raw = append(raw, rawLine{i + 1, fields})
		for _, f := range fields {
			if k, _, ok := strings.Cut(f, "="); ok && k == "error" {
				if errorAt < 0 {
					errorAt = len(raw) - 1
				}
				errorCount++
			}
		}
	}
	if errorAt >= 0 {
		if len(raw) != 1 || errorCount != 1 {
			return nil, errors.New("error= must be the only line")
		}
		if len(raw[0].fields) != 1 {
			return nil, errors.New("error= must be the only key on its line")
		}
		_, v, _ := strings.Cut(raw[0].fields[0], "=")
		switch v {
		case "login-expired":
			return nil, fmt.Errorf("error=login-expired: %w", ErrLoginExpired)
		case "no-key":
			return nil, fmt.Errorf("error=no-key: %w", ErrNoKey)
		case "not-subscribed":
			return nil, fmt.Errorf("error=not-subscribed: %w", ErrNotSubscribed)
		default:
			return nil, errors.New("want error=login-expired, error=no-key or error=not-subscribed")
		}
	}
	var lines []Line
	for _, r := range raw {
		l, err := parseCmdLine(r.fields)
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", r.num, err)
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return nil, errors.New("no window line")
	}
	return lines, nil
}

// parseCmdLine reads a window line: "window=<name>" with
// "used_pct=<0-100>" or "used=<n> limit=<n>", and an optional
// "resets=<RFC 3339>" or "resets=-". parseCmdLines reads the error= line.
func parseCmdLine(fields []string) (Line, error) {
	vals := map[string]string{}
	for _, f := range fields {
		k, v, ok := strings.Cut(f, "=")
		if !ok || v == "" {
			return Line{}, fmt.Errorf("%q: want key=value", f)
		}
		switch k {
		case "window", "used_pct", "used", "limit", "resets":
		default:
			return Line{}, fmt.Errorf("unknown key %q: want window, used_pct, used, limit or resets", k)
		}
		if _, dup := vals[k]; dup {
			return Line{}, fmt.Errorf("key %q twice", k)
		}
		vals[k] = v
	}
	l := Line{Window: vals["window"]}
	if !cmdWindowRe.MatchString(l.Window) {
		return Line{}, fmt.Errorf("window %q: want letters, digits, '.', '_' and '-'", l.Window)
	}
	pct, hasPct := vals["used_pct"]
	used, hasUsed := vals["used"]
	limit, hasLimit := vals["limit"]
	switch {
	case hasPct && !hasUsed && !hasLimit:
		v, err := strconv.ParseFloat(pct, 64)
		if err != nil || math.IsNaN(v) || v < 0 || v > 100 {
			return Line{}, fmt.Errorf("used_pct %q: want a number from 0 to 100", pct)
		}
		l.UsedPct, l.HasUsedPct = v, true
	case !hasPct && hasUsed && hasLimit:
		u, err1 := strconv.ParseInt(used, 10, 64)
		n, err2 := strconv.ParseInt(limit, 10, 64)
		if err1 != nil || err2 != nil || u < 0 || n <= 0 {
			return Line{}, fmt.Errorf("used %q limit %q: want whole numbers, limit above 0", used, limit)
		}
		l.Used, l.Limit, l.HasUsed = u, n, true
	default:
		return Line{}, errors.New("want used_pct, or used with limit")
	}
	if r, ok := vals["resets"]; ok && r != "-" {
		t, err := time.Parse(time.RFC3339, r)
		if u := t.UTC(); err != nil || u.Year() < 1 || u.Year() > 9999 {
			return Line{}, fmt.Errorf("resets %q: want an RFC 3339 time or -", r)
		}
		l.Resets = time.Unix(t.Unix(), 0).UTC()
	}
	return l, nil
}
