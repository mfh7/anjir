package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"sync"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/quota"
)

// errSettingsNoLoad is the read result of a ~/.anjir2/quota.toml that does not
// decode. It is short on purpose: it is the text of the per-lane warning, so
// the decode error appears once, in the settings warning.
var errSettingsNoLoad = errors.New("~/.anjir2/quota.toml does not load")

// DefaultQuota returns the per-user built-in reader of home. Construction reads
// nothing: the first Read loads ~/.anjir2/quota.toml once, prints its warnings
// then, and every later Read reuses the result. A file that does not decode is
// one warning, and every lane is then unreadable with a short error, so a
// broken per-user file warns and never refuses a launch (D-395 a).
func DefaultQuota(home string, stderr io.Writer) quota.Reader {
	return &defaultQuota{home: home, stderr: stderr}
}

// defaultQuota is the lazily loaded reader DefaultQuota returns.
type defaultQuota struct {
	home   string
	stderr io.Writer

	once   sync.Once
	reader quota.Reader
}

// loadReader loads ~/.anjir2/quota.toml once, on the first read, prints its
// warnings then, and builds the reader the settings name. Later reads reuse the
// result.
func (d *defaultQuota) loadReader() {
	d.once.Do(func() {
		s, warnings, err := quota.LoadSettings(d.home)
		if err != nil {
			fmt.Fprintf(d.stderr, "warning: quota: %v; every lane's quota is unreadable\n", err)
			d.reader = brokenSettings{}
			return
		}
		for _, w := range warnings {
			fmt.Fprintf(d.stderr, "warning: %s\n", w)
		}
		d.reader = builtinFor(d.home, s, d.stderr)
	})
}

// fresh returns a reader with the settings already loaded and an empty fetch
// memo, so a read does not reuse the launch's memo. A built-in Claude read can
// still reuse the shared usage answer, which may be read before the launch. A
// broken settings file and a caller's own reader come back as they are.
func (d *defaultQuota) fresh() quota.Reader {
	d.loadReader()
	b, ok := d.reader.(*quota.Builtin)
	if !ok {
		return d.reader
	}
	f := builtinFor(d.home, b.Settings, d.stderr)
	f.Sources = b.Sources
	f.Fetchers = b.Fetchers
	f.Getenv = b.Getenv
	f.Now = b.Now
	f.Run = b.Run
	return f
}

// Read loads the settings on the first call, then passes the lane to the
// reader the settings build. A lane the wrapper cannot read comes back checked
// with its error, so QCHK1 prints one warning and launches.
func (d *defaultQuota) Read(ctx context.Context, lane config.Lane) (quota.Reading, bool, error) {
	d.loadReader()
	return d.reader.Read(ctx, lane)
}

// ReadHome reads a lane with the Claude home its pane runs with when the reader
// the settings build knows how, and reads the lane as Read does otherwise: a
// home means nothing to a broken settings file or to a reader without the
// method.
func (d *defaultQuota) ReadHome(ctx context.Context, lane config.Lane, claudeHome string) (quota.Reading, bool, error) {
	d.loadReader()
	if hr, ok := d.reader.(quota.HomeReader); ok {
		return hr.ReadHome(ctx, lane, claudeHome)
	}
	return d.reader.Read(ctx, lane)
}

// builtinFor returns the built-in reader of home, printing its stale note on
// stderr: a stale rollout reading counts, and the warning names it.
func builtinFor(home string, s quota.Settings, stderr io.Writer) *quota.Builtin {
	b := quota.NewBuiltin(home, s)
	b.StaleNote = func(note string) {
		fmt.Fprintf(stderr, "warning: %s\n", note)
	}
	return b
}

// brokenSettings is the reader of a per-user file that does not decode: every
// lane is unreadable, with the short error and no second copy of the decode
// error.
type brokenSettings struct{}

func (brokenSettings) Read(context.Context, config.Lane) (quota.Reading, bool, error) {
	return quota.Reading{}, true, errSettingsNoLoad
}

// QuotaMachine reads the machine lanes of sections (nil: every lane, see
// quota.ParseSections) through the built-in readers and returns the lines and
// the warnings about ~/.anjir2/quota.toml. It needs no repository: with a
// repository root it also warns, once per provider first met, of the project's
// roster and seat lanes that have no quota table. It fails only for the home
// directory or a quota.toml that does not decode.
func (a *App) QuotaMachine(ctx context.Context, sections []string, root string) ([]quota.Line, []string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, fmt.Errorf("quota: home directory: %w", err)
	}
	s, warnings, err := quota.LoadSettings(home)
	if err != nil {
		return nil, warnings, err
	}
	if root != "" {
		if p, _, err := config.LoadForRead(root); err == nil {
			warnings = append(warnings, noTableWarnings(p, s, home)...)
		}
	}
	return quota.NewBuiltin(home, s).MachineSections(ctx, sections), warnings, nil
}

// noTableWarnings names each distinct provider of the project's roster and
// seat lanes that the settings have no reader for, in first-met order.
func noTableWarnings(p config.Project, s quota.Settings, home string) []string {
	var warnings []string
	seen := make(map[string]bool)
	add := func(harness, model string) {
		provider := quota.Provider(config.Lane{Harness: harness, Model: model})
		if provider == "" || seen[provider] || s.HasReader(provider) {
			return
		}
		seen[provider] = true
		warnings = append(warnings, fmt.Sprintf("no quota table for provider %s: looked for [provider.%s] in %s and the built-in tables", provider, provider, quota.SettingsPath(home)))
	}
	for _, lane := range p.Roster {
		add(lane.Harness, lane.Model)
	}
	for _, name := range slices.Sorted(maps.Keys(p.Seats)) {
		seat := p.Seats[name]
		for _, lane := range seat.Lanes {
			add(lane.Harness, lane.Model)
		}
		for _, lane := range seat.Failover {
			add(lane.Harness, lane.Model)
		}
		for _, model := range seat.Models {
			add("", model)
		}
	}
	return warnings
}
