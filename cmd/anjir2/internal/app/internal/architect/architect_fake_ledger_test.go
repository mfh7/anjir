package architect

import (
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// The rest of the Ledger methods of fakeArchitectLedger, which the watcher
// tests never use.

func (f *fakeArchitectLedger) DeleteSetting(key string) error {
	delete(f.settings, key)
	return nil
}

func (f *fakeArchitectLedger) RenewClaim(key, owner string, ttl time.Duration) (bool, error) {
	return true, nil
}

func (f *fakeArchitectLedger) Tasks() ([]ledger.Task, error) { return nil, nil }

func (f *fakeArchitectLedger) LastEvent(task, kind string) (string, bool, error) {
	return "", false, nil
}

func (f *fakeArchitectLedger) AddEvent(task, kind, line string) error { return nil }
