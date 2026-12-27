package loop

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/mfh7/anjir/v2/cmd/anjir2/internal/app/internal/diskclaim"
)

// DiskClaims is the shared low-disk record of the volumes a watchdog watches:
// one record per volume names the repository that sent its notice and its
// escalate. *diskclaim.Claims satisfies it. A nil DiskClaims keeps the marks of
// this repository's ledger only.
type DiskClaims interface {
	Once(kind string, paths []string, now time.Time, send func() error) (string, error)
	Seen(paths []string, now time.Time) error
}

// diskPaths returns the paths of the low paths, in order.
func diskPaths(low []lowPath) []string {
	paths := make([]string, len(low))
	for i, p := range low {
		paths[i] = p.path
	}
	return paths
}

// diskLine sends one low-disk line to the manager through the shared record
// when Claims is set, and returns the mark value to store under the caller's
// own key. An empty mark means nothing is stored: a failed send is retried on
// the next tick, and a busy record is tried again then too. A claim that is
// broken never silences the line: the line goes out directly and one warning
// names the claim error.
func (l *Loop) diskLine(ctx context.Context, kind string, low []lowPath, now time.Time, text string) (string, error) {
	if l.Disk.Claims == nil {
		if err := l.Notify.Notify(ctx, l.Manager, text); err != nil {
			return "", err
		}
		return "yes", nil
	}
	sent := false
	var sendErr error
	send := func() error {
		sent = true
		sendErr = l.Notify.Notify(ctx, l.Manager, text)
		return sendErr
	}
	by, err := l.Disk.Claims.Once(kind, diskPaths(low), now, send)
	switch {
	case sent && sendErr != nil:
		return "", sendErr
	case sent:
		if err != nil {
			l.addWarning(fmt.Sprintf("disk claim: %v", err))
		}
		return "yes", nil
	case err == nil:
		return "by " + by, nil
	case errors.Is(err, diskclaim.ErrBusy):
		return "", nil
	default:
		l.addWarning(fmt.Sprintf("disk claim: %v", err))
		if err := l.Notify.Notify(ctx, l.Manager, text); err != nil {
			return "", err
		}
		return "yes", nil
	}
}
