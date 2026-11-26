package app

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/config"
	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// reviewerHomeKey is the settings key of a reviewer seat's Claude profile.
func reviewerHomeKey(seat string) string { return "seat." + seat + ".claude-home" }

// reviewerClaudeHome reads the Claude profile folder of the named reviewer seat
// from seat.<seat>.claude-home, with no fallback to the writer's home; an unset
// key keeps the pane's own environment. A read error is returned.
func reviewerClaudeHome(l *ledger.Ledger, seat string) (string, error) {
	if l == nil {
		return "", nil
	}
	value, ok, err := l.Setting(reviewerHomeKey(seat))
	if err != nil || !ok || value == "" {
		return "", err
	}
	return value, nil
}

// storedReviewerSeat is the reviewer seat of a stored request: the one it
// records, else the reviewer the flow resolves for its writer seat, which is
// the seat named by r.Seat or the writer role.
func storedReviewerSeat(p config.Project, r flow.Request) string {
	if r.ReviewerSeat != "" {
		return r.ReviewerSeat
	}
	writer := r.Seat
	if writer == "" {
		writer = p.Role(config.RoleWriter)
	}
	s, _ := p.Seat(writer)
	return p.ReviewerName(s)
}

// reviewerClaudeHomeFunc is flow's reviewer home source: it reads the setting on
// every call, so a value set between a run and its continue reaches the next
// launch.
func reviewerClaudeHomeFunc(l *ledger.Ledger) func(seat string) (string, error) {
	return func(seat string) (string, error) { return reviewerClaudeHome(l, seat) }
}

// reviewerAPIErrorInFunc is flow's reviewer provider-error source for a round
// with a seat profile: the locator is built per call, so that round's own home
// is searched first; kind maps the harness name as apiErrorSinceSource does.
func reviewerAPIErrorInFunc(kind func(string) string) func(home, harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
	return func(home, harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
		var loc usage.Locator
		if home != "" {
			loc = usage.Locator{WriterHome: home}
		}
		return apiErrorSinceSource(loc, kind)(harness, dir, since)
	}
}
