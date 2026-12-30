package quota

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota/internal/httpget"
	"github.com/mfh7/anjir/v2/internal/quota/internal/usagecache"
)

// Timings of the shared Claude usage answer: fresh, silent after 429, fallback.
const (
	sharedFresh    = 2 * time.Minute
	sharedFallback = 10 * time.Minute
	sharedSilent   = time.Minute
)

// sharedUsage wraps a built-in Anthropic usage fetcher with the cache of
// ~/.anjir2/claude-usage.json; a token credential reads through unchanged.
// now is its clock, nil meaning time.Now.
func sharedUsage(next Fetcher, home string, now func() time.Time) Fetcher {
	if now == nil {
		now = time.Now
	}
	path := usagecache.Path(home)
	return func(ctx context.Context, c Credential) ([]Line, error) {
		if c.ConfigDir == "" {
			return next(ctx, c)
		}
		at := now().UTC().Truncate(time.Second)
		key := "claude:" + filepath.Clean(c.ConfigDir)
		entry := usagecache.Load(path)[key]
		if storedAnswerUsable(entry, at) && at.Sub(entry.ReadAt) < sharedFresh {
			return sharedLines(c, entry), nil
		}
		if silenceActive(entry, at) {
			return sharedFallbackLines(path, key, c, now, &httpget.StatusError{Code: http.StatusTooManyRequests})
		}
		lines, err := next(ctx, c)
		done := now().UTC().Truncate(time.Second)
		if err == nil {
			_ = usagecache.StoreAnswer(path, key, done, windowsOf(lines))
			for i := range lines {
				lines[i].ReadAt = done
				lines[i].Source = "api"
			}
			return lines, nil
		}
		var se *httpget.StatusError
		if errors.As(err, &se) && se.Code == http.StatusTooManyRequests {
			_ = usagecache.StoreLimit(path, key, done)
		}
		if fallbackFailure(err) {
			return sharedFallbackLines(path, key, c, now, err)
		}
		return nil, err
	}
}

// storedAnswerUsable reports whether e is a real answer at now: at least one
// window, a read time not in the future, and no reset time not after now. A
// zero reset time has not passed.
func storedAnswerUsable(e usagecache.Entry, now time.Time) bool {
	if e.ReadAt.IsZero() || e.ReadAt.After(now) || len(e.Windows) == 0 {
		return false
	}
	for _, w := range e.Windows {
		if !w.Resets.IsZero() && !w.Resets.After(now) {
			return false
		}
	}
	return true
}

// silenceActive reports a 429 less than a minute old; a future one is ignored.
func silenceActive(e usagecache.Entry, now time.Time) bool {
	if e.LimitedAt.IsZero() || e.LimitedAt.After(now) {
		return false
	}
	return now.Sub(e.LimitedAt) < sharedSilent
}

// sharedFallbackLines reads the file again and returns a usable stored answer
// under ten minutes old at reuse, else cause. Exactly ten minutes is not used.
func sharedFallbackLines(path, key string, c Credential, now func() time.Time, cause error) ([]Line, error) {
	entry := usagecache.Load(path)[key]
	at := now().UTC().Truncate(time.Second)
	if storedAnswerUsable(entry, at) && at.Sub(entry.ReadAt) < sharedFallback {
		return sharedLines(c, entry), nil
	}
	return nil, cause
}

// sharedLines turns a stored answer into the credential's api lines with the
// real read time.
func sharedLines(c Credential, e usagecache.Entry) []Line {
	lines := make([]Line, 0, len(e.Windows))
	for _, w := range e.Windows {
		lines = append(lines, Line{
			Lane:       "claude",
			Account:    c.Account,
			Window:     w.Name,
			UsedPct:    w.UsedPct,
			HasUsedPct: true,
			Resets:     w.Resets,
			ReadAt:     e.ReadAt,
			Source:     "api",
		})
	}
	return lines
}

// windowsOf takes the stored part of the fresh lines.
func windowsOf(lines []Line) []usagecache.Window {
	out := make([]usagecache.Window, 0, len(lines))
	for _, l := range lines {
		out = append(out, usagecache.Window{Name: l.Window, UsedPct: l.UsedPct, Resets: l.Resets})
	}
	return out
}

// fallbackFailure reports the read failures that may use a stored answer: HTTP
// 429, a network error, a timeout and a cut or failed body read. A plain error
// such as a body over 1 MiB is not taken for a network error.
func fallbackFailure(err error) bool {
	var se *httpget.StatusError
	if errors.As(err, &se) {
		return se.Code == http.StatusTooManyRequests
	}
	if errors.Is(err, httpget.ErrShape) {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return true
	}
	return errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.ErrUnexpectedEOF)
}
