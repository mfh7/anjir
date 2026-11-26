package app

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/flow"
	"github.com/mfh7/anjir/v2/internal/ledger"
	"github.com/mfh7/anjir/v2/internal/usage"
)

// reviewerHomeKey is the settings key of a reviewer seat's Claude profile.
func reviewerHomeKey(seat string) string { return "seat." + seat + ".claude-home" }

// reviewerClaudeHome reads the Claude profile folder of the named reviewer seat
// from seat.<seat>.claude-home. There is no fallback to the writer's home: a
// reviewer's account is its own, and an unset or empty key keeps the pane's own
// environment, as reviewerLocator reads the same key. A ledger read error is
// returned, so the round stops outside before a pane opens in the wrong profile.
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

// reviewerClaudeHomeFunc is flow's reviewer home source: it reads the setting on
// every call, so a value set between a run and its continue reaches the next
// launch.
func reviewerClaudeHomeFunc(l *ledger.Ledger) func(seat string) (string, error) {
	return func(seat string) (string, error) { return reviewerClaudeHome(l, seat) }
}

// reviewerAPIErrorInFunc is flow's reviewer provider-error source for a round
// with a seat profile: the locator is built per call, so that round's own home
// is searched first.
func reviewerAPIErrorInFunc() func(home, harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
	return func(home, harness, dir string, since time.Time) (flow.APIRecord, bool, error) {
		var loc usage.Locator
		if home != "" {
			loc = usage.Locator{WriterHome: home}
		}
		return apiErrorSinceSource(loc)(harness, dir, since)
	}
}
