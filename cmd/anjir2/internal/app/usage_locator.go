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

// apiErrorBlockedSource is the watchdog's provider-error source (GitHub #60):
// the label of the newest non-transient provider error of the run seat's own
// session, and true. The home is read per call the way the reviewer round
// reads its own: seat.<seat>.claude-home first, so a reviewer whose errors
// live in a separate Claude profile is found there even when the writer home
// also holds a folder for this worktree (findClaudeSessionDir stops at the
// first home that has it); with no seat profile the writer locator of
// usageLocator applies. A pi seat keeps the user's home either way. A harness
// the reader does not support, a failed read, no record and a transient error
// all answer false, so the gate only silences the nudge of a pane it can
// prove is blocked. Per matching tick the read costs one directory listing,
// one bounded header read per candidate session file and one bounded tail
// read (apierror_since.go); its 2s skew admits a session that started up to
// two seconds before the run.
func apiErrorBlockedSource(l *ledger.Ledger, p config.Project, kind func(string) string) func(harnessName, seat, dir string, since time.Time) (string, bool) {
	return func(harnessName, seat, dir string, since time.Time) (string, bool) {
		loc := usageLocator(l, p)
		if seat != "" {
			if home, ok, err := l.Setting(reviewerHomeKey(seat)); err == nil && ok && home != "" {
				loc = usage.Locator{WriterHome: home}
			}
		}
		e, ok, err := loc.LastAPIErrorSince(kind(harnessName), dir, since)
		if err != nil || !ok || e.IsTransient() {
			return "", false
		}
		return e.Label(), true
	}
}

// apiRecord turns the reader's record into the flow's.
func apiRecord(e usage.APIError) flow.APIRecord {
	return flow.APIRecord{ID: e.ID, At: e.At, Status: e.Status, Code: e.Code, ErrorKind: e.ErrorKind, Transient: e.Transient, Text: e.Text}
}
