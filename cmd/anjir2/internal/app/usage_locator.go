package app

import (
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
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
	value, ok, err := l.Setting(lanekeys.WriterClaudeHomeKey(p))
	if err != nil || !ok || value == "" {
		return usage.Locator{}
	}
	return usage.Locator{WriterHome: value}
}

// reviewerLocator builds the usage.Locator for the reviewer seat: its own
// seat.<reviewer seat>.claude-home when it is set and not empty, else the zero
// value. A pi reviewer keeps the user's home either way.
func reviewerLocator(l *ledger.Ledger, p config.Project) usage.Locator {
	if l == nil {
		return usage.Locator{}
	}
	value, ok, err := l.Setting("seat." + p.Role(config.RoleReviewer) + ".claude-home")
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
		return apiRecord(e), true, nil
	}
}

// apiErrorSinceSource is apiErrorSource for a session that started at or after
// since: the reviewer's own session, never the writer's or an earlier round's.
func apiErrorSinceSource(loc usage.Locator) func(harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
	return func(harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
		e, ok, err := loc.LastAPIErrorSince(harness, dir, since)
		if err != nil || !ok {
			return flow.APIRecord{}, false, err
		}
		return apiRecord(e), true, nil
	}
}

// apiRecord turns the reader's record into the flow's.
func apiRecord(e usage.APIError) flow.APIRecord {
	return flow.APIRecord{ID: e.ID, At: e.At, Status: e.Status, Code: e.Code, ErrorKind: e.ErrorKind, Transient: e.Transient, Text: e.Text}
}
