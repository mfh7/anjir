package app

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/setup"
	"github.com/mfh7/anjir/v2/internal/ledger"
)

// HarnessKeySeat returns the seat of a seat harness key, seat.<seat>.harness,
// and false for every other key, an empty seat among them.
func HarnessKeySeat(key string) (string, bool) {
	parts := strings.Split(key, ".")
	if len(parts) != 3 || parts[0] != "seat" || parts[1] == "" || parts[2] != "harness" {
		return "", false
	}
	return parts[1], true
}

// HarnessChoice is one harness `anjir2 set` offers for a seat harness key given
// with no value.
type HarnessChoice struct {
	Name string
	// Found is true when the harness's command is on the PATH; Version is then
	// its version text ("unknown" when the version command gives none).
	Found   bool
	Version string
}

// HarnessChoices lists every harness of the harness table (the defaults and
// the user's override file, loaded once): the installed ones first, in init's
// order and with their versions, then the others sorted by name. look and run
// are the caller's seams. It writes nothing.
func (a *App) HarnessChoices(ctx context.Context,
	look func(string) (string, error),
	run func(context.Context, string, ...string) (string, error)) ([]HarnessChoice, error) {
	table, err := a.harnessTable()
	if err != nil {
		return nil, err
	}
	return a.HarnessChoicesOf(setup.DetectHarnesses(ctx, table, look, run))
}

// HarnessChoicesOf is HarnessChoices for harnesses the caller has already
// found, such as init's DetectInstalled result, so no version command runs
// again: found first in its order, then the rest of the table by name.
func (a *App) HarnessChoicesOf(found []FoundHarness) ([]HarnessChoice, error) {
	table, err := a.harnessTable()
	if err != nil {
		return nil, err
	}
	choices := make([]HarnessChoice, 0, len(table))
	for _, h := range found {
		choices = append(choices, HarnessChoice{Name: h.Name, Found: true, Version: h.Version})
	}
	var rest []string
	for name := range table {
		if !slices.ContainsFunc(found, func(h FoundHarness) bool { return h.Name == name }) {
			rest = append(rest, name)
		}
	}
	slices.Sort(rest)
	for _, name := range rest {
		choices = append(choices, HarnessChoice{Name: name})
	}
	return choices, nil
}

// PeekSetting reads one setting of repo's ledger, its value and whether it is
// set, without creating, migrating or writing the ledger: a missing ledger
// reads as unset.
func PeekSetting(repo, key string) (string, bool, error) {
	path := filepath.Join(repo, ledgerPath)
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	l, err := ledger.OpenReadOnly(path)
	if err != nil {
		return "", false, err
	}
	defer l.Close()
	return l.Setting(key)
}
