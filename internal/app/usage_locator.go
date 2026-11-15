package app

import (
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// usageLocator builds the usage.Locator for a ledger: the writer's Claude home
// from seat.<writer seat>.claude-home when it is set and not empty, else the zero
// value. A ledger read error means the setting is not set; it never fails a run
// or show.
func usageLocator(l *ledger.Ledger, p config.Project) usage.Locator {
	if l == nil {
		return usage.Locator{}
	}
	value, ok, err := l.Setting(writerClaudeHomeKey(p))
	if err != nil || !ok || value == "" {
		return usage.Locator{}
	}
	return usage.Locator{WriterHome: value}
}

// apiErrorSource is the flow's source of a writer's newest provider error: the
// locator's reader, with its record turned into the flow's. A harness the reader
// does not support gets its "not supported" error, which the guard ignores.
func apiErrorSource(loc usage.Locator) func(harness, dir string) (flow.APIRecord, bool, error) {
	return func(harness, dir string) (flow.APIRecord, bool, error) {
		e, ok, err := loc.LastAPIError(harness, dir)
		if err != nil || !ok {
			return flow.APIRecord{}, false, err
		}
		return flow.APIRecord{ID: e.ID, At: e.At, Status: e.Status, Code: e.Code, ErrorKind: e.ErrorKind, Transient: e.Transient, Text: e.Text}, true, nil
	}
}
