package loop

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

// openLockLedger opens a temporary ledger for the lock tests.
func openLockLedger(t *testing.T) *ledger.Ledger {
	t.Helper()
	l, err := ledger.Open(filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

// TestLockSecondClaimIsRefused proves a live claim keeps a second process out
// and that the refused process can name the pid of the holder.
func TestLockSecondClaimIsRefused(t *testing.T) {
	l := openLockLedger(t)
	first := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Minute, Store: l}
	second := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}

	if held, err := first.Acquire(); err != nil || !held {
		t.Fatalf("first Acquire = %v, %v, want true", held, err)
	}
	if held, err := second.Acquire(); err != nil || held {
		t.Fatalf("second Acquire = %v, %v, want false", held, err)
	}
	if pid := second.HolderPID(); pid != 1111 {
		t.Fatalf("HolderPID = %d, want 1111", pid)
	}
}

// TestLockOwnerRenewsItsOwnClaim proves the owner extends its claim: the claim
// it renewed is still held and the value moved forward.
func TestLockOwnerRenewsItsOwnClaim(t *testing.T) {
	l := openLockLedger(t)
	lock := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Minute, Store: l}
	if held, err := lock.Acquire(); err != nil || !held {
		t.Fatalf("Acquire = %v, %v, want true", held, err)
	}
	before, _, err := l.Setting(LockKey)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	if ok, err := lock.Renew(); err != nil || !ok {
		t.Fatalf("Renew = %v, %v, want true", ok, err)
	}
	after, _, err := l.Setting(LockKey)
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatalf("claim value did not move: %q", after)
	}
	if !strings.HasSuffix(after, ":1111:aaa") {
		t.Fatalf("claim value = %q, want the same owner", after)
	}
	if held, err := (Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}).Acquire(); err != nil || held {
		t.Fatalf("a foreign claim after the renewal = %v, %v, want false", held, err)
	}
}

// TestLockForeignOwnerCannotRenew proves a claim can only be renewed by its
// own owner: the other process has to take it with Acquire, and that fails
// while the claim is live.
func TestLockForeignOwnerCannotRenew(t *testing.T) {
	l := openLockLedger(t)
	owner := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Minute, Store: l}
	if held, err := owner.Acquire(); err != nil || !held {
		t.Fatalf("Acquire = %v, %v, want true", held, err)
	}
	foreign := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}
	if ok, err := foreign.Renew(); err != nil || ok {
		t.Fatalf("foreign Renew = %v, %v, want false", ok, err)
	}
	if pid := owner.HolderPID(); pid != 1111 {
		t.Fatalf("HolderPID = %d, want the real owner 1111", pid)
	}
}

// TestLockOfADeadOwnerExpires proves a claim whose owner died is taken over
// once its TTL passed, and that an expired claim cannot be renewed.
func TestLockOfADeadOwnerExpires(t *testing.T) {
	l := openLockLedger(t)
	dead := Lock{Key: LockKey, Owner: "1111:aaa", TTL: -time.Second, Store: l}
	if held, err := dead.Acquire(); err != nil || !held {
		t.Fatalf("Acquire with an expired TTL = %v, %v, want true", held, err)
	}
	live := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}
	if held, err := live.Acquire(); err != nil || !held {
		t.Fatalf("Acquire after the expiry = %v, %v, want true", held, err)
	}
	if ok, err := dead.Renew(); err != nil || ok {
		t.Fatalf("an expired claim renewed = %v, %v, want false", ok, err)
	}
	if pid := live.HolderPID(); pid != 2222 {
		t.Fatalf("HolderPID = %d, want the new owner 2222", pid)
	}
}

// TestLockReleaseLetsTheNextProcessIn proves a clean shutdown frees the claim
// at once, and only its own claim.
func TestLockReleaseLetsTheNextProcessIn(t *testing.T) {
	l := openLockLedger(t)
	first := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Minute, Store: l}
	if held, err := first.Acquire(); err != nil || !held {
		t.Fatalf("Acquire = %v, %v, want true", held, err)
	}
	if err := first.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if pid := first.HolderPID(); pid != 0 {
		t.Fatalf("HolderPID after the owner's release = %d, want no holder", pid)
	}
	second := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}
	if held, err := second.Acquire(); err != nil || !held {
		t.Fatalf("Acquire after Release = %v, %v, want true", held, err)
	}
	if pid := second.HolderPID(); pid != 2222 {
		t.Fatalf("HolderPID = %d, want the new owner 2222", pid)
	}
}

