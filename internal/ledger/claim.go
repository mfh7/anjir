package ledger

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
)

// Claim sets a setting only when it is absent or its previous claim is older
// than ttl, atomically in one statement. It returns true for the winner and
// false when another holder still owns the key. The value stores the owner
// and the expiry as "<unix expiry>:<owner>"; the key is a temporary lock such
// as "board.opening".
func (l *Ledger) Claim(key, owner string, ttl time.Duration) (bool, error) {
	now := time.Now()
	value := strconv.FormatInt(now.Add(ttl).Unix(), 10) + ":" + owner
	result, err := l.db.Exec(
		`INSERT INTO settings (key, value) VALUES (?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value
		 WHERE CAST(substr(settings.value, 1, instr(settings.value, ':') - 1) AS INTEGER) <= ?`,
		key, value, now.Unix(),
	)
	if err != nil {
		return false, fmt.Errorf("claim: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("claim rows affected: %w", err)
	}
	return rows > 0, nil
}

// ReleaseClaim removes a claim only when owner still holds it, so a process
// whose claim lapsed and was taken over cannot delete the successor's claim
// (which would let a third process in beside a running one).
//
// The caller must pass the owner it claimed with. An empty owner removes
// nothing, so a caller that has lost its identity fails closed instead of
// clearing somebody else's claim.
//
// It returns true when the claim was this owner's and is now gone, and false
// when the key is unclaimed or another owner holds it.
func (l *Ledger) ReleaseClaim(key, owner string) (bool, error) {
	if owner == "" {
		return false, nil
	}
	result, err := l.db.Exec(
		"DELETE FROM settings WHERE key = ? AND substr(value, instr(value, ':') + 1) = ?",
		key, owner,
	)
	if err != nil {
		return false, fmt.Errorf("release claim: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("release claim rows affected: %w", err)
	}
	return rows > 0, nil
}

// ReleaseClaimSetting removes the setting deleteKey and then the claim key, in
// that order and in one transaction, but only while owner still holds the
// claim. The ownership test and the two deletes therefore cannot be separated
// by a successor that claims the key in between: a process whose claim lapsed
// and was taken over changes nothing, so it never deletes the heartbeat of the
// watchdog that replaced it.
//
// An empty owner, claim key or setting key removes nothing, so a caller that
// lost its identity fails closed. It returns true when this owner held the
// claim and released it, and false when the claim is free or another owner
// holds it.
func (l *Ledger) ReleaseClaimSetting(claimKey, owner, settingKey string) (bool, error) {
	if owner == "" || claimKey == "" || settingKey == "" {
		return false, nil
	}
	tx, err := l.db.Begin()
	if err != nil {
		return false, fmt.Errorf("release claim: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The heartbeat goes only while this owner still holds the claim.
	if _, err := tx.Exec(
		"DELETE FROM settings WHERE key = ? AND EXISTS (SELECT 1 FROM settings AS claim WHERE claim.key = ? AND "+
			"substr(claim.value, instr(claim.value, ':') + 1) = ?)",
		settingKey, claimKey, owner,
	); err != nil {
		return false, fmt.Errorf("release claim: delete setting: %w", err)
	}
	result, err := tx.Exec(
		"DELETE FROM settings WHERE key = ? AND substr(value, instr(value, ':') + 1) = ?",
		claimKey, owner,
	)
	if err != nil {
		return false, fmt.Errorf("release claim: delete claim: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("release claim rows affected: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("release claim: commit: %w", err)
	}
	return rows > 0, nil
}

// RenewClaim extends a claim only when owner still holds it, atomically in one
// statement. It returns false when the key is unclaimed, the claim expired, or
// another owner holds it: a foreign owner can never renew, and a claim that
// already lapsed must be taken with Claim again.
func (l *Ledger) RenewClaim(key, owner string, ttl time.Duration) (bool, error) {
	now := time.Now()
	value := strconv.FormatInt(now.Add(ttl).Unix(), 10) + ":" + owner
	result, err := l.db.Exec(
		`UPDATE settings SET value = ?
		 WHERE key = ?
		   AND substr(value, instr(value, ':') + 1) = ?
		   AND CAST(substr(value, 1, instr(value, ':') - 1) AS INTEGER) > ?`,
		value, key, owner, now.Unix(),
	)
	if err != nil {
		return false, fmt.Errorf("renew claim: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("renew claim rows affected: %w", err)
	}
	return rows > 0, nil
}

// DeleteUnclaimed removes a setting unless it holds a live claim: a value of
// Claim's form "<unix expiry>:<owner>" whose expiry is still ahead. The test
// is Claim's own and sits in the delete statement, so a claim taken after a
// caller's read is never removed. It reports whether a row was removed, and,
// when none was, whether the key is set and the expiry its value names.
func (l *Ledger) DeleteUnclaimed(key string) (deleted, found bool, expiry int64, err error) {
	if key == "" {
		return false, false, 0, fmt.Errorf("delete setting: key is empty")
	}
	result, err := l.db.Exec(
		`DELETE FROM settings WHERE key = ?
		 AND CAST(substr(value, 1, instr(value, ':') - 1) AS INTEGER) <= ?`,
		key, time.Now().Unix(),
	)
	if err != nil {
		return false, false, 0, fmt.Errorf("delete setting: %w", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, false, 0, fmt.Errorf("delete setting rows affected: %w", err)
	}
	if rows > 0 {
		return true, true, 0, nil
	}
	err = l.db.QueryRow(
		"SELECT CAST(substr(value, 1, instr(value, ':') - 1) AS INTEGER) FROM settings WHERE key = ?", key,
	).Scan(&expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, 0, nil
	}
	if err != nil {
		return false, false, 0, fmt.Errorf("read claim: %w", err)
	}
	return false, true, expiry, nil
}
