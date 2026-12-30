package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/lanekeys"
	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/refresher"
	"github.com/mfh7/anjir/v2/internal/config"
)

// applyLockSettingKey is the lock an apply run holds while it applies a task's
// patch (flow's applyLockKey).
const applyLockSettingKey = "apply"

// SettingKeys are the keys outside seat.* that anjir2 set takes, each from the
// constant its reader uses: the watchdog mode, the board switch, the
// architect and manager panes, the Claude home, the repositories the seat
// panes serve, the test machines, the legacy worker.* and reviewer.* lane keys
// (lanekeys.KeysOf) and the refresher's keys. Every other key in the settings
// table is state that anjir2 writes by itself.
func SettingKeys(p config.Project) []string {
	keys := []string{watchdogSettingKey, boardSettingKey, architectPaneKey, managerPaneKey, claudeHomeKey, servesKey, testHostsKey}
	for _, seat := range []string{p.Role(config.RoleWriter), p.Role(config.RoleReviewer)} {
		k := lanekeys.KeysOf(p, seat, "")
		for _, key := range slices.Concat(k.Harness, k.Model, k.Effort, k.Actor) {
			if !strings.HasPrefix(key, "seat.") {
				keys = append(keys, key)
			}
		}
	}
	return append(keys, refresher.SettingKeys()...)
}

// checkSettingKey refuses a key that anjir2 set does not take, so a key no code
// reads is never stored. A seat.* key is checked by checkSeatSetting.
func checkSettingKey(repo, key string) error {
	if strings.HasPrefix(key, "seat.") {
		return nil
	}
	keys := SettingKeys(settingsProject(repo))
	if slices.Contains(keys, key) {
		return nil
	}
	return fmt.Errorf("unknown settings key %q: anjir2 set takes seat.<name>.<field> and %s; a key of .anjir2/project.toml goes in that file", key, strings.Join(keys, ", "))
}

// Unset removes a stored setting of any name, a key set refuses included. A
// key that is not set is an error, so a typo does not pass silently. A lock is
// never removed by hand, since removing one would let a second process take
// it: the apply lock and every key ending in .lock are refused by name, and
// any other key whose value is a live claim (ledger.Claim) is refused by its
// value, in the delete statement itself.
func (a *App) Unset(repo, key string) error {
	if key == "" {
		return errors.New("settings key is empty")
	}
	if key == applyLockSettingKey || strings.HasSuffix(key, ".lock") {
		return fmt.Errorf("settings key %q is a lock that a running anjir2 process holds; it is not removed by hand", key)
	}
	l, err := ledgerFor(repo)
	if err != nil {
		return err
	}
	defer l.Close()
	deleted, found, expiry, err := l.DeleteUnclaimed(key)
	switch {
	case err != nil:
		return err
	case deleted:
		return nil
	case !found:
		return fmt.Errorf("setting %q is not set", key)
	}
	return fmt.Errorf("settings key %q is a claim that a running anjir2 process holds until %s; it is not removed while the claim is live",
		key, time.Unix(expiry, 0).UTC().Format(time.RFC3339))
}
