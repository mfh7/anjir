package loop

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mfh7/anjir/v2/internal/ledger"
)

const (
	// LockKey is the ledger setting that keeps two watchdog processes
	// off one repository.
	LockKey = "watchdog.lock"
	// lockTTLFactor is how many stall bounds a claim survives without a
	// renewal, so one slow tick does not free the lock.
	lockTTLFactor = 3
)

// Lock is the watchdog's single-instance claim. The zero value is no lock at
// all, which is what a test that does not care about it uses.
type Lock struct {
	// Key is the ledger setting the claim lives in.
	Key string
	// Owner is "<pid>:<random token>", so a second process can name the pid
	// that holds the lock and a stale claim of a reused pid is still distinct.
	Owner string
	// TTL is how long the claim survives without a renewal.
	TTL time.Duration
	// Store is the ledger the claim lives in.
	Store LockStore
}

// LockStore is the part of the ledger a lock needs.
type LockStore interface {
	Claim(key, owner string, ttl time.Duration) (bool, error)
	RenewClaim(key, owner string, ttl time.Duration) (bool, error)
	ReleaseClaim(key, owner string) (bool, error)
	ReleaseClaimSetting(claimKey, owner, settingKey string) (bool, error)
	Setting(key string) (string, bool, error)
}

// NewProcessLock returns the lock of this process: the key watchdog.lock, the
// owner "<pid>:<random token>" and a TTL of three stall bounds.
func NewProcessLock(l *ledger.Ledger, stall time.Duration) Lock {
	return Lock{
		Key:   LockKey,
		Owner: fmt.Sprintf("%d:%s", os.Getpid(), RandomToken()),
		TTL:   lockTTLFactor * stallAfterOr(stall),
		Store: l,
	}
}

// RandomToken returns 8 random bytes as hex. A failure of the system random
// source is not recoverable here, so the token falls back to the pid and the
// nanosecond clock, which is still unique enough for one machine.
func RandomToken() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b[:])
}

// Acquire takes the claim. It returns false when another live owner holds it.
func (k Lock) Acquire() (bool, error) {
	if k.Key == "" || k.Store == nil {
		return true, nil
	}
	return k.Store.Claim(k.Key, k.Owner, k.TTL)
}

// Renew extends the claim of this owner. It returns false when the claim is
// gone or another owner holds it, which means this process must stop.
func (k Lock) Renew() (bool, error) {
	if k.Key == "" || k.Store == nil {
		return true, nil
	}
	return k.Store.RenewClaim(k.Key, k.Owner, k.TTL)
}

// Release drops the claim, so the next process can start at once. It only
// removes a claim this owner still holds: a process whose claim lapsed and was
// taken over must never delete the successor's claim.
func (k Lock) Release() error {
	if k.Key == "" || k.Store == nil {
		return nil
	}
	_, err := k.Store.ReleaseClaim(k.Key, k.Owner)
	return err
}

// ReleaseCleanly deletes settingKey and then releases the claim, in that order
// and in one ledger transaction, and only while this owner still holds the
// claim. A process that lost the claim to a successor changes nothing, so it
// never deletes the successor's setting (the heartbeat of the watchdog that
// replaced it). It returns true when this owner held the claim and released it.
func (k Lock) ReleaseCleanly(settingKey string) (bool, error) {
	if k.Key == "" || k.Store == nil {
		return false, nil
	}
	return k.Store.ReleaseClaimSetting(k.Key, k.Owner, settingKey)
}

// HolderPID returns the pid of the process that holds the claim now, or 0 when
// the claim is gone or its owner cannot be read.
func (k Lock) HolderPID() int {
	if k.Key == "" || k.Store == nil {
		return 0
	}
	value, ok, err := k.Store.Setting(k.Key)
	if err != nil || !ok {
		return 0
	}
	// The stored value is "<unix expiry>:<pid>:<token>".
	_, owner, found := strings.Cut(value, ":")
	if !found {
		return 0
	}
	pidText, _, _ := strings.Cut(owner, ":")
	pid, err := strconv.Atoi(pidText)
	if err != nil {
		return 0
	}
	return pid
}
