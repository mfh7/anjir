package board

import (
	"context"
	"os"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/quota"
)

// usageEvery is how often the providers box reads the quota usage: each read
// calls the providers' usage endpoints and takes seconds, so a frame never
// waits for one.
const usageEvery = 5 * time.Minute

// usageTimeout bounds how long a get with wait (board --once) waits for a
// read. It bounds the wait, not the read: a read that ignores its context
// (a settings file that blocks, a long rollout scan) goes on in its goroutine,
// and its lines are kept when it ends.
const usageTimeout = 10 * time.Second

// UsageReader reads the quota lines the providers box shows.
type UsageReader interface {
	Usage(ctx context.Context) []quota.Line
}

// HomeUsage reads the quota lines of the user's home, the lines anjir2 quota
// prints. A home or settings file that cannot be read gives no lines.
type HomeUsage struct{}

// usageAndSettings loads ~/.anjir2/quota.toml once and reads every machine
// lane with it, returning the settings of the same load. ok is false when the
// home or the settings file cannot be read.
func (HomeUsage) usageAndSettings(ctx context.Context) ([]quota.Line, quota.Settings, bool) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, quota.Settings{}, false
	}
	s, _, err := quota.LoadSettings(home)
	if err != nil {
		return nil, quota.Settings{}, false
	}
	return quota.NewBuiltin(home, s).Machine(ctx), s, true
}

// Usage reads every machine lane of the user's home without the PlainOnly
// lines. The board reads through usageAndSettings, which keeps those lines, and
// the dashboard reads the built-in reader itself.
func (u HomeUsage) Usage(ctx context.Context) []quota.Line {
	lines, _, _ := u.usageAndSettings(ctx)
	return withoutPlainOnly(lines)
}

// withoutPlainOnly drops the lines only the plain form and the board show.
// The board's read through usageAndSettings keeps them, and the dashboard reads
// the built-in reader itself.
func withoutPlainOnly(lines []quota.Line) []quota.Line {
	var out []quota.Line
	for _, l := range lines {
		if l.PlainOnly {
			continue
		}
		out = append(out, l)
	}
	return out
}

// settingsUsage is a reader whose read also returns the settings it loaded and
// whether they loaded.
type settingsUsage interface {
	usageAndSettings(ctx context.Context) ([]quota.Line, quota.Settings, bool)
}

// UsageCache keeps the quota read off the frame path. The first get and every
// get usageEvery after the last read started start a read, one at a time, in
// a goroutine. Without wait (the live board) a get returns at once with the
// lines of the last read that finished. With wait (board --once) a get also
// waits for the running read, its own or one already running, but never longer
// than usageTimeout. A read that never ends blocks later reads, not frames. It
// is safe for concurrent use.
type UsageCache struct {
	r       UsageReader
	wait    bool
	timeout time.Duration

	mu       sync.Mutex
	at       time.Time
	done     chan struct{} // closed when the running read ends; nil when none runs
	lines    []quota.Line
	settings quota.Settings
	ok       bool
}

// NewUsageCache returns a cache over r; wait makes a get wait for the running
// read, at most usageTimeout.
func NewUsageCache(r UsageReader, wait bool) *UsageCache {
	return &UsageCache{r: r, wait: wait, timeout: usageTimeout}
}

// get returns the newest finished lines at now. It starts a read when none
// runs and the last one started usageEvery or more before now, or after now.
func (c *UsageCache) get(now time.Time) []quota.Line {
	lines, _, _ := c.result(now)
	return lines
}

// result returns the stored lines, settings and load bool at now under one
// lock acquisition, starting a read when one is due as get does. The bool is
// false when no read finished or its reader gave no settings.
func (c *UsageCache) result(now time.Time) ([]quota.Line, quota.Settings, bool) {
	c.mu.Lock()
	if c.done == nil && (c.at.IsZero() || now.Sub(c.at) >= usageEvery || now.Before(c.at)) {
		c.at, c.done = now, make(chan struct{})
		go c.read(c.done)
	}
	done := c.done
	c.mu.Unlock()
	if c.wait && done != nil {
		timer := time.NewTimer(c.timeout)
		select {
		case <-done:
		case <-timer.C:
		}
		timer.Stop()
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.lines, c.settings, c.ok
}

// read runs one read, keeps its lines, settings and load bool in one critical
// section and closes done.
func (c *UsageCache) read(done chan struct{}) {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	var (
		lines    []quota.Line
		settings quota.Settings
		ok       bool
	)
	if r, has := c.r.(settingsUsage); has {
		lines, settings, ok = r.usageAndSettings(ctx)
	} else {
		lines = c.r.Usage(ctx)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lines, c.settings, c.ok = lines, settings, ok
	c.done = nil
	close(done)
}
