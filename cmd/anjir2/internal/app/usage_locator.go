package app

import (
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/harness"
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

// harnessKind maps a harness name to the kind the usage readers know
// (harness.KindOf over table): [pi-b] with kind = "pi" is read as pi. A nil
// table maps every name to itself.
func harnessKind(table map[string]harness.Harness) func(string) string {
	return func(name string) string { return harness.KindOf(table, name) }
}

// activitySource is the flow's source of a writer's last session activity: the
// locator's reader, called with the harness kind.
func activitySource(loc usage.Locator, kind func(string) string) func(harnessName, dir string) (time.Time, error) {
	return func(harnessName, dir string) (time.Time, error) {
		return loc.LastActivity(kind(harnessName), dir)
	}
}

// apiErrorSource is the flow's source of a writer's newest provider error: the
// locator's reader, called with the harness kind, with its record turned into
// the flow's. A harness the reader does not support gets its "not supported"
// error, which the guard ignores.
func apiErrorSource(loc usage.Locator, kind func(string) string) func(harnessName, dir string) (flow.APIRecord, bool, error) {
	return func(harnessName, dir string) (flow.APIRecord, bool, error) {
		e, ok, err := loc.LastAPIError(kind(harnessName), dir)
		if err != nil || !ok {
			return flow.APIRecord{}, false, err
		}
		return apiRecord(e), true, nil
	}
}

// apiErrorSinceSource is apiErrorSource for a session that started at or after
// since: the reviewer's own session, never the writer's or an earlier round's.
func apiErrorSinceSource(loc usage.Locator, kind func(string) string) func(harnessName, dir string, since time.Time) (flow.APIRecord, bool, error) {
	return func(harnessName, dir string, since time.Time) (flow.APIRecord, bool, error) {
		e, ok, err := loc.LastAPIErrorSince(kind(harnessName), dir, since)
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
