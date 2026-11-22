package quota

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
)

// Fetcher reads the quota windows of one credential. It fills Lane, Account,
// Window, the values, Resets, ReadAt and Source of each line; the caller sets
// State.
type Fetcher func(ctx context.Context, c Credential) ([]Line, error)

// Builtin is the built-in quota reader: one Fetcher per provider, credentials
// from quota.toml first and the built-in sources second. Its Read method has
// the method set of QCHK1's Reader.
type Builtin struct {
	Settings Settings
	Sources  Builtins
	Fetchers map[string]Fetcher
	// Getenv reads an environment variable; nil means os.Getenv.
	Getenv func(string) string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Run is passed to the override Checker; nil means os/exec.
	Run func(ctx context.Context, argv, env []string) (string, error)

	mu   sync.Mutex
	memo map[string]fetched
}

// fetched is the memoised result of one (provider, account) fetch.
type fetched struct {
	lines []Line
	err   error
}

// machineProviders lists the provider behind each machine lane.
var machineProviders = map[string]string{
	"claude":  "anthropic",
	"chatgpt": "openai",
	"kenari":  "kenari",
	"zai":     "zai",
}

func (b *Builtin) getenv(k string) string {
	if b.Getenv != nil {
		return b.Getenv(k)
	}
	return os.Getenv(k)
}

func (b *Builtin) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

// fetch reads one credential through the provider's Fetcher, at most once per
// Builtin value.
func (b *Builtin) fetch(ctx context.Context, f Fetcher, c Credential) ([]Line, error) {
	key := c.Provider + "\x00" + c.Account
	b.mu.Lock()
	defer b.mu.Unlock()
	if r, ok := b.memo[key]; ok {
		return r.lines, r.err
	}
	lines, err := f(ctx, c)
	if b.memo == nil {
		b.memo = map[string]fetched{}
	}
	b.memo[key] = fetched{lines, err}
	return lines, err
}

// judge returns a copy of lines with State set against now.
func judge(lines []Line, now time.Time) []Line {
	out := make([]Line, len(lines))
	for i, l := range lines {
		l.State = MachineState(l.Source, l.Resets, now)
		out[i] = l
	}
	return out
}

// Read returns the quota left of the lane. A configured override command wins
// for every lane. checked is true whenever the lane could not be read for a
// reason the caller should show.
func (b *Builtin) Read(ctx context.Context, lane config.Lane) (Reading, bool, error) {
	if strings.TrimSpace(b.Settings.Cmd) != "" {
		return Checker{Cmd: b.Settings.Cmd, Run: b.Run}.Read(ctx, lane)
	}
	provider := Provider(lane)
	if provider == "" {
		return Reading{}, true, errf(ErrNoReader, nil, "no quota reader for %s/%s", lane.Harness, lane.Model)
	}
	f := b.Fetchers[provider]
	if f == nil {
		return Reading{}, true, errf(ErrNoReader, nil, "%s: no built-in quota reader yet", provider)
	}
	creds, err := b.Settings.Lookup(provider, lane.Harness, b.Sources, b.getenv, b.now())
	if err != nil {
		return Reading{}, true, err
	}
	lines, err := b.fetch(ctx, f, creds[0])
	if err != nil {
		return Reading{}, true, fmt.Errorf("%s via %s: %w", provider, lane.Harness, err)
	}
	r, _, err := Left(judge(lines, b.now()))
	return r, true, err
}

// Machine reads every machine lane and returns v1's lines: one per window of
// each credential, or one failed line per lane or credential that could not
// be read. The override command is not used; it is per lane. Every read line
// is judged once, against one clock reading taken after the last fetch.
func (b *Builtin) Machine(ctx context.Context) []Line {
	var out []Line
	var isRead []bool
	add := func(read bool, ls ...Line) {
		for _, l := range ls {
			out = append(out, l)
			isRead = append(isRead, read)
		}
	}
	for _, lane := range MachineLanes {
		provider := machineProviders[lane]
		f := b.Fetchers[provider]
		if f == nil {
			add(false, FailedLine(lane, "", "no-reader"))
			continue
		}
		harnesses := b.harnesses(provider)
		if len(harnesses) == 0 {
			add(false, FailedLine(lane, "", "no-key"))
			continue
		}
		for _, h := range harnesses {
			creds, err := b.Settings.Lookup(provider, h, b.Sources, b.getenv, b.now())
			if err != nil {
				add(false, FailedLine(lane, h, Reason(err)))
				continue
			}
			for _, c := range creds {
				lines, err := b.fetch(ctx, f, c)
				if err != nil {
					add(false, FailedLine(lane, c.Account, Reason(err)))
					continue
				}
				add(true, lines...)
			}
		}
	}
	now := b.now()
	for i := range out {
		if isRead[i] {
			out[i].State = MachineState(out[i].Source, out[i].Resets, now)
		}
	}
	return out
}

// harnesses lists the harnesses that have a credential source for the
// provider in quota.toml or the built-in sources, sorted.
func (b *Builtin) harnesses(provider string) []string {
	seen := map[string]bool{}
	for h := range b.Settings.Credentials[provider] {
		seen[h] = true
	}
	for h := range b.Sources[provider] {
		seen[h] = true
	}
	hs := make([]string, 0, len(seen))
	for h := range seen {
		hs = append(hs, h)
	}
	sort.Strings(hs)
	return hs
}
