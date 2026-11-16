package app

import (
	"context"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mfh7/anjir/v2/internal/harness"
)

// versionTimeout bounds one version command.
const versionTimeout = 5 * time.Second

// maxVersionRunes is the longest version text init keeps.
const maxVersionRunes = 80

// unknownVersion stands for a version that the version command did not give.
const unknownVersion = "unknown"

// harnessOrder is the order in which init walks the harnesses. A harness of
// the table that is not named here follows, sorted by name.
var harnessOrder = []string{"claude", "codex", "opencode", "pi", "omp"}

// FoundHarness is a harness whose command is on the PATH.
type FoundHarness struct {
	Name            string
	Cmd             string
	Path            string
	Version         string
	SuggestedModels []string
}

// DetectHarnesses reports which harnesses of table are installed, in the fixed
// order of harnessOrder. A harness is present when lookPath finds its command.
// Its version is the first non-empty line of its version command, cut to 80
// runes; a harness without version_args, or whose version command fails or
// prints nothing, is present with the version "unknown".
func DetectHarnesses(ctx context.Context, table map[string]harness.Harness,
	lookPath func(string) (string, error),
	run func(ctx context.Context, name string, args ...string) (string, error)) []FoundHarness {
	var found []FoundHarness
	for _, name := range orderedNames(table) {
		h := table[name]
		path, err := lookPath(h.Cmd)
		if err != nil {
			continue
		}
		found = append(found, FoundHarness{
			Name:            name,
			Cmd:             h.Cmd,
			Path:            path,
			Version:         harnessVersion(ctx, h, run),
			SuggestedModels: slices.Clone(h.SuggestedModels),
		})
	}
	return found
}

// orderedNames are the names of table: harnessOrder first, then the rest.
func orderedNames(table map[string]harness.Harness) []string {
	var names []string
	for _, n := range harnessOrder {
		if _, ok := table[n]; ok {
			names = append(names, n)
		}
	}
	var rest []string
	for n := range table {
		if !slices.Contains(harnessOrder, n) {
			rest = append(rest, n)
		}
	}
	slices.Sort(rest)
	return append(names, rest...)
}

func harnessVersion(ctx context.Context, h harness.Harness,
	run func(ctx context.Context, name string, args ...string) (string, error)) string {
	if len(h.VersionArgs) == 0 {
		return unknownVersion
	}
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()
	out, err := run(ctx, h.Cmd, h.VersionArgs...)
	if err != nil {
		return unknownVersion
	}
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if utf8.RuneCountInString(line) > maxVersionRunes {
			line = string([]rune(line)[:maxVersionRunes])
		}
		return line
	}
	return unknownVersion
}

// DetectInstalled loads the harness table (the defaults and the user's
// override file) and reports which of its harnesses are installed.
func (a *App) DetectInstalled(ctx context.Context,
	lookPath func(string) (string, error),
	run func(ctx context.Context, name string, args ...string) (string, error)) ([]FoundHarness, error) {
	table, err := a.harnessTable()
	if err != nil {
		return nil, err
	}
	return DetectHarnesses(ctx, table, lookPath, run), nil
}