// TestForeignOwnerCannotRelease proves the dangerous case: a process whose
// claim lapsed and was taken over must not delete the successor's claim when
// it shuts down. A third process still cannot take the claim.
func TestForeignOwnerCannotRelease(t *testing.T) {
	l := openLockLedger(t)
	lapsed := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Second, Store: l}
	if held, err := lapsed.Acquire(); err != nil || !held {
		t.Fatalf("lapsed Acquire = %v, %v, want true", held, err)
	}
	// The claim of the first process expires and a successor takes it.
	time.Sleep(1100 * time.Millisecond)
	successor := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}
	if held, err := successor.Acquire(); err != nil || !held {
		t.Fatalf("successor Acquire = %v, %v, want true", held, err)
	}
	// The old owner shuts down and must not remove the successor's claim.
	if err := lapsed.Release(); err != nil {
		t.Fatalf("foreign Release: %v", err)
	}
	if pid := successor.HolderPID(); pid != 2222 {
		t.Fatalf("HolderPID after the foreign release = %d, want the successor 2222", pid)
	}
	third := Lock{Key: LockKey, Owner: "3333:ccc", TTL: time.Minute, Store: l}
	if held, err := third.Acquire(); err != nil || held {
		t.Fatalf("third Acquire = %v, %v, want false while the successor runs", held, err)
	}
}

// TestNewProcessLockUsesPIDTokenAndThreeStallBounds checks the production lock
// shape: the key, an owner of pid and a random token, and a TTL of three stall
// bounds.
func TestNewProcessLockUsesPIDTokenAndThreeStallBounds(t *testing.T) {
	l := openLockLedger(t)
	lock := NewProcessLock(l, 4*time.Minute)
	if lock.Key != LockKey {
		t.Fatalf("key = %q, want %q", lock.Key, LockKey)
	}
	if lock.TTL != 12*time.Minute {
		t.Fatalf("TTL = %s, want three stall bounds (12m)", lock.TTL)
	}
	pid, token, found := strings.Cut(lock.Owner, ":")
	if !found || pid == "" || token == "" {
		t.Fatalf("owner = %q, want pid:token", lock.Owner)
	}
	if other := NewProcessLock(l, 4*time.Minute); other.Owner == lock.Owner {
		t.Fatalf("two locks have the same owner %q, want a random token", lock.Owner)
	}
	// A zero stall bound falls back to the watchdog default of 10 minutes.
	if got := NewProcessLock(l, 0).TTL; got != 30*time.Minute {
		t.Fatalf("TTL without a stall bound = %s, want 30m", got)
	}
}

// TestLoopStopsWhenTheLockIsLost proves the loop will not act without its
// claim: a tick that cannot renew stops Run with the fatal error.
func TestLoopStopsWhenTheLockIsLost(t *testing.T) {
	l := openLockLedger(t)
	lock := Lock{Key: LockKey, Owner: "1111:aaa", TTL: time.Second, Store: l}
	if held, err := lock.Acquire(); err != nil || !held {
		t.Fatalf("Acquire = %v, %v, want true", held, err)
	}
	// The first claim lapses and another process takes it: renewing as the old
	// owner now fails, which is the loop's fatal error.
	time.Sleep(1100 * time.Millisecond)
	other := Lock{Key: LockKey, Owner: "2222:bbb", TTL: time.Minute, Store: l}
	if held, err := other.Acquire(); err != nil || !held {
		t.Fatalf("taking the claim over = %v, %v, want true", held, err)
	}

	exec := &loopExecutor{}
	loop := &Loop{
		Observer: &dynamicObserver{},
		Executor: exec,
		Interval: time.Millisecond,
		Lock:     lock,
	}
	err := loop.Run(t.Context())
	if err == nil || !strings.Contains(err.Error(), "lock lost") {
		t.Fatalf("Run = %v, want the lost lock error", err)
	}
	if got := len(exec.all()); got != 0 {
		t.Fatalf("executed actions = %d, want none without the lock", got)
	}
	// Shutting down as the old owner must leave the successor's claim alone.
	if err := lock.Release(); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if pid := other.HolderPID(); pid != 2222 {
		t.Fatalf("HolderPID after the lost lock's shutdown = %d, want the successor 2222", pid)
	}
}
