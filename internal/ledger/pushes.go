package ledger

import (
	"errors"
	"fmt"
	"time"
)

// States of a push row. A pending or ok row holds its approval; a failed row
// frees it.
const (
	PushPending = "pending"
	PushOK      = "ok"
	PushFailed  = "failed"
)

// ErrApprovalUsed is returned by ClaimPush when the approval already has a push
// that succeeded or is still running.
var ErrApprovalUsed = errors.New("approval already used or its push is running")

// Push is one attempt of `anjir2 push`: the base branch at SHA pushed to
// Remote, on the authority of the decision Approval (0 for a push that needed
// none, stored as NULL). State is PushPending while
// the push runs, PushOK when the remote took it, PushFailed otherwise (Error
// then says why).
type Push struct {
	ID       int64
	Time     time.Time
	Approval int64
	SHA      string
	Remote   string
	Branch   string
	State    string
	Error    string
}

// ClaimPush records a pending push for the approval before the push runs, and
// returns its id. It is atomic: of two callers with one approval, the second
// gets ErrApprovalUsed, so a push cannot start twice. FinishPush ends it. The
// time is now, in UTC.
func (l *Ledger) ClaimPush(approval int64, sha, remote, branch string) (int64, error) {
	if approval < 1 || sha == "" || remote == "" || branch == "" {
		return 0, errors.New("push needs an approval, a sha, a remote and a branch")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	err := retryBusy(func() error {
		return l.db.QueryRow(
			`INSERT INTO pushes (time, approval, sha, remote, branch, state) VALUES (?, ?, ?, ?, ?, 'pending') RETURNING id`,
			now, approval, sha, remote, branch,
		).Scan(&id)
	})
	if err != nil {
		if used, uerr := l.PushUsed(approval); uerr == nil && used {
			return 0, ErrApprovalUsed
		}
		return 0, fmt.Errorf("insert push: %w", err)
	}
	return id, nil
}

// RecordPush records a pending push that needs no approval (D-40) before it
// runs, and returns its id. The approval is stored as NULL, so it never meets
// the single-use rule. FinishPush ends it.
func (l *Ledger) RecordPush(sha, remote, branch string) (int64, error) {
	if sha == "" || remote == "" || branch == "" {
		return 0, errors.New("push needs a sha, a remote and a branch")
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	var id int64
	err := retryBusy(func() error {
		return l.db.QueryRow(
			`INSERT INTO pushes (time, approval, sha, remote, branch, state) VALUES (?, NULL, ?, ?, ?, 'pending') RETURNING id`,
			now, sha, remote, branch,
		).Scan(&id)
	})
	if err != nil {
		return 0, fmt.Errorf("insert push: %w", err)
	}
	return id, nil
}

// FinishPush ends the pending push id: ok marks it done and its approval used;
// otherwise it is failed with the reason and the approval is free again.
func (l *Ledger) FinishPush(id int64, ok bool, reason string) error {
	state := PushFailed
	if ok {
		state = PushOK
		reason = ""
	}
	err := retryBusy(func() error {
		_, err := l.db.Exec(`UPDATE pushes SET state = ?, error = ? WHERE id = ? AND state = 'pending'`, state, reason, id)
		return err
	})
	if err != nil {
		return fmt.Errorf("finish push: %w", err)
	}
	return nil
}

// PushUsed reports whether the approval (a decision id) has a push that
// succeeded or is running.
func (l *Ledger) PushUsed(approval int64) (bool, error) {
	var n int
	if err := l.db.QueryRow(`SELECT COUNT(*) FROM pushes WHERE approval = ? AND state IN ('pending', 'ok')`, approval).Scan(&n); err != nil {
		return false, fmt.Errorf("query pushes: %w", err)
	}
	return n > 0, nil
}

// Pushes returns every recorded push attempt, oldest first.
func (l *Ledger) Pushes() ([]Push, error) {
	if l.noPushes {
		return []Push{}, nil
	}
	rows, err := l.db.Query(`SELECT id, time, COALESCE(approval, 0), sha, remote, branch, state, error FROM pushes ORDER BY id ASC`)
	if err != nil {
		return nil, fmt.Errorf("query pushes: %w", err)
	}
	defer rows.Close()
	pushes := []Push{}
	for rows.Next() {
		var p Push
		var at string
		if err := rows.Scan(&p.ID, &at, &p.Approval, &p.SHA, &p.Remote, &p.Branch, &p.State, &p.Error); err != nil {
			return nil, fmt.Errorf("scan push: %w", err)
		}
		if p.Time, err = time.Parse(time.RFC3339Nano, at); err != nil {
			return nil, fmt.Errorf("push %d time %q: %w", p.ID, at, err)
		}
		pushes = append(pushes, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate pushes: %w", err)
	}
	return pushes, nil
}
