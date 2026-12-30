package app_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// wantSetKeys are the keys outside seat.* that anjir2 set takes.
const wantSetKeys = "watchdog, board, architect.pane, manager.pane, claude.home, serves, tests.host, worker.harness, worker.model, worker.effort, reviewer.harness, reviewer.model, reviewer.effort, refresh, refresh.gate, refresh.window, refresh.manager.window, refresh.manager.claude-home, refresh.architect.window, refresh.architect.claude-home"

// storeRaw writes a setting straight to the ledger, as an older anjir2 or
// anjir2's own state does, without the set check.
func storeRaw(t *testing.T, repo, key, value string) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if err := l.SetSetting(key, value); err != nil {
		t.Fatal(err)
	}
}

// claimRaw takes a claim on key as a running anjir2 process does.
func claimRaw(t *testing.T, repo, key string, ttl time.Duration) {
	t.Helper()
	l, err := ledger.Open(filepath.Join(repo, ".anjir2", "ledger.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if won, err := l.Claim(key, "owner-1", ttl); err != nil || !won {
		t.Fatalf("claim %s = %v, %v", key, won, err)
	}
}

// TestUnsetRefusesLiveClaims: a live claim of every claimed key outside the
// name rule (the land lock, the board opening, the watchdog start, the
// architect feed, the rules write, the brief-fixed mark) is refused with its
// expiry and kept; an expired claim and a plain value with a colon are removed.
func TestUnsetRefusesLiveClaims(t *testing.T) {
	a, repo := setRepo(t)
	for _, key := range []string{"land.main", "board.opening", "watchdog.starting", "architect.feed", "rules.write", "brief-fixed:T-1"} {
		claimRaw(t, repo, key, time.Hour)
		err := a.Unset(repo, key)
		prefix := `settings key "` + key + `" is a claim that a running anjir2 process holds until `
		if err == nil || !strings.HasPrefix(err.Error(), prefix) || !strings.HasSuffix(err.Error(), "; it is not removed while the claim is live") {
			t.Errorf("Unset %s = %v, want the live claim refusal", key, err)
		}
		if _, ok, err := a.Get(repo, key); err != nil || !ok {
			t.Errorf("Get %s = ok %v, err %v; want the claim kept", key, ok, err)
		}
	}
	claimRaw(t, repo, "land.dev", -time.Second)
	storeRaw(t, repo, "architect.pane", "w8:pEX")
	for _, key := range []string{"land.dev", "architect.pane"} {
		if err := a.Unset(repo, key); err != nil {
			t.Errorf("Unset %s: %v", key, err)
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s after Unset = ok %v, err %v; want removed", key, ok, err)
		}
	}
}

// TestSetRefusesUnknownKey: a key outside seat.* that no code reads, such as
// the project.toml key min_free_disk_gb or an internal state key, is refused
// with the list of keys set takes, and nothing is stored.
func TestSetRefusesUnknownKey(t *testing.T) {
	a, repo := setRepo(t)
	for _, key := range []string{"min_free_disk_gb", "board.pane", "refresh.coder.window", "worker.actor"} {
		err := a.Set(repo, key, "10")
		want := `unknown settings key "` + key + `": anjir2 set takes seat.<name>.<field> and ` + wantSetKeys + `; a key of .anjir2/project.toml goes in that file`
		if err == nil || err.Error() != want {
			t.Errorf("Set %s error =\n%v\nwant\n%s", key, err, want)
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s = ok %v, err %v; want not stored", key, ok, err)
		}
	}
}

// TestSetAcceptsEveryKnownKey: each key of the list is stored.
func TestSetAcceptsEveryKnownKey(t *testing.T) {
	a, repo := setRepo(t)
	for key, value := range map[string]string{
		"watchdog": "off", "board": "off", "architect.pane": "", "manager.pane": "", "claude.home": "/tmp/h", "serves": "", "tests.host": "a,b",
		"worker.harness": "pi", "worker.model": "m", "worker.effort": "high",
		"reviewer.harness": "pi", "reviewer.model": "m", "reviewer.effort": "high",
		"refresh": "off", "refresh.gate": "30", "refresh.window": "1000",
		"refresh.manager.window": "1000", "refresh.architect.window": "1000",
		"refresh.manager.claude-home": "/tmp/mh", "refresh.architect.claude-home": "/tmp/ah",
	} {
		if err := a.Set(repo, key, value); err != nil {
			t.Errorf("Set %s %q: %v", key, value, err)
			continue
		}
		if v, ok, err := a.Get(repo, key); err != nil || !ok || v != value {
			t.Errorf("Get %s = %q, %v, %v; want %q", key, v, ok, err, value)
		}
	}
}

// TestUnsetRemovesStoredKey: unset removes a key set refuses that an older
// anjir2 stored, and a key set takes.
func TestUnsetRemovesStoredKey(t *testing.T) {
	a, repo := setRepo(t)
	storeRaw(t, repo, "min_free_disk_gb", "10")
	if err := a.Set(repo, "board", "off"); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"min_free_disk_gb", "board"} {
		if err := a.Unset(repo, key); err != nil {
			t.Fatalf("Unset %s: %v", key, err)
		}
		if _, ok, err := a.Get(repo, key); err != nil || ok {
			t.Errorf("Get %s after Unset = ok %v, err %v; want not stored", key, ok, err)
		}
	}
}

// TestUnsetRefusals: a key that is not set, an empty key and the lock keys are
// errors, and a refused lock stays stored.
func TestUnsetRefusals(t *testing.T) {
	a, repo := setRepo(t)
	if err := a.Unset(repo, "refresh"); err == nil || err.Error() != `setting "refresh" is not set` {
		t.Errorf("Unset refresh = %v, want the not set error", err)
	}
	if err := a.Unset(repo, ""); err == nil || err.Error() != "settings key is empty" {
		t.Errorf("Unset empty = %v, want the empty key error", err)
	}
	for _, key := range []string{"watchdog.lock", "apply", "architect.summary.5.lock"} {
		storeRaw(t, repo, key, "123")
		want := `settings key "` + key + `" is a lock that a running anjir2 process holds; it is not removed by hand`
		if err := a.Unset(repo, key); err == nil || err.Error() != want {
			t.Errorf("Unset %s = %v, want %s", key, err, want)
		}
		if v, ok, err := a.Get(repo, key); err != nil || !ok || v != "123" {
			t.Errorf("Get %s = %q, %v, %v; want the lock kept", key, v, ok, err)
		}
	}
}
